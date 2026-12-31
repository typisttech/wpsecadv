package closure_test

import (
	"os"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	const path = "../../data/roots/closed/plugins.txt"
	plugins, err := closure.New(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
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
