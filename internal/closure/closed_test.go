package closure_test

import (
	"os"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

const closedPluginsPath = "../../data/roots/closed/plugins.txt"

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	plugins, err := closure.New(closedPluginsPath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(closedPluginsPath)
	if err != nil {
		t.Fatal(err)
	}
	slugs := strings.Fields(string(data))
	if len(slugs) == 0 {
		t.Fatal("generated plugin list is empty")
	}
	for _, slug := range slugs {
		for _, vendor := range []string{"wp-plugin", "wpackagist-plugin"} {
			if data, _ := plugins.MarshalFilterFor(vendor, slug); len(data) == 0 {
				t.Fatalf("missing closure for %s/%s", vendor, slug)
			}
		}
	}
}
