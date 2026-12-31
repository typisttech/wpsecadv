package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestP2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		data     map[string][]byte
		storeErr error
		path     string
		wantCode int
		wantCT   string
		wantBody string
	}{
		{
			name: "known/stable",
			data: map[string][]byte{
				"foo/bar": []byte(`[{"advisoryId":"WPSECADV/1","affectedVersions":">=1.0.0"}]`),
			},
			path:     "/p2/foo/bar.json",
			wantCode: http.StatusOK,
			wantCT:   "application/json",
			wantBody: `{"packages":[],"security-advisories":[{"advisoryId":"WPSECADV/1","affectedVersions":">=1.0.0"}]}`,
		},
		{
			name: "known/dev",
			data: map[string][]byte{
				"foo/bar": []byte(`[{"advisoryId":"WPSECADV/1","affectedVersions":">=1.0.0"}]`),
			},
			path:     "/p2/foo/bar~dev.json",
			wantCode: http.StatusNotFound,
		},
		{
			name: "unknown/stable",
			data: map[string][]byte{
				"foo/bar": []byte(`[{"advisoryId":"WPSECADV/1","affectedVersions":">=1.0.0"}]`),
			},
			path:     "/p2/baz/qux.json",
			wantCode: http.StatusNotFound,
		},
		{
			name:     "unknown/dev",
			path:     "/p2/foo/bar~dev.json",
			wantCode: http.StatusNotFound,
		},
		{name: "no_vendor/stable", path: "/p2/bar.json", wantCode: http.StatusNotFound},
		{name: "no_vendor/dev", path: "/p2/bar~dev.json", wantCode: http.StatusNotFound},
		{name: "no_file", path: "/p2/foo/", wantCode: http.StatusNotFound},
		{name: "no_slug/stable", path: "/p2/foo/.json", wantCode: http.StatusNotFound},
		{name: "no_slug/dev", path: "/p2/foo/~dev.json", wantCode: http.StatusNotFound},
		{name: "no_extension/stable", path: "/p2/foo/bar", wantCode: http.StatusNotFound},
		{name: "no_extension/dev", path: "/p2/foo/bar~dev", wantCode: http.StatusNotFound},
		{name: "not_json/stable", path: "/p2/foo/bar.txt", wantCode: http.StatusNotFound},
		{name: "not_json/dev", path: "/p2/foo/bar~dev.txt", wantCode: http.StatusNotFound},
		{
			name:     "error/file_permission",
			storeErr: &fs.PathError{Op: "read", Path: "plugins/bar.json", Err: fs.ErrPermission},
			path:     "/p2/foo/bar.json",
			wantCode: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, modTime := newTestServerWithStore(&stubStore{data: tt.data, err: tt.storeErr})
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, http.NoBody)
			rec := httptest.NewRecorder()

			srv.ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}

			gotCT := rec.Header().Get("Content-Type")
			if tt.wantCT != "" && gotCT != tt.wantCT {
				t.Errorf("Content-Type = %q, want %q", gotCT, tt.wantCT)
			}

			gotBody := rec.Body.String()
			if tt.wantBody != "" && gotBody != tt.wantBody {
				t.Errorf("body = %q, want %q", gotBody, tt.wantBody)
			}

			if tt.wantCode == http.StatusInternalServerError {
				assertCacheControl(t, rec, "no-store")
			} else {
				assertCacheControl(t, rec, defaultCacheControl)
			}
			assertLastModified(t, rec, modTime)
		})
	}
}

func TestP2_ClosedPlugins(t *testing.T) {
	t.Parallel()
	const advisory = `[{"advisoryId":"WPSECADV/1","affectedVersions":"*"}]`
	const filter = `,"filter":{"wp-org-closed":[{"constraint":"*","url":"https://wordpress.org/plugins/example/","reason":"WordPress.org reports this plugin closed","id":"WPSECADV/CLOSED/example"}]}`
	const prefix = `{"packages":[],"security-advisories":`
	for _, tc := range []struct {
		path        string
		code        int
		body, cache string
		err         error
	}{
		{"wp-plugin/example", 200, prefix + advisory + filter + "}", "no-cache", nil},
		{"wpackagist-plugin/example", 200, prefix + "[]" + filter + "}", "no-cache", nil},
		{"mirror/example", 200, prefix + advisory + "}", defaultCacheControl, nil},
		{"wp-theme/example", 404, "", defaultCacheControl, nil},
		{"wp-core/example", 404, "", defaultCacheControl, nil},
		{"wp-plugin-other/example", 404, "", defaultCacheControl, nil},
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
			srv := New(store, time.Now(), map[string]bool{"example": true, "a/b": true})
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/"+tc.path+".json", http.NoBody)
			srv.ServeHTTP(rec, req)
			if rec.Code != tc.code || (tc.body != "" && rec.Body.String() != tc.body) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tc.code, tc.body)
			}
			assertCacheControl(t, rec, tc.cache)
		})
	}
}
