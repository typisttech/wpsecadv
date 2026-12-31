package closure_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/server"
)

func TestPluginMetadata(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A directory in place of advisory data must surface a read error.
	if err := os.MkdirAll(filepath.Join(dir, "plugins", "broken.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	const advisoryJSON = `[{"advisoryId":"existing"}]`
	path := filepath.Join(dir, "plugins", "affected.json")
	if err := os.WriteFile(path, []byte(advisoryJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := advisory.NewRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	closed := filepath.Join(dir, "plugins.txt")
	if err := os.WriteFile(closed, []byte("example\naffected\nbroken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	filter, err := closure.New(closed)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.New(repo, filter, time.Now())
	const cacheable = "public, max-age=43200, stale-while-revalidate=3600"
	const advisoryOnly = `{"packages":[],"security-advisories":` + advisoryJSON + `}`
	for _, tc := range []struct {
		pkg    string
		status int
		want   string
		cache  string
	}{
		{"wp-plugin/example", 200, withClosure("example", "[]"), "no-cache"},
		{"wpackagist-plugin/affected", 200, withClosure("affected", advisoryJSON), "no-cache"},
		{"mirror/affected", 200, advisoryOnly, cacheable},
		{"WP-PLUGIN/affected", 200, advisoryOnly, "no-cache"},
		{"wp-plugin/AFFECTED", 200, advisoryOnly, "no-cache"},
		{"wp-theme/example", 404, "", cacheable},
		{"wp-core/example", 404, "", cacheable},
		{"wp-plugin/broken", 500, "", "no-store"},
		{"wp-plugin/absent", 404, "", "no-cache"},
		{"wp-plugin/example~dev", 404, "", "no-cache"},
		{"wpac%E2%84%AAagist-plugin/example", 404, "", "no-cache"},
	} {
		t.Run(tc.pkg, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/"+tc.pkg+".json", http.NoBody)
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("got %d %s, want %d", rec.Code, rec.Body.String(), tc.status)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.cache {
				t.Errorf("Cache-Control = %q, want %q", got, tc.cache)
			}
			if tc.want != "" {
				assertMetadata(t, tc.want, rec.Body.Bytes())
			}
		})
	}
}

func assertMetadata(t *testing.T, expected string, body []byte) {
	t.Helper()
	var want, got any
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("package metadata (-want +got):\n%s", diff)
	}
}

func withClosure(slug, advisories string) string {
	return `{
		"packages": [],
		"security-advisories": ` + advisories + `,
		"filter": {"wp-org-closed": [{
			"id": "WPSECADV/WPORG/CLOSED/PLUGIN/` + slug + `",
			"constraint": "*",
			"url": "https://wordpress.org/plugins/` + slug + `/",
			"reason": "Roots WP Packages lists this plugin as closed"
		}]}
	}`
}
