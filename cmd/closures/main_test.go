package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/typisttech/wpsecadv/internal/closure"
)

func TestRefresh(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	seed := []byte(`{"inventory":"` + closure.Inventory + `","source":"` + closure.Source + `","closed":{}}`)
	if err := root.WriteFile("snapshot.json", seed, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(inventory, body string, code int, now time.Time, query string) error {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/inventory" {
				w.Write([]byte(inventory))
				return
			}
			if got := r.URL.Query().Get("request[slugs]"); got != query {
				t.Errorf("slugs = %q, want %q", got, query)
			}
			w.WriteHeader(code)
			w.Write([]byte(body))
		}))
		defer srv.Close()
		return refresh(t.Context(), root, srv.Client(), srv.URL+"/inventory", srv.URL, now)
	}
	now := time.Now().UTC()
	later := now.Add(time.Hour)
	example := closure.Observation{First: now, Last: now, Date: "2026-01-02"}
	newPlugin := closure.Observation{First: later, Last: later, Reason: "future-code"}
	want := closure.Snapshot{
		Inventory:  closure.Inventory,
		Source:     closure.Source,
		Checked:    now,
		Candidates: 2,
		Unknown:    1,
		Excluded:   1,
		Closed:     map[string]closure.Observation{"example": example},
	}
	err = run(`["example","example","../invalid","other"]`, `{
 "example":{"slug":"example","error":"closed","closed":true,"reason":false,"closed_date":"2026-01-02"},
 "other":{"error":"Plugin not found."}}`, 404, now, "example,other")
	checkSnapshot(t, root, want, err)

	want.Checked = later
	want.Excluded = 0
	want.Closed["new"] = newPlugin
	err = run(`["new"]`, `{"new":{"slug":"new","closed":true,"error":"closed","reason":"future-code"},
 "example":{"slug":"wrong","version":"1"}}`, 200, later, "example,new")
	checkSnapshot(t, root, want, err)
	for _, body := range []string{"", "{}", "invalid", `{"example":{"error":"Plugin not found."}}`, `{"example":{"slug":"example","version":"1"}}`} {
		if err := run(`["new"]`, body, 404, later, "example,new"); err == nil {
			t.Errorf("accepted %q", body)
		}
		checkSnapshot(t, root, want, nil)
	}
	for _, inventory := range []string{"", "[]", "invalid", `["../bad"]`} {
		if err := run(inventory, "{}", 200, later, ""); err == nil {
			t.Errorf("accepted %q", inventory)
		}
		checkSnapshot(t, root, want, nil)
	}
	want.Checked = later.Add(time.Hour)
	want.Unknown = 0
	delete(want.Closed, "example")
	want.Closed["new"] = closure.Observation{First: later, Last: want.Checked}
	err = run(`["new"]`, `{"example":{"slug":"example","version":"1.1"},
 "new":{"slug":"new","closed":true,"error":"closed"}}`, 200, want.Checked, "example,new")
	checkSnapshot(t, root, want, err)
}

func checkSnapshot(t *testing.T, root *os.Root, want closure.Snapshot, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	b, err := root.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	s, err := closure.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, s); diff != "" {
		t.Fatalf("snapshot (-want +got):\n%s", diff)
	}
}

func TestPublish_InvalidReplacement(t *testing.T) {
	t.Parallel()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	good := closure.Snapshot{
		Inventory: closure.Inventory,
		Source:    closure.Source,
		Closed:    map[string]closure.Observation{},
	}
	if err := publish(root, good); err != nil {
		t.Fatal(err)
	}
	invalid := good
	invalid.Checked = time.Now()
	invalid.Candidates = 1
	invalid.Closed = map[string]closure.Observation{"example": {}}
	if err := publish(root, invalid); err == nil {
		t.Fatal("published unverified closure")
	}
	checkSnapshot(t, root, good, nil)
}
