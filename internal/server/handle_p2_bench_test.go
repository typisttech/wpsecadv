package server_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/server"
)

// BenchmarkP2 measures the full handler with a disk-backed repository. The
// writer counts bytes so the benchmark excludes network and recorder copies.
func BenchmarkP2(b *testing.B) {
	repo := benchmarkRepo(b)
	modTime := time.Unix(0, 0)
	b.Run("live", func(b *testing.B) {
		benchmarkP2Routes(b, server.New(repo, modTime))
	})
	b.Run("static", func(b *testing.B) {
		benchmarkP2Routes(b, server.NewStatic(repo, modTime))
	})
}

func benchmarkRepo(b *testing.B) *advisory.Repo {
	b.Helper()

	dir := b.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"plugins", "themes"} {
		if err := root.Mkdir(name, 0o750); err != nil {
			b.Fatal(err)
		}
	}

	// Approximate the generated core and median component array sizes.
	for name, size := range map[string]int{
		"core.json":            692485,
		"plugins/example.json": 1636,
		"themes/theme.json":    1594,
	} {
		const prefix = `[{"advisoryId":"WPSECADV/1","title":"`
		const suffix = `","affectedVersions":"<2"}]`
		data := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
		if err := root.WriteFile(name, []byte(data), 0o600); err != nil {
			b.Fatal(err)
		}
	}

	repo, err := advisory.NewRepo(dir)
	if err != nil {
		b.Fatal(err)
	}
	return repo
}

func benchmarkP2Routes(b *testing.B, handler http.Handler) {
	b.Helper()

	for _, tt := range []struct {
		name, path string
		status     int
	}{
		{"plugin", "/p2/wp-plugin/example.json", http.StatusOK},
		{"theme", "/p2/wpackagist-theme/theme.json", http.StatusOK},
		{"core", "/p2/wp-core/wordpress.json", http.StatusOK},
		{"fallback", "/p2/other/example.json", http.StatusOK},
		{"missing", "/p2/wp-plugin/missing.json", http.StatusNotFound},
		{"unknown", "/p2/other/missing.json", http.StatusNotFound},
		{"dev", "/p2/wp-plugin/example~dev.json", http.StatusNotFound},
	} {
		b.Run(tt.name, func(b *testing.B) {
			req := httptest.NewRequestWithContext(b.Context(), http.MethodGet, tt.path, http.NoBody)
			w := &benchWriter{header: make(http.Header)}
			// Prime the OS file cache and, for immutable snapshots, the server cache.
			handler.ServeHTTP(w, req)
			b.ReportAllocs()
			for b.Loop() {
				clear(w.header)
				w.status, w.size = 0, 0
				handler.ServeHTTP(w, req)
				if w.status != tt.status || w.size == 0 {
					b.Fatalf("got status %d and %d bytes, want %d with body", w.status, w.size, tt.status)
				}
			}
		})
	}
}

type benchWriter struct {
	header http.Header
	status int
	size   int
}

func (w *benchWriter) Header() http.Header { return w.header }

func (w *benchWriter) WriteHeader(status int) { w.status = status }

func (w *benchWriter) Write(p []byte) (int, error) {
	w.size += len(p)
	return len(p), nil
}
