package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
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
			"existing": `{"slug":"existing","error":"closed","closed":true,"reason":"future-code","reason_text":"Future reason"}`,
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
	if err := run(t.Context(), srv.Client(), srv.URL+"/inventory", srv.URL, false); err != nil {
		t.Fatal(err)
	}
	checkOfflineGeneration(t)
	got := readSnapshot(t)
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
			"existing": {First: first, Last: got.Checked, Reason: "future-code", ReasonText: "Future reason"},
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
			err := run(t.Context(), srv.Client(), srv.URL+"/inventory", srv.URL, false)
			checkUnchanged(t, err)
		})
	}
}

func seed(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("snapshot.json", []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readSnapshot(t *testing.T) Snapshot {
	t.Helper()
	data, err := os.ReadFile("snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func checkUnchanged(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("refresh unexpectedly succeeded")
	}
	got, err := os.ReadFile("snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte(previous)) {
		t.Fatal("failed refresh replaced the previous snapshot")
	}
}

func TestRun_UnwritableGoFile(t *testing.T) {
	seed(t)
	if err := os.Mkdir("closed_gen.go", 0o700); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inventory" {
			w.Write([]byte(`["new"]`))
			return
		}
		w.Write([]byte(`{"new":{"slug":"new","error":"closed","closed":true}}`))
	}))
	defer srv.Close()
	checkUnchanged(t, run(t.Context(), srv.Client(), srv.URL+"/inventory", srv.URL, false))
}

func checkOfflineGeneration(t *testing.T) {
	t.Helper()
	generated, err := os.ReadFile("closed_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("closed_gen.go"); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), nil, "", "", true); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := os.ReadFile("closed_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) == 0 || !bytes.Equal(generated, rebuilt) {
		t.Fatal("offline generation did not reproduce the published Go file")
	}
}
