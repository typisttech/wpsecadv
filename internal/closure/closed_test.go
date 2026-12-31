package closure_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/typisttech/wpsecadv/internal/closure"
)

const closedPluginsPath = "../../data/roots/closed/plugins.txt"

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	plugins, err := closure.New("testdata/plugins.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor string
		slug   string
	}{
		{"wp-plugin", "display-widgets"},
		{"wpackagist-plugin", "display-widgets"},
		{"wp-plugin", "scroll-watcher"},
		{"wpackagist-plugin", "scroll-watcher"},
	} {
		t.Run(tc.vendor+"/"+tc.slug, func(t *testing.T) {
			data, _ := plugins.MarshalFilterFor(tc.vendor, tc.slug)
			want := `"WPSECADV/WPORG/CLOSED/PLUGIN/` + tc.slug + `"`
			if !bytes.Contains(data, []byte(want)) {
				t.Errorf("expected closure ID %s in %s", want, data)
			}
		})
	}
}

func TestClosedPluginsNotEmpty(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(closedPluginsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		t.Fatal("generated plugin list is empty")
	}
}
