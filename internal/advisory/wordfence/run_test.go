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
	for _, args := range [][]string{{"-h"}, {"-unknown"}} {
		var stderr bytes.Buffer
		code, err := run(t.Context(), args, &stderr, logger, emptyEnv)
		if args[0] == "-h" {
			if code != 0 || err != nil || !strings.Contains(stderr.String(), "-data") {
				t.Fatalf("help = %d, %v, %s", code, err, stderr.String())
			}
		} else if code != 2 || err == nil || !strings.Contains(stderr.String(), "-unknown") {
			t.Fatalf("invalid flag = %d, %v, %s", code, err, stderr.String())
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)

	for range 2 {
		root := newDataRoot(t)
		path := filepath.Join(t.TempDir(), "feed.json")
		if err := os.WriteFile(path, []byte(fixtureFeed), 0o600); err != nil {
			t.Fatal(err)
		}
		lookup := func(key string) (string, bool) {
			if key == "WORDFENCE_FEED_FILE" {
				return path, true
			}
			return "", false
		}
		code, err := run(t.Context(), []string{"-data", root.Name(), "-tmp", t.TempDir()}, io.Discard, logger, lookup)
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

	root := newDataRoot(t)
	logger := slog.New(slog.DiscardHandler)
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing.json")} {
		env := map[string]string{"WORDFENCE_FEED_FILE": path}
		lookup := func(key string) (string, bool) { v, ok := env[key]; return v, ok }
		code, err := run(t.Context(), []string{"-data", root.Name(), "-tmp", t.TempDir()}, io.Discard, logger, lookup)
		if code != 1 || err == nil {
			t.Fatalf("run = %d, %v", code, err)
		}
		assertSnapshotUnchanged(t, root)
	}
}

func TestRun_HTTP(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		_, _ = io.WriteString(w, fixtureFeed)
	}))
	defer srv.Close()
	root := newDataRoot(t)
	env := map[string]string{"WORDFENCE_FEED_URL": srv.URL, "WORDFENCE_INTELLIGENCE_API_KEY": "test-token"}
	lookup := func(key string) (string, bool) { v, ok := env[key]; return v, ok }
	code, err := run(t.Context(), []string{"-data", root.Name(), "-tmp", t.TempDir()}, io.Discard,
		slog.New(slog.DiscardHandler), lookup)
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

func TestRun_Canceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	root := newDataRoot(t)
	code, err := run(ctx, []string{"-data", root.Name(), "-tmp", t.TempDir()}, io.Discard,
		slog.New(slog.DiscardHandler), func(string) (string, bool) { return "", false })
	if code != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("run = %d, %v", code, err)
	}
	assertSnapshotUnchanged(t, root)
}
