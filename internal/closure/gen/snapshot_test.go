package main

import (
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	snapshot, err := Parse([]byte(closure.SnapshotJSON))
	if err != nil {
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
