package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_Flags(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"-h"}, {"-unknown"}} {
		var stderr bytes.Buffer
		code, err := run(t.Context(), args, &stderr)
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

	for _, slug := range []string{"first", "second"} {
		root := fixtureRoot(t)
		data := filepath.Join(root.Name(), "data")
		out := filepath.Join(root.Name(), "out")
		advisory := report("source/" + slug)
		writeFixture(t, root, "data/one/plugins/"+slug+"/a.json", advisory)
		code, err := run(t.Context(), []string{"-data", data, "-out", out, "-tmp", t.TempDir()}, io.Discard)
		if code != 0 || err != nil {
			t.Fatalf("run = %d, %v", code, err)
		}
		got, err := root.ReadFile("out/plugins/" + slug + ".json")
		if err != nil || string(got) != "["+advisory+"]" {
			t.Fatalf("output = %s, %v", got, err)
		}
	}
}

func TestRun_OperationalFailure(t *testing.T) {
	t.Parallel()

	code, err := run(t.Context(), []string{"-data", t.TempDir(), "-out", t.TempDir(), "-tmp", t.TempDir()}, io.Discard)
	if code != 1 || err == nil {
		t.Fatalf("run = %d, %v", code, err)
	}
}
