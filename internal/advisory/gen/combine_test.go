package main

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/advisory"
)

func TestCombine(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	data := filepath.Join(root.Name(), "data")
	const output = "dist/advisories"
	out := filepath.Join(root.Name(), output)
	z := report("source/z")
	a := report("source/a")

	writeFixture(t, root, "data/one/plugins/shared/z.json", z)
	writeFixture(t, root, "data/two/plugins/shared/a.json", a)
	writeFixture(t, root, "data/two/themes/shared/a.json", a)
	writeFixture(t, root, "data/one/core/z.json", z)
	writeFixture(t, root, output+"/plugins/withdrawn.json", "[]")

	for range 2 {
		if err := combine(data, out); err != nil {
			t.Fatal(err)
		}

		for file, want := range map[string]string{
			"core.json":           "[" + z + "]",
			"plugins/shared.json": "[" + a + "," + z + "]",
			"themes/shared.json":  "[" + a + "]",
		} {
			b, err := root.ReadFile(filepath.Join(output, file))
			if err != nil || string(b) != want {
				t.Errorf("%s = %s, %v, want %s", file, b, err, want)
			}
		}
		if _, err := root.Stat(output + "/plugins/withdrawn.json"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("withdrawn component still present or unexpected error: %v", err)
		}
	}
}

func TestCombineRejectsInvalidSources(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, file, value, want string
	}{
		{"unknown kind", "two/extensions/demo.json", report("source/b"), "two/extensions"},
		{"invalid slug", "two/plugins/UPPER/demo.json", report("source/b"), "two/plugins/UPPER"},
		{"missing slug directory", "two/plugins/demo.json", report("source/b"), "two/plugins/demo.json"},
		{"extra directory", "two/core/nested/demo.json", report("source/b"), "two/core/nested"},
		{"wrong file extension", "two/core/demo.txt", report("source/b"), "two/core/demo.txt"},
		{"malformed", "two/core/demo.json", `{"title":`, "two/core/demo.json"},
		{"incomplete", "two/core/demo.json", `{"title":"example"}`, "two/core/demo.json"},
		{"duplicate", "two/core/demo.json", report("source/a"), "one/core/prior.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := fixtureRoot(t)
			data := filepath.Join(root.Name(), "data")
			out := filepath.Join(root.Name(), "dist")
			writeFixture(t, root, "data/one/core/prior.json", report("source/a"))
			writeFixture(t, root, filepath.Join("data", tt.file), tt.value)
			writeFixture(t, root, "dist/core.json", "[]")

			err := combine(data, out)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("combine error = %v, want path %q", err, tt.want)
			}
			if tt.name == "duplicate" && (err == nil || !strings.Contains(err.Error(), tt.file)) {
				t.Errorf("combine error = %v, want both duplicate paths", err)
			}
			b, err := root.ReadFile("dist/core.json")
			if err != nil || string(b) != "[]" {
				t.Errorf("previous output = %s, %v, want []", b, err)
			}
		})
	}
}

func TestWriteRemovesPartialOutput(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	out := filepath.Join(root.Name(), "advisories")
	reports := catalog{"core.json": {}, "plugins/invalid\x00.json": {}}
	if err := reports.write(out); err == nil {
		t.Fatal("writing an invalid filename succeeded")
	}
	if _, err := root.Stat("advisories"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("partial output remains or stat failed: %v", err)
	}
}

func fixtureRoot(t *testing.T) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func writeFixture(t *testing.T, root *os.Root, name, value string) {
	t.Helper()

	if err := root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(name, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func report(id string) string {
	var b strings.Builder
	if err := json.MarshalWrite(&b, advisory.Advisory{
		ID:               id,
		Title:            "Example",
		ReportedAt:       "2026-12-14 19:00:00",
		Sources:          []advisory.Source{{Name: "Example", ID: id}},
		CVE:              "CVE-2026-1234",
		AffectedVersions: "*",
	}); err != nil {
		panic(err)
	}
	return b.String()
}
