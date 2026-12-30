package main

import (
	"bytes"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_Flags(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		arg, diagnostic string
		code            int
	}{
		{"-h", "-data", 0},
		{"-unknown", "-unknown", 2},
	} {
		var stderr bytes.Buffer
		code := run(t.Context(), []string{tt.arg}, &stderr, slog.New(slog.NewTextHandler(&stderr, nil)))
		if code != tt.code || !strings.Contains(stderr.String(), tt.diagnostic) {
			t.Fatalf("%s: run = %d, %s", tt.arg, code, stderr.String())
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, slug := range []string{"first", "second"} {
		root := fixtureRoot(t)
		data := filepath.Join(root.Name(), "data")
		out := filepath.Join(root.Name(), "out")
		advisory := report("source/" + slug)
		writeFixture(t, root, "data/one/plugins/"+slug+"/a.json", advisory)
		code := run(t.Context(), []string{"-data", data, "-out", out, "-tmp", t.TempDir()},
			io.Discard, slog.New(slog.DiscardHandler))
		if code != 0 {
			t.Fatalf("run = %d", code)
		}
		got, err := root.ReadFile("out/plugins/" + slug + ".json")
		if err != nil || string(got) != "["+advisory+"]" {
			t.Fatalf("output = %s, %v", got, err)
		}
	}
}

func TestRun_OperationalFailure(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run(t.Context(), []string{"-data", t.TempDir(), "-out", t.TempDir(), "-tmp", t.TempDir()},
		&stderr, slog.New(slog.NewTextHandler(&stderr, nil)))
	if code != 1 || !strings.Contains(stderr.String(), "Combining advisories") ||
		!strings.Contains(stderr.String(), "refusing to publish an empty advisory snapshot") {
		t.Fatalf("run = %d, %s", code, stderr.String())
	}
}
