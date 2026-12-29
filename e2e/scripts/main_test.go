//go:build e2escripts

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"golang.org/x/mod/semver"
)

func TestScripts(t *testing.T) {
	srvURL := os.Getenv("WPSECADV_SERVER_URL")
	if srvURL == "" {
		t.Fatal("WPSECADV_SERVER_URL environment variable is not set")
	}
	t.Logf("server URL: %q", srvURL)

	var us bool
	if slices.Contains([]string{"1", "true"}, os.Getenv("UPDATE_SCRIPTS")) {
		t.Log("Updating test scripts")
		us = true
	}

	testscript.Run(t, testscript.Params{
		Dir:           "testdata",
		UpdateScripts: us,
		Setup: func(e *testscript.Env) error {
			e.Vars = append(e.Vars,
				"COMPOSER_NO_INTERACTION=true",
				"COMPOSER_NO_AUDIT=true",
				"COMPOSER_NO_BLOCKING=true",
				"COMPOSER_ROOT_VERSION=0.0.1",
				"WPSECADV_SERVER_URL="+srvURL,
			)

			dir := os.Getenv("TESTSCRIPT_COMPOSER_CACHE_DIR")
			dir = strings.TrimSpace(dir)
			if dir != "" {
				e.Vars = append(e.Vars, "COMPOSER_CACHE_DIR="+dir)
			}

			for _, name := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "SSL_CERT_FILE"} {
				if value := os.Getenv(name); value != "" {
					e.Vars = append(e.Vars, name+"="+value)
				}
			}

			return nil
		},
		Condition: func(cond string) (bool, error) {
			targ, ok := strings.CutPrefix(cond, "composer:")
			if !ok {
				return false, fmt.Errorf("unknown condition: %s", cond)
			}

			// This is set by the image.
			cur := os.Getenv("COMPOSER_VERSION")
			cur = "v" + cur
			if cur == "" || !semver.IsValid(cur) {
				// Assume latest composer version when running outside containers.
				return true, nil
			}

			targ = "v" + targ + ".0"

			if !semver.IsValid(targ) {
				return false, fmt.Errorf("invalid composer version: %q", targ)
			}

			return semver.Compare(cur, targ) >= 0, nil
		},
	})
}

func TestServerReady(t *testing.T) {
	url := os.Getenv("WPSECADV_SERVER_URL")
	if url == "" {
		t.Fatal("WPSECADV_SERVER_URL environment variable is not set")
	}
	if err := probeReadiness(t.Context(), url); err != nil {
		t.Fatal(err)
	}
}

func probeReadiness(ctx context.Context, url string) error {
	endpoint := strings.TrimRight(url, "/") + "/packages.json"
	// #nosec G704 -- E2E probes the configured test server.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return fmt.Errorf("build readiness request: %w", err)
	}
	client := &http.Client{
		Timeout: time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req) // #nosec G704 -- E2E probes the configured test server.
	if err != nil {
		return fmt.Errorf("perform readiness request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readiness HTTP status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	return nil
}
