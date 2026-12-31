package closure

import (
	"strings"

	"github.com/typisttech/wpsecadv/internal/composer"
)

// Filter lists confirmed closures by WordPress.org plugin slug.
type Filter map[string]bool

// ClosedPlugins returns the verified list compiled into this build.
func ClosedPlugins() Filter {
	return NewFilter(strings.Fields(closedSlugs))
}

func NewFilter(slugs []string) Filter {
	filter := make(Filter, len(slugs))
	for _, slug := range slugs {
		filter[slug] = true
	}
	return filter
}

const listName = "wp-org-closed"

func (Filter) MarshalFilter() []byte {
	return []byte(`{"metadata":true,"lists":{"` + listName + `":{"enabled":true}}}`)
}

func (f Filter) MarshalFilterFor(vendor, slug string) ([]byte, bool) {
	if vendor != "wp-plugin" && vendor != "wpackagist-plugin" {
		return nil, false
	}
	if !f[slug] || !composer.ValidNameSegment(slug) {
		// A later snapshot can list a previously absent plugin.
		return nil, true
	}
	// ValidNameSegment restricts slugs to JSON and URL safe ASCII.
	return []byte(`{"` + listName + `":[{"constraint":"*","url":"https://wordpress.org/plugins/` + slug +
		`/","reason":"WordPress.org reports this plugin closed","id":"WPSECADV/WPORG/CLOSED/PLUGIN/` + slug + `"}]}`), true
}
