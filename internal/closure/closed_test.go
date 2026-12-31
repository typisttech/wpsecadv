package closure_test

import (
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
	"github.com/typisttech/wpsecadv/internal/composer"
)

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	plugins := closure.ClosedPlugins()
	if len(plugins) == 0 {
		t.Fatal("generated plugin list is empty")
	}
	for slug := range plugins {
		if !composer.ValidNameSegment(slug) {
			t.Fatalf("invalid plugin slug %q", slug)
		}
		for _, vendor := range []string{"wp-plugin", "wpackagist-plugin"} {
			if data, _ := plugins.MarshalFilterFor(vendor, slug); len(data) == 0 {
				t.Fatalf("missing closure for %s/%s", vendor, slug)
			}
		}
	}
}
