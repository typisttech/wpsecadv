package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
)

func TestCombine(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	data := filepath.Join(root.Name(), "data")
	const output = "dist/advisories"
	out := filepath.Join(root.Name(), output)
	z := report("source/z")
	a := report("source/a")

	for _, name := range []string{
		"demo.json",
		"two/plugins/demo/nested/a.json",
		"two/plugins/UPPER/a.json",
		"two/themes/bad[slug]/a.json",
		"two/extensions/demo/a.json",
		"two/plugins/demo.json",
		"two/core/nested/demo.json",
	} {
		writeFixture(t, root, "data/"+name, "ignored")
	}
	writeFixture(t, root, "data/one.lock", "")
	writeFixture(t, root, "data/one/plugins/empty/notes.txt", "ignored")
	writeFixture(t, root, "data/one/core/demo.lock", "")
	writeFixture(t, root, "data/one/core/demo.txt", "ignored")
	writeFixture(t, root, "data/other/unknown/nested/notes.txt", "ignored")
	writeFixture(t, root, "data/one/plugins/shared/z.json", z)
	writeFixture(t, root, "data/two/plugins/shared/a.json", a)
	writeFixture(t, root, "data/two/themes/shared/a.json", a)
	writeFixture(t, root, "data/one/core/z.json", z)
	writeFixture(t, root, output+"/plugins/withdrawn.json", "[]")

	for range 2 {
		if err := combine(t.Context(), data, out); err != nil {
			t.Fatal(err)
		}

		for file, want := range map[string][]string{
			"core.json":           {"[" + z + "]"},
			"plugins/shared.json": {"[" + a + "," + z + "]", "[" + z + "," + a + "]"},
			"themes/shared.json":  {"[" + a + "]"},
		} {
			b, err := root.ReadFile(filepath.Join(output, file))
			if err != nil || !slices.Contains(want, string(b)) {
				t.Errorf("%s = %s, %v, want %s", file, b, err, want)
			}
		}
		if _, err := root.Stat(output + "/plugins/empty.json"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("unexpected empty component or stat error: %v", err)
		}
		if _, err := root.Stat(output + "/plugins/withdrawn.json"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("withdrawn component still present or unexpected error: %v", err)
		}
	}
}

func TestCombineWithoutCoreAdvisories(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	writeFixture(t, root, "dist/core.json", "[]")
	writeFixture(t, root, "data/one/plugins/demo/a.json", report("source/a"))
	if err := combine(t.Context(), filepath.Join(root.Name(), "data"), filepath.Join(root.Name(), "dist")); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat("dist/core.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected core.json to be absent, got %v", err)
	}
}

func TestCombineRejectsInvalidSources(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, file, value, want string
	}{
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

			err := combine(t.Context(), data, out)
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

func TestCombineDoesNotPublishPartialOutput(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	out := filepath.Join(root.Name(), "advisories")
	writeFixture(t, root, "data/one/core/a.json", report("source/a"))
	writeFixture(t, root, "data/one/plugins/demo/b.json", "{")
	err := combine(t.Context(), filepath.Join(root.Name(), "data"), out)
	if err == nil || !strings.Contains(err.Error(), "plugins/demo/b.json") {
		t.Fatalf("combine error = %v, want invalid plugin advisory", err)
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

func TestCombineDeadlineWaitingForOutput(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	data := filepath.Join(root.Name(), "data")
	out := filepath.Join(root.Name(), "dist")
	writeFixture(t, root, "data/one/core/new.json", report("source/new"))
	writeFixture(t, root, "dist/core.json", "[]")

	err := snapshot.WithLock(t.Context(), out, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		return combine(ctx, data, out)
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("combine error = %v, want deadline exceeded", err)
	}
	if b, err := root.ReadFile("dist/core.json"); err != nil || string(b) != "[]" {
		t.Errorf("previous output = %s, %v, want []", b, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := combine(ctx, data, out); err != nil {
		t.Fatalf("retry after lock timeout: %v", err)
	}
}

func TestCanceledCombine(t *testing.T) {
	t.Parallel()

	root := fixtureRoot(t)
	writeFixture(t, root, "data/one/core/a.json", report("source/a"))
	writeFixture(t, root, "dist/core.json", "[]")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := combine(ctx, filepath.Join(root.Name(), "data"), filepath.Join(root.Name(), "dist"))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("combine error = %v, want cancellation", err)
	}
	if b, err := root.ReadFile("dist/core.json"); err != nil || string(b) != "[]" {
		t.Errorf("previous output = %s, %v, want []", b, err)
	}
}
