package closure

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/typisttech/wpsecadv/internal/composer"
)

func TestClosedSlugs(t *testing.T) {
	t.Parallel()
	slugs := strings.Fields(closedSlugs)
	if len(slugs) == 0 {
		t.Fatal("generated plugin list is empty")
	}
	for i, slug := range slugs {
		if !composer.ValidNameSegment(slug) {
			t.Fatalf("invalid plugin slug %q", slug)
		}
		if i > 0 && slugs[i-1] >= slug {
			t.Fatalf("expected unique sorted slugs, got %q followed by %q", slugs[i-1], slug)
		}
	}
}

func TestClosedPlugins(t *testing.T) {
	t.Parallel()
	filter := ClosedPlugins()
	for slug := range strings.FieldsSeq(closedSlugs) {
		for _, vendor := range []string{"wp-plugin", "wpackagist-plugin"} {
			data, _ := filter.MarshalFilterFor(vendor, slug)
			var result struct {
				Entries []struct {
					ID string `json:"id"`
				} `json:"wp-org-closed"`
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatalf("%s/%s: %v", vendor, slug, err)
			}
			if len(result.Entries) != 1 || result.Entries[0].ID != "WPSECADV/WPORG/CLOSED/PLUGIN/"+slug {
				t.Fatalf("unexpected finding for %s/%s: %s", vendor, slug, data)
			}
		}
	}
}
