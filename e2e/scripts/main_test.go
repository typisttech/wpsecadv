//go:build e2escripts

package main

import (
	"errors"
	"fmt"
	"io/fs"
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

func serverURL(t *testing.T) string {
	t.Helper()

	if url := os.Getenv("WPSECADV_SERVER_URL"); url != "" {
		return url
	}

	repo := localAdvisoryRepo(t, filepath.Join("..", ".."), os.Getenv("ADVISORIES_DIR"))
	srv := httptest.NewServer(server.New(repo, time.Now().UTC()))
	t.Cleanup(srv.Close)
	return srv.URL
}

func localAdvisoryRepo(t *testing.T, root, dir string) *advisory.Repo {
	t.Helper()

	useDefault := dir == ""
	if useDefault {
		dir = filepath.Join("assets", "advisories")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	repo, err := advisory.NewRepo(dir)
	if useDefault && errors.Is(err, fs.ErrNotExist) {
		workspace := t.TempDir()
		out := filepath.Join(workspace, "advisories")
		//nolint:gosec // The command is fixed and the arguments are local fixture paths.
		cmd := exec.CommandContext(t.Context(), "go", "run", "../../internal/advisory/gen",
			"-data", filepath.Join(root, "data"),
			"-out", out,
			"-tmp", filepath.Join(workspace, "stage"),
		)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generating advisory snapshot: %v\n%s", err, output)
		}
		repo, err = advisory.NewRepo(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return repo
}
