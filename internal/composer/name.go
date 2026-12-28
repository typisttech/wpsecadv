// Package composer validates Composer package names.
package composer

import "regexp"

var slugPattern = regexp.MustCompile(`^[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`)

// ValidNameSegment reports whether s is a valid Composer vendor or slug.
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
