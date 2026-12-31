package closure_test

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/server"
)

type stubStore struct {
	data map[string][]byte
	err  error
}

func (s *stubStore) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	key := vendor + "/" + slug
	if b, ok := s.data[key]; ok {
		return b, nil
	}

	return nil, fs.ErrNotExist
}

func TestP2_ClosedPlugins(t *testing.T) {
	t.Parallel()
	const defaultCache = "public, max-age=43200, stale-while-revalidate=3600"
	const advisory = `[{"advisoryId":"WPSECADV/1","affectedVersions":"*"}]`
	const filter = `,"filter":{"wp-org-closed":[{"constraint":"*","url":"https://wordpress.org/plugins/example/","reason":"WordPress.org reports this plugin closed","id":"WPSECADV/WPORG/CLOSED/PLUGIN/example"}]}`
	const prefix = `{"packages":[],"security-advisories":`
	for _, tc := range []struct {
		path        string
		code        int
		body, cache string
		err         error
	}{
		{"wp-plugin/example", 200, prefix + advisory + filter + "}", "no-cache", nil},
		{"wpackagist-plugin/example", 200, prefix + "[]" + filter + "}", "no-cache", nil},
		{"mirror/example", 200, prefix + advisory + "}", defaultCache, nil},
		{"wp-theme/example", 404, "", defaultCache, nil},
		{"wp-core/example", 404, "", defaultCache, nil},
		{"wp-plugin-other/example", 404, "", defaultCache, nil},
		{"wpac%E2%84%AAagist-plugin/example", 404, "", "no-cache", nil},
		{"WP-PLUGIN/example", 200, prefix + advisory + "}", "no-cache", nil},
		{"wp-plugin/EXAMPLE", 200, prefix + advisory + "}", "no-cache", nil},
		{"wp-plugin/absent", 404, "", "no-cache", nil},
		{"wp-plugin/example~dev", 404, "", "no-cache", nil},
		{"wp-plugin/a%2Fb", 404, "", "no-cache", nil},
		{"wp-plugin/example", 500, "", "no-store", fs.ErrPermission},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			store := &stubStore{
				data: map[string][]byte{"wp-plugin/example": []byte(advisory), "mirror/example": []byte(advisory)},
				err:  tc.err,
			}
			srv := server.New(store, time.Now(), closure.Filter{"example": true, "a/b": true})
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/"+tc.path+".json", http.NoBody)
			srv.ServeHTTP(rec, req)
			if rec.Code != tc.code || (tc.body != "" && rec.Body.String() != tc.body) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tc.code, tc.body)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.cache {
				t.Errorf("Cache-Control = %q, want %q", got, tc.cache)
			}
		})
	}
}
