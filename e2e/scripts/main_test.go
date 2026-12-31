//go:build e2escripts

package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/typisttech/wpsecadv/internal/advisory"
	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/server"
	"golang.org/x/mod/semver"
)

func TestScripts(t *testing.T) {
	version := composerVersion(t)
	t.Logf("Composer: %s", version)
	srvURL := serverURL(t)
	t.Logf("server URL: %q", srvURL)

	var us bool
	if slices.Contains([]string{"1", "true"}, os.Getenv("UPDATE_SCRIPTS")) {
		t.Log("Updating test scripts")
		us = true
	}

	testscript.Run(t, testscript.Params{
		Dir: "testdata",
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"manifest": manifest,
			"exitcode": exitCode,
		},
		UpdateScripts: us,
		Setup: func(e *testscript.Env) error {
			e.Vars = append(e.Vars,
				"COMPOSER_NO_INTERACTION=true",
				"COMPOSER_NO_AUDIT=true",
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

			targ = "v" + targ + ".0"

			if !semver.IsValid(targ) {
				return false, fmt.Errorf("invalid composer version: %q", targ)
			}

			return semver.Compare(version, targ) >= 0, nil
		},
	})
}

func composerVersion(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "composer", "--no-ansi", "--version").Output()
	if err != nil {
		t.Fatalf("composer --version: %v", err)
	}
	var version string
	if _, err := fmt.Sscanf(string(out), "Composer version %s", &version); err != nil || !semver.IsValid("v"+version) {
		t.Fatalf("unexpected composer --version output: %q", out)
	}
	return "v" + version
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
	filter, err := closure.New(closed)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.New(repo, filter, time.Now().UTC()))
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
