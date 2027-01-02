package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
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

func TestNew_P2Routing(t *testing.T) {
	t.Parallel()

	srv, modTime := newTestServerWithData(map[string][]byte{"foo/bar": []byte("[]")})
	for _, tt := range []struct {
		method, path  string
		status        int
		header, value string
	}{
		{http.MethodHead, "/p2/foo/bar.json", http.StatusOK, "Content-Type", "application/json"},
		{http.MethodPost, "/p2/foo/bar.json", http.StatusMethodNotAllowed, "Allow", "GET, HEAD"},
		{http.MethodGet, "/p2/foo/bar~dev.json", http.StatusNotFound, "X-Content-Type-Options", "nosniff"},
		{http.MethodGet, "/p2/foo/missing.json", http.StatusNotFound, "Content-Type", "text/plain; charset=utf-8"},
	} {
		t.Run(tt.method+tt.path, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
			srv.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if got := rec.Header().Get(tt.header); got != tt.value {
				t.Errorf("%s = %q, want %q", tt.header, got, tt.value)
			}
			assertCacheControl(t, rec, defaultCacheControl)
			assertLastModified(t, rec, modTime)
		})
	}
}

func TestNew_FollowsAdvisoryChanges(t *testing.T) {
	t.Parallel()

	data := make(map[string][]byte)
	srv, _ := newTestServerWithData(data)
	for _, array := range []string{"[1]", "[2]"} {
		data["foo/bar"] = []byte(array)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/p2/foo/bar.json", http.NoBody)
		srv.ServeHTTP(rec, req)
		want := `{"packages":[],"security-advisories":` + array + "}"
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("got %d %q, want 200 %q", rec.Code, rec.Body, want)
		}
	}
}
