//go:build e2escripts && e2econtainer

package main

import (
	"os"
	"testing"
)

func TestServerReady(t *testing.T) {
	url := os.Getenv("WPSECADV_SERVER_URL")
	if url == "" {
		t.Fatal("WPSECADV_SERVER_URL environment variable is not set")
	}
	if err := probeReadiness(t.Context(), url); err != nil {
		t.Fatal(err)
	}
}
