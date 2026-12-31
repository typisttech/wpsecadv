//go:build e2epolicy

package policy_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/typisttech/wpsecadv/internal/server"
)

const (
	policyName    = "wp-org-closed"
	closedPackage = "wpackagist-plugin/example"
	closedID      = "WPSECADV/CLOSED/example"
	advised       = "wp-plugin/example"
	advisoryID    = "WPSECADV/TEST/example"
	control       = "wp-plugin/control"
)

type advisoryFixture struct{}

func (advisoryFixture) MarshalAdvisoriesFor(vendor, slug string) ([]byte, error) {
	if vendor+"/"+slug != advised {
		return nil, fs.ErrNotExist
	}

	return []byte(`[{
		"advisoryId": "WPSECADV/TEST/example",
		"title": "Fixture security advisory",
		"affectedVersions": "*",
		"reportedAt": "2026-01-01 12:00:00",
		"sources": [{"name": "Fixture", "remoteId": "example"}]
	}]`), nil
}

func TestComposer_OptIn(t *testing.T) {
	t.Parallel()

	composer := findComposer(t)
	version := composer.run(t, t.TempDir(), 0, "--version")
	if strings.HasPrefix(version, "Composer version 2.9.") {
		t.Skip("Composer 2.9 is covered by the upgrade compatibility test")
	}

	installBlockExit := lockedInstallBlockExit(version)
	var installOnlyUpdateExit int
	if installBlockExit == 0 {
		installOnlyUpdateExit = 2
	}
	srv := httptest.NewServer(server.New(advisoryFixture{}, time.Now(), map[string]bool{"example": true}))
	t.Cleanup(srv.Close)

	seed := t.TempDir()
	writeProject(t, seed, srv.URL, closedPackage, nil, nil)
	composer.run(t, seed, 0, "update", "--no-audit")
	lock := readFile(t, filepath.Join(seed, "composer.lock"))
	assertLockedPackage(t, lock)

	report := map[string]any{"block": false, "audit": "report"}
	strict := map[string]any{"block": true, "audit": "fail"}
	all := map[string]any{"block": true, "audit": "fail", "block-scope": "all"}
	installOnly := map[string]any{"block": true, "audit": "fail", "block-scope": "install"}

	for _, tc := range []struct {
		name        string
		policies    map[string]any
		repoFilter  map[string]bool
		reported    bool
		auditExit   int
		updateExit  int
		installExit int
	}{
		{name: "unconfigured"},
		{name: "disabled", policies: map[string]any{policyName: false}},
		{name: "repository-only", repoFilter: map[string]bool{policyName: true}},
		{name: "unrelated-policy", policies: map[string]any{"unrelated": report}},
		{name: "report-only", policies: map[string]any{policyName: report}, reported: true},
		{name: "fail-only", policies: map[string]any{policyName: map[string]any{"block": false, "audit": "fail"}}, reported: true, auditExit: 1},
		{name: "strict-update", policies: map[string]any{policyName: strict}, reported: true, auditExit: 1, updateExit: 2},
		{
			name: "strict-install", policies: map[string]any{policyName: installOnly}, reported: true, auditExit: 1,
			updateExit: installOnlyUpdateExit, installExit: installBlockExit,
		},
		{name: "strict-all", policies: map[string]any{policyName: all}, reported: true, auditExit: 1, updateExit: 2, installExit: installBlockExit},
		{name: "repository-disabled", policies: map[string]any{policyName: all}, repoFilter: map[string]bool{policyName: false}},
		{name: "ignored-for-blocking", policies: map[string]any{policyName: map[string]any{
			"block": true, "audit": "fail", "block-scope": "all",
			"ignore": map[string]any{closedPackage: map[string]any{"on-audit": false, "reason": "fixture exception"}},
		}}, reported: true, auditExit: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeProject(t, dir, srv.URL, closedPackage, tc.policies, tc.repoFilter)
			lockPath := filepath.Join(dir, "composer.lock")
			writeFile(t, lockPath, lock)

			out := composer.run(t, dir, tc.auditExit, "audit", "--locked", "--format=json")
			assertAudit(t, out, closedPackage, tc.reported, false)
			out = composer.run(t, dir, tc.installExit, "install")
			assertBlocking(t, out, tc.installExit == 2)
			if got := readFile(t, lockPath); !bytes.Equal(got, lock) {
				t.Fatal("audit or install changed the existing lockfile")
			}

			freshDir := t.TempDir()
			writeProject(t, freshDir, srv.URL, closedPackage, tc.policies, tc.repoFilter)
			out = composer.run(t, freshDir, tc.updateExit, "update", "--no-audit")
			assertBlocking(t, out, tc.updateExit == 2)
			if tc.updateExit == 0 {
				assertLockedPackage(t, readFile(t, filepath.Join(freshDir, "composer.lock")))
			}
		})
	}

	t.Run("remove-opt-in-from-existing-lock", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "composer.lock"), lock)
		writeProject(t, dir, srv.URL, closedPackage, map[string]any{policyName: all}, nil)
		assertAudit(t, composer.run(t, dir, 1, "audit", "--locked", "--format=json"), closedPackage, true, false)

		writeProject(t, dir, srv.URL, closedPackage, nil, nil)
		assertAudit(t, composer.run(t, dir, 0, "audit", "--locked", "--format=json"), closedPackage, false, false)
		composer.run(t, dir, 0, "install")
		composer.run(t, dir, 0, "require", control+":1.0.0", "--no-audit")
		composer.run(t, dir, 0, "remove", control, "--no-audit")
		assertLockedPackage(t, readFile(t, filepath.Join(dir, "composer.lock")))
	})
}

