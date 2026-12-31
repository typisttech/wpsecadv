//go:build e2escripts

package main

import (
	"encoding/json/v2"
	"os"
	"testing"

	"github.com/typisttech/wpsecadv/internal/advisory"
)

func TestLocalAdvisoryRepo_GeneratesMissingDefault(t *testing.T) {
	t.Parallel()

	if os.Getenv("WPSECADV_SERVER_URL") != "" || os.Getenv("ADVISORIES_DIR") != "" {
		t.Skip("local advisory generation is only used with the default directory")
	}

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	const fixtureDir = "data/test/core"
	if err := root.MkdirAll(fixtureDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const id = "test/example"
	const fixture = `{
		"advisoryId": "` + id + `",
		"title": "Example advisory",
		"reportedAt": "2026-01-01 00:00:00",
		"sources": [{"name": "Test", "remoteId": "example"}],
		"affectedVersions": "<1.0.0"
	}`
	if err := root.WriteFile(fixtureDir+"/example.json", []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := localAdvisoryRepo(t, root.Name(), "")
	raw, err := repo.MarshalAdvisoriesFor("wp-core", "wordpress")
	if err != nil {
		t.Fatal(err)
	}
	var got []advisory.Advisory
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != id {
		t.Errorf("core advisories = %s, want one advisory with ID %q", raw, id)
	}
}
