package advisory_test

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/advisory/internal/snapshot"
	"github.com/typisttech/wpsecadv/internal/packagist"
	"github.com/typisttech/wpsecadv/internal/server"
)

var _ server.AdvisoriesMarshaler = (*advisory.Repo)(nil)

func TestRepo_MarshalAdvisoriesFor(t *testing.T) {
	t.Parallel()

	const core = `[{"advisoryId":"core"}]`
	const sharedPlugin = `[{"advisoryId":"shared-plugin"}]`
	const examplePlugin = `[{"advisoryId":"example-plugin"}]`
	const theme = `[{"advisoryId":"theme"}]`
	repo := testRepo(t, map[string]string{
		"core.json":            core,
		"shared.json":          `[{"advisoryId":"root"}]`, // A traversal via ../shared would find this file.
		"plugins/shared.json":  sharedPlugin,
		"themes/shared.json":   theme,
		"plugins/example.json": examplePlugin,
	})

	tests := []struct {
		vendor, slug, want string
	}{
		// Core.
		{"wp-core", "wordpress", core},
		{"wp-core", "wordpress-no-content", core},
		{"wp-core", "any", core},

		// Explicit vendors select the component type.
		{"wp-plugin", "example", examplePlugin},
		{"wpackagist-plugin", "example", examplePlugin},
		{"wp-plugin", "shared", sharedPlugin},
		{"wpackagist-plugin", "shared", sharedPlugin},
		{"wp-theme", "shared", theme},
		{"wpackagist-theme", "shared", theme},
		{"wp-theme", "example", ""},
		{"wpackagist-theme", "example", ""},

		// Other vendors prefer themes and fall back to plugins.
		{"other", "shared", theme},
		{"other", "example", examplePlugin},

		// Missing components.
		{"wp-plugin", "missing", ""},
		{"wp-theme", "missing", ""},
		{"other", "missing", ""},

		// Missing vendor or slug.
		{"", "", ""},
		{"", "core", ""},
		{"", "shared", ""},
		{"", "example", ""},
		{"wp-core", "", ""},
		{"wp-plugin", "", ""},
		{"wp-theme", "", ""},
		{"other", "", ""},

		// Filenames supplied as slugs.
		{"", "core.json", ""},
		{"wp-plugin", "core.json", ""},
		{"wp-theme", "core.json", ""},
		{"other", "core.json", ""},

		{"", "shared.json", ""},
		{"wp-plugin", "shared.json", ""},
		{"wp-theme", "shared.json", ""},
		{"other", "shared.json", ""},

		{"", "example.json", ""},
		{"wp-plugin", "example.json", ""},
		{"wp-theme", "example.json", ""},
		{"other", "example.json", ""},

		// Directory traversal and nested paths.
		{"wp-core", "../shared", ""},
		{"wp-plugin", "../shared", ""},
		{"wp-theme", "../shared", ""},
		{"other", "../shared", ""},
		{"wp-plugin", "../core", ""},
		{"wp-plugin", "../themes/shared", ""},
		{"wp-theme", "../plugins/shared", ""},
		{"wp-theme", "nested/shared", ""},

		// Full package name supplied in one field.
		{"wp-core/shared", "", ""},
		{"", "wp-core/shared", ""},
		{"wp-plugin/shared", "", ""},
		{"", "wp-plugin/shared", ""},
		{"wp-theme/shared", "", ""},
		{"", "wp-theme/shared", ""},
		{"other/shared", "", ""},
		{"", "other/shared", ""},
	}
	for _, pkg := range packagist.CoreImplementations() {
		vendor, slug, ok := strings.Cut(pkg, "/")
		if !ok {
			t.Fatalf("invalid packagist package %q", pkg)
		}
		tests = append(tests, struct{ vendor, slug, want string }{vendor, slug, core})
	}

	for _, tt := range tests {
		t.Run(tt.vendor+"/"+tt.slug, func(t *testing.T) {
			t.Parallel()

			b, err := repo.MarshalAdvisoriesFor(tt.vendor, tt.slug)
			if tt.want == "" {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("got %q, %v, want a miss", b, err)
				}
				return
			}
			if err != nil || string(b) != tt.want {
				t.Errorf("got %q, %v, want %q", b, err, tt.want)
			}
		})
	}
}

func TestRepo_MarshalAdvisoriesFor_ThemeReadError(t *testing.T) {
	t.Parallel()

	repo := testRepo(t, map[string]string{
		"themes/shared.json/child": "directory in place of advisory file",
		"plugins/shared.json":      `[{"advisoryId":"plugin"}]`,
	})
	b, err := repo.MarshalAdvisoriesFor("other", "shared")
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %q, %v, want theme read error", b, err)
	}
}

func TestRepo_MarshalAdvisoriesFor_AfterPublication(t *testing.T) {
	t.Parallel()

	const original = `[{"advisoryId":"original"}]`
	const published = `[{"advisoryId":"published"}]`
	dir := filepath.Join(t.TempDir(), "advisories")
	writeRepoFiles(t, dir, map[string]string{"core.json": original})
	repo, err := advisory.NewRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot.Replace(t.Context(), dir, t.TempDir(), func(_ context.Context, stage *os.Root) error {
		return stage.WriteFile("core.json", []byte(published), 0o600)
	}); err != nil {
		t.Fatal(err)
	}

	b, err := repo.MarshalAdvisoriesFor("wp-core", "wordpress")
	if err != nil || string(b) != published {
		t.Errorf("got %q, %v, want %q", b, err, published)
	}
}

func TestRepo_MarshalAdvisoriesFor_MissingSnapshot(t *testing.T) {
	t.Parallel()

	assets := t.TempDir()
	writeRepoFiles(t, assets, map[string]string{"closed-plugins.txt": ""})
	dir := filepath.Join(assets, "advisories")
	writeRepoFiles(t, dir, map[string]string{"core.json": `[]`})
	repo, err := advisory.NewRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := server.New(repo, time.Now(), filepath.Join(assets, "closed-plugins.txt"))
	if err != nil {
		t.Fatal(err)
	}
	assertStatus := func(want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/wp-plugin/missing.json", http.NoBody)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("status = %d, want %d", rec.Code, want)
		}
	}
	assertStatus(http.StatusNotFound)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	assertStatus(http.StatusInternalServerError)
}

func testRepo(t *testing.T, files map[string]string) *advisory.Repo {
	t.Helper()

	dir := t.TempDir()
	writeRepoFiles(t, dir, files)
	repo, err := advisory.NewRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func writeRepoFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	for name, contents := range files {
		if err := root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile(name, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
