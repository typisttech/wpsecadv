//go:build e2escripts

package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

type repositoryManifest struct {
	MetadataURL string `json:"metadata-url"`
	Filter      struct {
		Lists map[string]*struct {
			Enabled *bool          `json:"enabled,omitzero"`
			Other   jsontext.Value `json:",embed"`
		} `json:"lists"`
		Other jsontext.Value `json:",embed"`
	} `json:"filter"`
	Other jsontext.Value `json:",embed"`
}

// Keep the repository URL stable when enabling the list during an upgrade.
func manifest(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) > 1 || (len(args) == 1 && args[0] != "--disable-closures") {
		ts.Fatalf("usage: manifest [--disable-closures]")
	}
	base := strings.TrimRight(ts.Getenv("WPSECADV_SERVER_URL"), "/")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/packages.json", http.NoBody)
	ts.Check(err)
	resp, err := http.DefaultClient.Do(req)
	ts.Check(err)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		ts.Fatalf("packages.json: %s", resp.Status)
	}
	var repo repositoryManifest
	ts.Check(json.UnmarshalRead(resp.Body, &repo))
	list := repo.Filter.Lists["wp-org-closed"]
	if list == nil || !strings.HasPrefix(repo.MetadataURL, "/") {
		ts.Fatalf("expected wp-org-closed and a metadata path in packages.json")
	}
	if len(args) == 1 {
		list.Enabled = new(false)
	}
	repo.MetadataURL = base + repo.MetadataURL
	data, err := json.Marshal(repo)
	ts.Check(err)
	ts.Check(os.WriteFile(ts.MkAbs("packages.json"), data, 0o600))
}

// exitcode checks a failing command and keeps its output for assertions.
func exitCode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exitcode status program [args...]")
	}
	want, err := strconv.Atoi(args[0])
	ts.Check(err)
	err = ts.Exec(args[1], args[2:]...)
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != want {
		ts.Fatalf("expected exit status %d, got %v", want, err)
	}
}
