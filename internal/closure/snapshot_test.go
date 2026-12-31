package closure_test

import (
	"encoding/json/v2"
	"os"
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Closed map[string]struct{} `json:"closed"`
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	got := closure.ClosedPlugins()
	if len(got) != len(snapshot.Closed) {
		t.Fatalf("got %d closed plugins, want %d", len(got), len(snapshot.Closed))
	}
	for slug := range snapshot.Closed {
		if !got[slug] {
			t.Fatalf("missing closed plugin %q", slug)
		}
	}
}
