package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	const valid = `{"providers":[{"name":"example/core"}]}`
	for _, tt := range []struct {
		name, body                    string
		code                          int
		truncated, badOutput, wantErr bool
	}{
		{name: "valid", body: valid, code: http.StatusOK},
		{name: "unavailable", code: http.StatusServiceUnavailable, wantErr: true},
		{name: "truncated", body: valid, code: http.StatusOK, truncated: true, wantErr: true},
		{name: "malformed", body: "{", code: http.StatusOK, wantErr: true},
		{name: "trailing JSON", body: valid + " {}", code: http.StatusOK, wantErr: true},
		{name: "empty", body: `{"providers":[]}`, code: http.StatusOK, wantErr: true},
		{name: "output directory", body: valid, code: http.StatusOK, badOutput: true, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.truncated {
					w.Header().Set("Content-Length", "100")
				}
				w.WriteHeader(tt.code)
				w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)
			t.Chdir(t.TempDir())
			if tt.badOutput {
				if err := os.Mkdir(dst, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			err := run(t.Context(), srv.URL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("run error = %v, want error %t", err, tt.wantErr)
			}
			if !tt.wantErr {
				b, err := os.ReadFile(dst)
				if err != nil || !strings.Contains(string(b), `"example/core"`) {
					t.Errorf("generated output = %s, error = %v", b, err)
				}
			}
		})
	}
}
