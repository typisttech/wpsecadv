package closure_test

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestNewRejectsEmptyList(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "plugins.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := closure.New(path); err == nil {
		t.Fatal("expected an error for an empty plugin list")
	}
}
