package closure

import (
	"strings"

	"github.com/typisttech/wpsecadv/internal/composer"
)

// Filter maps closed plugin slugs to true.
type Filter map[string]bool

// ClosedPlugins returns the Roots list compiled into this build.
func ClosedPlugins() Filter {
	f := make(Filter)
	for slug := range strings.FieldsSeq(closedSlugs) {
		f[slug] = true
	}
	return f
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
		// A later refresh can add this plugin to the list.
		return nil, true
	}
	// ValidNameSegment restricts slugs to JSON and URL safe ASCII.
	return []byte(`{"` + listName + `":[{"constraint":"*","url":"https://wordpress.org/plugins/` + slug +
		`/","reason":"Roots WP Packages lists this plugin as closed","id":"WPSECADV/WPORG/CLOSED/PLUGIN/` + slug + `"}]}`), true
}
