//go:build e2escripts

package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/server"
	"golang.org/x/mod/semver"
)

func TestScripts(t *testing.T) {
	srvURL := serverURL(t)
	t.Logf("server URL: %q", srvURL)

	var us bool
	if slices.Contains([]string{"1", "true"}, os.Getenv("UPDATE_SCRIPTS")) {
		t.Log("Updating test scripts")
		us = true
	}

	fixtures, err := filepath.Abs("testdata/closure")
	if err != nil {
		t.Fatal(err)
	}
	testscript.Run(t, testscript.Params{
		Dir: "testdata",
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"publish":  publish,
			"exitcode": exitCode,
		},
		UpdateScripts: us,
		Setup: func(e *testscript.Env) error {
			e.Vars = append(e.Vars,
				"COMPOSER_NO_INTERACTION=true",
				"COMPOSER_NO_AUDIT=true",
				"COMPOSER_NO_BLOCKING=true",
				"COMPOSER_ROOT_VERSION=0.0.1",
				"WPSECADV_SERVER_URL="+srvURL,
				"FIXTURES="+fixtures,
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

func serverURL(t *testing.T) string {
	t.Helper()

	if url := os.Getenv("WPSECADV_SERVER_URL"); url != "" {
		return url
	}

	dir := assetPath("ADVISORIES_DIR", "assets/advisories")
	repo, err := advisory.NewRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	closed := assetPath("CLOSED_PLUGINS_FILE", "assets/closed-plugins.txt")
	handler, err := server.New(repo, time.Now().UTC(), closed)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.URL
}

func assetPath(key, fallback string) string {
	path := os.Getenv(key)
	if path == "" {
		path = fallback
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join("..", "..", path)
}
