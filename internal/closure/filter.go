package closure

import "github.com/typisttech/wpsecadv/internal/composer"

// Filter lists confirmed closures by WordPress.org plugin slug.
type Filter map[string]bool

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

func (Filter) CoversVendor(vendor string) bool {
	return vendor == "wp-plugin" || vendor == "wpackagist-plugin"
}

func (f Filter) MarshalFilterFor(vendor, slug string) []byte {
	if !f.CoversVendor(vendor) || !f[slug] || !composer.ValidNameSegment(slug) {
		return nil
	}
	// ValidNameSegment restricts slugs to JSON and URL safe ASCII.
	return []byte(`{"` + listName + `":[{"constraint":"*","url":"https://wordpress.org/plugins/` + slug +
		`/","reason":"WordPress.org reports this plugin closed","id":"WPSECADV/WPORG/CLOSED/PLUGIN/` + slug + `"}]}`)
}
