package advisory_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/packagist"
	"github.com/typisttech/wpsecadv/internal/server"
)

var _ server.AdvisoriesMarshaler = (*advisory.Repo)(nil)

func TestRepo(t *testing.T) {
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

func TestRepo_themeReadError(t *testing.T) {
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

func testRepo(t *testing.T, files map[string]string) *advisory.Repo {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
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

	repo, err := advisory.NewRepo(root.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Error(err)
		}
	})

	return repo
}
