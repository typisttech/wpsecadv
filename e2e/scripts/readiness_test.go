//go:build e2escripts

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadinessProbe(t *testing.T) {
	t.Parallel()

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/packages.json" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	url := "http://" + srv.Listener.Addr().String()
	if err := probeReadiness(t.Context(), url); err == nil {
		t.Fatal("listener not serving HTTP was considered ready")
	}

	srv.Start()
	if err := probeReadiness(t.Context(), url); err != nil {
		t.Fatalf("serving listener was considered not ready: %v", err)
	}

	srv.Close()
	if err := probeReadiness(t.Context(), url); err == nil {
		t.Fatal("closed listener was considered ready")
	}
}
