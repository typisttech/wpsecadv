package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_Flags(t *testing.T) {
	t.Parallel()

	emptyEnv := func(string) (string, bool) { return "", false }
	for _, tt := range []struct {
		arg, diagnostic string
		code            int
	}{
		{"-h", "-data", 0},
		{"-unknown", "-unknown", 2},
	} {
		var stderr bytes.Buffer
		code := run(t.Context(), []string{tt.arg}, &stderr, slog.New(slog.NewTextHandler(&stderr, nil)), emptyEnv)
		if code != tt.code || !strings.Contains(stderr.String(), tt.diagnostic) {
			t.Fatalf("%s: run = %d, %s", tt.arg, code, stderr.String())
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		_, _ = io.WriteString(w, fixtureFeed)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "feed.json")
	if err := os.WriteFile(path, []byte(fixtureFeed), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []map[string]string{
		{"WORDFENCE_FEED_FILE": path, "WORDFENCE_FEED_URL": srv.URL},
		{"WORDFENCE_FEED_URL": srv.URL, "WORDFENCE_INTELLIGENCE_API_KEY": "test-token"},
	} {
		root := newDataRoot(t)
		if code := runFixture(t, t.Context(), root, env, io.Discard); code != 0 {
			t.Fatalf("run = %d", code)
		}
		assertSnapshotFiles(t, root, []string{
			"core/example.json",
			"plugins/another/example.json",
			"plugins/shared/example.json",
			"themes/shared/example.json",
		})
	}
}

func TestRun_OperationalFailure(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ path, diagnostic string }{
		{"", "WORDFENCE_FEED_FILE is set but empty"},
		{filepath.Join(t.TempDir(), "missing.json"), "missing.json"},
	} {
		root := newDataRoot(t)
		var stderr bytes.Buffer
		code := runFixture(t, t.Context(), root, map[string]string{"WORDFENCE_FEED_FILE": tt.path}, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "Syncing Wordfence advisories") ||
			!strings.Contains(stderr.String(), tt.diagnostic) {
			t.Fatalf("run = %d, %s", code, stderr.String())
		}
		assertSnapshotUnchanged(t, root)
	}
}

func TestRun_Canceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	root := newDataRoot(t)
	var stderr bytes.Buffer
	code := runFixture(t, ctx, root, nil, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), context.Canceled.Error()) {
		t.Fatalf("run = %d, %s", code, stderr.String())
	}
	assertSnapshotUnchanged(t, root)
}

func runFixture(t *testing.T, ctx context.Context, root *os.Root, env map[string]string, stderr io.Writer) int {
	t.Helper()

	return run(ctx, []string{"-data", root.Name(), "-tmp", t.TempDir()}, stderr,
		slog.New(slog.NewTextHandler(stderr, nil)), func(key string) (string, bool) { v, ok := env[key]; return v, ok })
}
