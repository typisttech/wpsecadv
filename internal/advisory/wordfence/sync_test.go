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

	"github.com/google/go-cmp/cmp"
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

const prior = "core/prior.json"

func TestSync(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		sync func(t *testing.T, data, feed string) error
	}{
		{name: "HTTP", sync: syncHTTPFixture},
		{name: "local", sync: syncLocalFeed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := newDataRoot(t)
			if err := tt.sync(t, root.Name(), fixtureFeed); err != nil {
				t.Fatal(err)
			}

			assertSnapshotFiles(t, root, []string{
				"core/example.json",
				"plugins/another/example.json",
				"plugins/shared/example.json",
				"themes/shared/example.json",
			})

			const file = "wordfence/plugins/shared/example.json"
			got, err := root.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			const want = `{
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
`
			if diff := cmp.Diff(want, string(got)); diff != "" {
				t.Errorf("advisory %s mismatch (-want +got):\n%s", file, diff)
			}
		})
	}
}

func TestSync_RejectsInvalidFeed(t *testing.T) {
	t.Parallel()

	const allSkipped = `{"incomplete":{"id":"incomplete","software":[
		{"type":"plugin","slug":"shared","affected_versions":{"a":{"from_version":"*","to_version":"*"}}}
	]}}`
	for _, tt := range []struct {
		name string
		feed string
		sync func(t *testing.T, data, feed string) error
	}{
		{name: "malformed HTTP", feed: fixtureFeed + " garbage", sync: syncHTTPFixture},
		{name: "malformed local", feed: fixtureFeed + " garbage", sync: syncLocalFeed},
		{name: "empty", feed: "{}", sync: syncHTTPFixture},
		{name: "all skipped", feed: allSkipped, sync: syncHTTPFixture},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := newDataRoot(t)
			if err := tt.sync(t, root.Name(), tt.feed); err == nil {
				t.Fatal("sync accepted an invalid feed")
			}
			assertSnapshotUnchanged(t, root)
		})
	}
}

func TestSync_MissingLocalFeed(t *testing.T) {
	t.Parallel()

	root := newDataRoot(t)
	fixture := filepath.Join(t.TempDir(), "feed.json")
	if err := syncLocalFixture(t, root.Name(), fixture); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing fixture error = %v, want %v", err, fs.ErrNotExist)
	}
	assertSnapshotUnchanged(t, root)
}

func TestSync_WriteFailure(t *testing.T) {
	t.Parallel()

	root := newDataRoot(t)
	feed := strings.Replace(fixtureFeed, `"id":"example"`, `"id":"../example"`, 1)
	err := syncHTTPFixture(t, root.Name(), feed)
	if err == nil || !strings.Contains(err.Error(), "invalid Wordfence vulnerability ID") {
		t.Fatalf("sync error = %v, want invalid vulnerability ID", err)
	}
	assertSnapshotUnchanged(t, root)
}

func newDataRoot(t *testing.T) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	path := filepath.Join("wordfence", prior)
	if err := root.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertSnapshotUnchanged(t *testing.T, root *os.Root) {
	t.Helper()

	path := filepath.Join("wordfence", prior)
	got, err := root.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff("{}", string(got)); diff != "" {
		t.Errorf("prior advisory changed (-want +got):\n%s", diff)
	}
	assertSnapshotFiles(t, root, []string{prior})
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

func syncHTTPFixture(t *testing.T, data, feed string) error {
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

func syncLocalFeed(t *testing.T, data, feed string) error {
	t.Helper()

	path := filepath.Join(t.TempDir(), "feed.json")
	if err := os.WriteFile(path, []byte(feed), 0o600); err != nil {
		t.Fatal(err)
	}
	return syncLocalFixture(t, data, path)
}

func syncLocalFixture(t *testing.T, data, path string) error {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)
	feedRecords := func(ctx context.Context) (<-chan advisory.Record, <-chan error) {
		return wordfence.ReadFile(ctx, logger, path)
	}
	return sync(t.Context(), logger, data, t.TempDir(), feedRecords)
}
