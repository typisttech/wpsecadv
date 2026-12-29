package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNew_SpecificRepository(t *testing.T) {
	t.Parallel()

	const plugin = "/specific/plugin/shared"
	const theme = "/specific/theme/shared"
	const pluginBody = `[{"advisoryId":"plugin"}]`
	const themeBody = `[{"advisoryId":"theme"}]`
	meta := func(prefix string) string {
		return strings.Replace(packagesJSON, "/p2/%package%.json", prefix+"/p2/%package%.json", 1)
	}
	body := func(advisories string) string {
		return `{"packages":[],"security-advisories":` + advisories + "}"
	}
	srv, _ := newTestServerWithData(map[string][]byte{
		"wp-plugin/shared": []byte(pluginBody),
		"wp-theme/shared":  []byte(themeBody),
	})
	for path, want := range map[string]string{
		plugin + "/packages.json":                       meta(plugin),
		theme + "/packages.json":                        meta(theme),
		plugin + "/p2/vendor/alias.json":                body(pluginBody),
		theme + "/p2/vendor/alias.json":                 body(themeBody),
		plugin + "/p2/vendor/alias~dev.json":            "",
		plugin + "/p2/vendor/alias%2Fother.json":        "",
		"/specific/other/shared/packages.json":          "",
		"/specific/plugin/shared%2Ffoo/packages.json":   "",
		"/specific/plugin/missing/p2/vendor/alias.json": "",
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
			if want == "" {
				if rec.Code != http.StatusNotFound {
					t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
				}
			} else if rec.Code != http.StatusOK || rec.Body.String() != want || rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("status = %d, body = %q, want JSON %q", rec.Code, rec.Body.String(), want)
			}
		})
	}
}
