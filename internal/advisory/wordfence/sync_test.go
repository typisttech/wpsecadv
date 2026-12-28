package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/wordfence"
)

const fixtureFeed = `{
	"example": {
		"id":"example",
		"title":"Example",
		"published":"2026-12-14 19:00:00",
		"software":[
			{"type":"plugin","slug":"shared","affected_versions":{"a":{"from_version":"*","to_version":"1.0"}}},
			{"type":"plugin","slug":"Shared","affected_versions":{"b":{"from_version":"2.0","to_version":"*"}}},
			{"type":"plugin","slug":"another","affected_versions":{"a":{"from_version":"*","to_version":"*"}}},
			{"type":"theme","slug":"shared","affected_versions":{"a":{"from_version":"*","to_version":"*"}}},
			{"type":"core","slug":"wordpress","affected_versions":{"a":{"from_version":"*","to_version":"*"}}},
			{"type":"core","slug":"wpmu","affected_versions":{"a":{"from_version":"*","to_version":"*"}}},
			{"type":"other","slug":"unknown","affected_versions":{"a":{"from_version":"*","to_version":"*"}}}
		]
	},
	"incomplete": {
		"id":"incomplete",
		"software":[
			{"type":"plugin","slug":"shared","affected_versions":{"a":{"from_version":"*","to_version":"*"}}}
		]
	}
}`

func TestSync(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/withdrawn.json"
	const file = "wordfence/plugins/shared/example.json"
	root := newDataRoot(t, prior)
	if err := syncFixture(t, root.Name(), fixtureFeed); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat(prior); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("withdrawn entry remains: %v", err)
	}

	assertAdvisoryFile(t, root, file, `{
  "advisoryId": "WPSECADV/WF/example/shared",
  "title": "Example",
  "reportedAt": "2026-12-14 19:00:00",
  "sources": [
    {
      "name": "Wordfence",
      "remoteId": "example"
    }
  ],
  "affectedVersions": "<1.0|>2.0"
}
`)

	assertSnapshotFiles(t, root, []string{
		"core/example.json",
		"plugins/another/example.json",
		"plugins/shared/example.json",
		"themes/shared/example.json",
	})
}

func TestSync_MalformedFeed(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/withdrawn.json"
	const file = "wordfence/plugins/shared/example.json"
	root := newDataRoot(t, prior)
	if err := syncFixture(t, root.Name(), fixtureFeed+" garbage"); err == nil {
		t.Fatal("malformed feed succeeded")
	}
	if _, err := root.Stat(prior); err != nil {
		t.Fatalf("prior snapshot lost after failed sync: %v", err)
	}
	if _, err := root.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("partial snapshot published: %v", err)
	}
}

func newDataRoot(t *testing.T, prior string) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if err := root.MkdirAll(filepath.Dir(prior), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(prior, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertAdvisoryFile(t *testing.T, root *os.Root, name, want string) {
	t.Helper()

	if b, err := root.ReadFile(name); err != nil || string(b) != want {
		t.Errorf("advisory %s = %s, %v, want %s", name, b, err, want)
	}
}

func assertSnapshotFiles(t *testing.T, root *os.Root, wantFiles []string) {
	t.Helper()

	snapshot, err := root.OpenRoot("wordfence")
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()

	var files []string
	err = fs.WalkDir(snapshot.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(files, wantFiles) {
		t.Errorf("files = %v, want %v", files, wantFiles)
	}
}

func syncFixture(t *testing.T, data, feed string) error {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, feed)
	}))
	defer server.Close()

	logger := slog.New(slog.DiscardHandler)
	feedRecords := func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
		return wordfence.Fetch(ctx, logger, server.Client(), server.URL, "")
	}
	return sync(t.Context(), logger, data, t.TempDir(), feedRecords)
}

func TestSync_RejectsEmptySnapshot(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	root := newDataRoot(t, prior)
	if err := syncFixture(t, root.Name(), "{}"); err == nil {
		t.Fatal("sync accepted an empty snapshot")
	}
	assertAdvisoryFile(t, root, prior, "{}")
}

func TestSync_RejectsAllSkippedFeed(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	const feed = `{"incomplete":{"id":"incomplete","software":[
		{"type":"plugin","slug":"shared","affected_versions":{"a":{"from_version":"*","to_version":"*"}}}
	]}}`
	root := newDataRoot(t, prior)
	if err := syncFixture(t, root.Name(), feed); err == nil {
		t.Fatal("sync accepted a feed with no publishable records")
	}
	assertAdvisoryFile(t, root, prior, "{}")
}

func TestSync_WriteFailure(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	root := newDataRoot(t, prior)
	feed := strings.Replace(fixtureFeed, `"id":"example"`, `"id":"../example"`, 1)
	err := syncFixture(t, root.Name(), feed)
	if err == nil || !strings.Contains(err.Error(), "invalid Wordfence vulnerability ID") {
		t.Fatalf("sync error = %v, want invalid vulnerability ID", err)
	}
	assertAdvisoryFile(t, root, prior, "{}")
	assertSnapshotFiles(t, root, []string{"core/prior.json"})
}

func TestSync_LocalFeed(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	root := newDataRoot(t, prior)
	fixture := filepath.Join(t.TempDir(), "feed.json")
	if err := os.WriteFile(fixture, []byte(fixtureFeed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syncLocalFixture(t, root.Name(), fixture); err != nil {
		t.Fatal(err)
	}
	assertSnapshotFiles(t, root, []string{
		"core/example.json",
		"plugins/another/example.json",
		"plugins/shared/example.json",
		"themes/shared/example.json",
	})
}

func TestSync_MissingLocalFeed(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	root := newDataRoot(t, prior)
	fixture := filepath.Join(t.TempDir(), "feed.json")
	if err := syncLocalFixture(t, root.Name(), fixture); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing fixture error = %v, want %v", err, fs.ErrNotExist)
	}
	assertAdvisoryFile(t, root, prior, "{}")
}

func TestSync_MalformedLocalFeed(t *testing.T) {
	t.Parallel()

	const prior = "wordfence/core/prior.json"
	root := newDataRoot(t, prior)
	fixture := filepath.Join(t.TempDir(), "feed.json")
	if err := os.WriteFile(fixture, []byte(fixtureFeed+" garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syncLocalFixture(t, root.Name(), fixture); err == nil {
		t.Fatal("malformed fixture succeeded")
	}
	assertAdvisoryFile(t, root, prior, "{}")
}

func syncLocalFixture(t *testing.T, data, path string) error {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)
	feedRecords := func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
		return wordfence.ReadFile(ctx, logger, path)
	}
	return sync(t.Context(), logger, data, t.TempDir(), feedRecords)
}
