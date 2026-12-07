package search_test

import (
	"slices"
	"testing"

	"github.com/timmrkz/speakertrail/internal/search"
)

// The window hands every link of a page, so the cap counts profile links
// only: a page whose profile links come after thousands of others still
// says whose it is, and other sites and pages are left out (#109).
func TestPageLinksCountOnlyProfiles(t *testing.T) {
	hrefs := make([]string, 0, 6003)
	for range 6000 {
		hrefs = append(hrefs, "https://www.linkedin.com/feed/")
	}
	hrefs = append(hrefs,
		"https://www.linkedin.com/in/mara-beispiel/overlay/contact-info/",
		"/in/mara-beispiel/recent-activity/all/",
		"https://example.com/in/jonas-probe/",
	)
	if got := search.PageLinks(hrefs); !slices.Equal(got, []string{"mara-beispiel"}) {
		t.Errorf("PageLinks = %v", got)
	}
	// The page's own link is read from the same links.
	if got := search.OwnLink(hrefs, "Mara Beispiel"); got != "https://www.linkedin.com/in/mara-beispiel" {
		t.Errorf("OwnLink = %q", got)
	}
	many := make([]string, 0, search.MaxPageLinks+1)
	for range search.MaxPageLinks {
		many = append(many, "/in/mara-beispiel/")
	}
	many = append(many, "/in/jonas-probe/")
	if got := search.PageLinks(many); !slices.Equal(got, []string{"mara-beispiel"}) {
		t.Errorf("past the cap: %v", got)
	}
}