func TestComposer_UpgradeCompatibility(t *testing.T) {
	t.Parallel()

	composer := findComposer(t)
	version := composer.run(t, t.TempDir(), 0, "--version")
	legacyClient := strings.HasPrefix(version, "Composer version 2.9.")

	var upgraded, reopened atomic.Bool
	url := serveUpgrade(t, &upgraded, &reopened)

	cleanDir := t.TempDir()
	writeProject(t, cleanDir, url, closedPackage, nil, nil)
	composer.run(t, cleanDir, 0, "update")
	cleanLockPath := filepath.Join(cleanDir, "composer.lock")
	originalLock := readFile(t, cleanLockPath)
	assertLockedPackage(t, originalLock)

	advisedDir := t.TempDir()
	writeProject(t, advisedDir, url, advised, nil, nil)
	noBlocking := "--no-blocking"
	if legacyClient {
		noBlocking = "--no-security-blocking"
	}
	composer.run(t, advisedDir, 0, "update", "--no-audit", noBlocking)

	var originalAdvisories jsontext.Value
	for _, afterUpgrade := range []bool{false, true} {
		t.Logf("checking existing repository configuration with upgrade applied = %v", afterUpgrade)
		upgraded.Store(afterUpgrade)
		if afterUpgrade {
			expireManifest(t, cleanDir)
			expireManifest(t, advisedDir)
		}
		cleanAudit := composer.run(t, cleanDir, 0, "audit", "--locked", "--format=json")
		assertAudit(t, cleanAudit, closedPackage, false, false)
		composer.run(t, cleanDir, 0, "install")
		if got := readFile(t, cleanLockPath); !bytes.Equal(got, originalLock) {
			t.Fatal("audit or install changed the existing lockfile")
		}

		freshDir := t.TempDir()
		writeProject(t, freshDir, url, closedPackage, nil, nil)
		composer.run(t, freshDir, 0, "update")
		assertLockedPackage(t, readFile(t, filepath.Join(freshDir, "composer.lock")))

		out := composer.run(t, advisedDir, 1, "audit", "--locked", "--format=json")
		assertAudit(t, out, advised, false, true)
		advisories := decodeAudit(t, out).Advisories
		if !afterUpgrade {
			originalAdvisories = advisories
		} else if !bytes.Equal(advisories, originalAdvisories) {
			t.Errorf("Composer advisory changed after upgrade:\nBefore: %s\nAfter: %s", originalAdvisories, advisories)
		}
		out = composer.run(t, advisedDir, 2, "update", "--no-audit")
		if !strings.Contains(out, "security advisories") {
			t.Fatalf("expected advisory blocking diagnostic, got:\n%s", out)
		}
		assertBlocking(t, out, false)
		composer.run(t, advisedDir, 0, "install")
	}

	if legacyClient {
		return
	}

	t.Run("mixed-findings-and-reopen", func(t *testing.T) {
		policies := map[string]any{policyName: map[string]any{"block": true, "audit": "fail", "block-scope": "all"}}
		writeProject(t, advisedDir, url, advised, policies, nil)
		out := composer.run(t, advisedDir, 1, "audit", "--locked", "--format=json")
		assertAudit(t, out, advised, true, true)

		writeProject(t, cleanDir, url, closedPackage, policies, nil)
		lockPath := filepath.Join(cleanDir, "composer.lock")
		lock := readFile(t, lockPath)
		assertAudit(t, composer.run(t, cleanDir, 1, "audit", "--locked", "--format=json"), closedPackage, true, false)
		installBlockExit := lockedInstallBlockExit(version)
		assertBlocking(t, composer.run(t, cleanDir, installBlockExit, "install"), installBlockExit == 2)

		reopened.Store(true)
		assertAudit(t, composer.run(t, cleanDir, 0, "audit", "--locked", "--format=json"), closedPackage, false, false)
		assertBlocking(t, composer.run(t, cleanDir, 0, "install"), false)
		assertAudit(t, composer.run(t, advisedDir, 1, "audit", "--locked", "--format=json"), advised, false, true)
		if got := readFile(t, lockPath); !bytes.Equal(got, lock) {
			t.Fatal("reopening changed the existing lockfile")
		}
	})
}

