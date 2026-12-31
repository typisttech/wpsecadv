package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const previous = `{
 "inventory":"https://wp-packages.org/api/packages/wp-plugin/closed",
 "source":"https://api.wordpress.org/plugins/info/1.2/",
 "checked":"1999-12-01T00:00:00Z",
 "candidates":3,
 "unknown":0,
 "excluded":0,
 "closed":{
  "existing":{"firstVerified":"1999-11-01T00:00:00Z","lastVerified":"1999-12-01T00:00:00Z"},
  "missing":{"firstVerified":"1999-11-01T00:00:00Z","lastVerified":"1999-12-01T00:00:00Z"},
  "reopened":{"firstVerified":"1999-11-01T00:00:00Z","lastVerified":"1999-12-01T00:00:00Z"}
 }
}`

func TestRun(t *testing.T) {
	seed(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inventory" {
			w.Write([]byte(`["new","new","../invalid","unknown","wrong"]`))
			return
		}
		// Only answer for requested slugs, including those dropped by Roots.
		results := map[string]string{
			"existing": `{"slug":"existing","error":"closed","closed":true,"reason":"future-code","reason_text":"Future \u0060reason\ufeff"}`,
			"new":      `{"slug":"new","error":"closed","closed":true,"reason":false,"closed_date":"1999-12-10"}`,
			"reopened": `{"slug":"reopened","version":"1.1"}`,
			"wrong":    `{"slug":"different","error":"closed","closed":true}`,
			"unknown":  `{"error":"Plugin not found."}`,
		}
		entries := make(map[string]jsontext.Value)
		for slug := range strings.SplitSeq(r.URL.Query().Get("request[slugs]"), ",") {
			if value, ok := results[slug]; ok {
				entries[slug] = jsontext.Value(value)
			}
		}
		if err := json.MarshalWrite(w, entries); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	if err := run(t.Context(), srv.Client(), srv.URL+"/inventory", srv.URL); err != nil {
		t.Fatal(err)
	}
	got := publishedSnapshot(t)
	first := time.Date(1999, 11, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(1999, 12, 1, 0, 0, 0, 0, time.UTC)
	want := Snapshot{
		Inventory:  Inventory,
		Source:     Source,
		Checked:    got.Checked,
		Candidates: 6,
		Unknown:    3,
		Excluded:   1,
		Closed: map[string]Observation{
			"existing": {First: first, Last: got.Checked, Reason: "future-code", ReasonText: "Future `reason\ufeff"},
			"new":      {First: got.Checked, Last: got.Checked, Date: "1999-12-10"},
			"missing":  {First: first, Last: last},
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("published snapshot (-want +got):\n%s", diff)
	}
}

func TestRun_KeepPreviousSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name, inventory, body string
		status                int
	}{
		{"empty inventory", "[]", "", 200},
		{"invalid inventory", `["../bad"]`, "", 200},
		{"malformed inventory", "invalid", "", 200},
		{"empty response", `["new"]`, "", 200},
		{"empty batch", `["new"]`, "{}", 200},
		{"malformed batch", `["new"]`, "invalid", 200},
		{"generic 404", `["new"]`, `{"existing":{"error":"Plugin not found."}}`, 404},
		{"version in 404", `["new"]`, `{"existing":{"slug":"existing","version":"1"}}`, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seed(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/inventory" {
					w.Write([]byte(tc.inventory))
					return
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			err := run(t.Context(), srv.Client(), srv.URL+"/inventory", srv.URL)
			checkUnchanged(t, err)
		})
	}
}

func seed(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("closed_gen.go", []byte("package closure"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("snapshot.json", []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
}

func publishedSnapshot(t *testing.T) Snapshot {
	t.Helper()
	data, err := os.ReadFile("closed_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "closed_gen.go", data, 0); err != nil {
		t.Fatalf("invalid generated Go: %v", err)
	}
	data, err = os.ReadFile("snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func checkUnchanged(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("refresh unexpectedly succeeded")
	}
	got, err := os.ReadFile("closed_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "package closure" {
		t.Fatal("failed refresh replaced the previous Go file")
	}
	got, err = os.ReadFile("snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte(previous)) {
		t.Fatal("failed refresh replaced the previous snapshot")
	}
}

func TestRebuildMissingLookup(t *testing.T) {
	seed(t)
	if err := os.Remove("closed_gen.go"); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), nil, "", ""); err != nil {
		t.Fatal(err)
	}
	got := publishedSnapshot(t)
	want, err := Parse([]byte(previous))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("offline generation changed observations (-want +got):\n%s", diff)
	}
}
