package main

import (
	"bytes"
	"context"
	"errors"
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

	logger := slog.New(slog.DiscardHandler)
	emptyEnv := func(string) (string, bool) { return "", false }
	for _, tt := range []struct {
		arg, diagnostic string
		code            int
	}{
		{"-h", "-data", 0},
		{"-unknown", "-unknown", 2},
	} {
		var stderr bytes.Buffer
		code, err := run(t.Context(), []string{tt.arg}, &stderr, logger, emptyEnv)
		if code != tt.code || (err != nil) != (tt.code != 0) || !strings.Contains(stderr.String(), tt.diagnostic) {
			t.Fatalf("%s: run = %d, %v, %s", tt.arg, code, err, stderr.String())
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
		code, err := runFixture(t, t.Context(), root, env)
		if code != 0 || err != nil {
			t.Fatalf("run = %d, %v", code, err)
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

	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing.json")} {
		root := newDataRoot(t)
		code, err := runFixture(t, t.Context(), root, map[string]string{"WORDFENCE_FEED_FILE": path})
		if code != 1 || err == nil {
			t.Fatalf("run = %d, %v", code, err)
		}
		assertSnapshotUnchanged(t, root)
	}
}

func TestRun_Canceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	root := newDataRoot(t)
	code, err := runFixture(t, ctx, root, nil)
	if code != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("run = %d, %v", code, err)
	}
	assertSnapshotUnchanged(t, root)
}

func runFixture(t *testing.T, ctx context.Context, root *os.Root, env map[string]string) (int, error) {
	t.Helper()

	return run(ctx, []string{"-data", root.Name(), "-tmp", t.TempDir()}, io.Discard,
		slog.New(slog.DiscardHandler), func(key string) (string, bool) { v, ok := env[key]; return v, ok })
}
