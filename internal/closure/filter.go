package closure

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/typisttech/wpsecadv/internal/composer"
)

type filter struct {
	closed map[string]bool
}

// New loads one plugin slug per line from path.
func New(path string) (*filter, error) { //nolint:revive // Callers only need MarshalFilterFor.
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("open directory: %w", err)
	}
	defer root.Close()
	data, err := root.ReadFile(filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("read list: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("closed plugin list is empty")
	}
	closed := make(map[string]bool)
	for line := range strings.Lines(string(data)) {
		slug := strings.TrimSpace(line)
		if !composer.ValidNameSegment(slug) {
			return nil, fmt.Errorf("invalid plugin slug %q", slug)
		}
		closed[slug] = true
	}
	return &filter{closed: closed}, nil
}

func (f *filter) MarshalFilterFor(vendor, slug string) ([]byte, bool) {
	if vendor != "wp-plugin" && vendor != "wpackagist-plugin" {
		return nil, false
	}
	if !f.closed[slug] {
		// A later refresh can add this plugin to the list.
		return nil, true
	}
	// ValidNameSegment restricts slugs to JSON and URL safe ASCII.
	return []byte(`{"wp-org-closed":[{"constraint":"*","url":"https://wordpress.org/plugins/` + slug +
		`/","reason":"Roots WP Packages lists this plugin as closed","id":"WPSECADV/WPORG/CLOSED/PLUGIN/` + slug + `"}]}`), true
}
