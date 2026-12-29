package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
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
