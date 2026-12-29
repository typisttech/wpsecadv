//go:build e2escripts && e2econtainer

package main

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestServerReady(t *testing.T) {
	url := os.Getenv("WPSECADV_SERVER_URL")
	if url == "" {
		t.Fatal("WPSECADV_SERVER_URL environment variable is not set")
	}
	endpoint := strings.TrimRight(url, "/") + "/packages.json"
	// #nosec G704 -- E2E probes the configured test server.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		t.Fatalf("build readiness request: %v", err)
	}
	client := &http.Client{
		Timeout: time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req) // #nosec G704 -- E2E probes the configured test server.
	if err != nil {
		t.Fatalf("perform readiness request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readiness HTTP status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}