func serveUpgrade(t *testing.T, upgraded, reopened *atomic.Bool) string {
	t.Helper()

	modTime := time.Now()
	open := server.New(advisoryFixture{}, modTime, nil)
	closed := server.New(advisoryFixture{}, modTime, map[string]bool{"example": true})
	// Use the previous repository manifest's discovery and advisory fields.
	const legacyManifest = `{
		"metadata-url": "/p2/%package%.json",
		"available-package-patterns": ["*/*"],
		"security-advisories": {"metadata": true}
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !upgraded.Load() && r.URL.Path == "/packages.json" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(legacyManifest))
			return
		}
		if upgraded.Load() && !reopened.Load() {
			closed.ServeHTTP(w, r)
			return
		}
		open.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Composer 2.10 ignores block-scope on custom policies. Their blocking
// always applies to updates, and Composer 2.11 added custom install scope.
func lockedInstallBlockExit(version string) int {
	if strings.HasPrefix(version, "Composer version 2.10.") {
		return 0
	}
	return 2
}

type auditReport struct {
	Advisories jsontext.Value `json:"advisories"`
	Filter     jsontext.Value `json:"filter"`
}

func decodeAudit(t *testing.T, out string) auditReport {
	t.Helper()

	var audit auditReport
	body, _, _ := strings.Cut(out, "\n--- stderr ---\n")
	if err := json.Unmarshal([]byte(body), &audit); err != nil {
		t.Fatalf("decoding Composer audit: %v\n%s", err, out)
	}
	return audit
}

func assertBlocking(t *testing.T, out string, blocked bool) {
	t.Helper()
	if strings.Contains(out, policyName) != blocked {
		t.Fatalf("expected policy blocking diagnostic = %v, got:\n%s", blocked, out)
	}
}

func assertAudit(t *testing.T, out, name string, closed, security bool) {
	t.Helper()

	audit := decodeAudit(t, out)

	type finding struct {
		ID          string `json:"id"`
		PackageName string `json:"packageName"`
		ListName    string `json:"listName"`
	}
	var findings map[string][]finding
	if len(audit.Filter) > 0 && string(audit.Filter) != "[]" {
		if err := json.Unmarshal(audit.Filter, &findings); err != nil {
			t.Fatalf("decoding Composer filter findings: %v\n%s", err, out)
		}
	}
	if closed {
		got := findings[name]
		if len(got) != 1 || got[0] != (finding{ID: closedID, PackageName: name, ListName: policyName}) {
			t.Errorf("expected the closed finding for %s, got:\n%s", name, out)
		}
	} else if len(findings) != 0 {
		t.Errorf("unexpected filter findings:\n%s", out)
	}
	if strings.Contains(string(audit.Advisories), advisoryID) != security {
		t.Errorf("expected advisory finding = %v, got:\n%s", security, out)
	}
}

func assertLockedPackage(t *testing.T, lock []byte) {
	t.Helper()

	var data struct {
		Packages []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Packages) != 1 || data.Packages[0].Name != closedPackage || data.Packages[0].Version != "1.0.0" {
		t.Fatalf("expected only %s at 1.0.0 in composer.lock, got %+v", closedPackage, data.Packages)
	}
}

func writeProject(t *testing.T, dir, url, name string, policies map[string]any, repoFilter map[string]bool) {
	t.Helper()

	repo := map[string]any{"type": "composer", "url": url}
	if repoFilter != nil {
		repo["filter"] = repoFilter
	}
	config := map[string]any{"secure-http": false}
	if policies != nil {
		config["policy"] = policies
	}
	metapackage := func(name string) map[string]any {
		return map[string]any{
			"type": "package",
			"package": map[string]string{
				"name": name, "version": "1.0.0", "type": "metapackage",
			},
		}
	}
	project := map[string]any{
		"name": "test/policy",
		"repositories": []map[string]any{
			repo, metapackage(name), metapackage(control), {"packagist.org": false},
		},
		"require": map[string]string{name: "1.0.0"},
		"config":  config,
	}
	data, err := json.Marshal(project, jsontext.WithIndent("  "))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "composer.json"), data)
}

type composerCommand string

func findComposer(t *testing.T) composerCommand {
	t.Helper()

	name := os.Getenv("TEST_COMPOSER")
	if name == "" {
		name = "composer"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return composerCommand(path)
}

func (c composerCommand) run(t *testing.T, dir string, wantExit int, args ...string) string {
	t.Helper()

	flags := []string{"--no-interaction", "--no-plugins", "--no-scripts", "--no-ansi"}
	cmd := exec.CommandContext(
		t.Context(),
		string(c),
		append(flags, args...)...,
	) // #nosec G204 -- Tests choose the local Composer executable and arguments.
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"COMPOSER_HOME=" + filepath.Join(dir, ".composer"),
		"COMPOSER_CACHE_DIR=" + filepath.Join(dir, "cache"),
		"COMPOSER_ROOT_VERSION=1.0.0",
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := stdout.String() + "\n--- stderr ---\n" + stderr.String()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("composer %v: %v\n%s", args, err, out)
	}
	if got := cmd.ProcessState.ExitCode(); got != wantExit {
		t.Fatalf("composer %v: exit %d, want %d\n%s", args, got, wantExit, out)
	}
	return out
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) // #nosec G304 -- Test callers use paths in t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Composer reuses a repository manifest for ten minutes after an upgrade.
func expireManifest(t *testing.T, dir string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files, err := fs.Glob(root.FS(), "cache/repo/*/packages.json")
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one cached manifest, got %v: %v", files, err)
	}
	expired := time.Now().Add(-601 * time.Second)
	if err := root.Chtimes(files[0], expired, expired); err != nil {
		t.Fatal(err)
	}
}
