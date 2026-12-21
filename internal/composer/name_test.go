package composer_test

import (
	"testing"

	"github.com/typisttech/wpsecadv/internal/composer"
)

func TestValidNameSegment(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"wp-plugin", "foo--bar", "a.b_2", "0"} {
		if !composer.ValidNameSegment(s) {
			t.Errorf("rejected valid segment %q", s)
		}
	}
	for _, s := range []string{"", ".", "..", "a/b", "Upper", "-foo", "foo.", "a---b", "a__b"} {
		if composer.ValidNameSegment(s) {
			t.Errorf("accepted invalid segment %q", s)
		}
	}
}
