package advisory

import "regexp"

var slugPattern = regexp.MustCompile(`^[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`)

// ValidNameSegment reports whether s has the syntax used for Composer package name segment, i.e: vendor and slug.
func ValidNameSegment(s string) bool {
	switch s {
	case "":
		return false
	case "wp-core",
		"wp-plugin",
		"wpackagist-plugin",
		"wp-theme",
		"wpackagist-theme",
		"roots",
		"wordpress",
		"wordpress-no-content":
		return true
	default:
		return slugPattern.MatchString(s)
	}
}
