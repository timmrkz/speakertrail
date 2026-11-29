// Package linkedin says whose LinkedIn profile a link is, the one place
// that does. A person in the app is one profile, whatever the spelling
// of its link: LinkedIn reads the name after /in/ in either case, and
// Exa's index holds one profile under many spellings, like
// de.linkedin.com/in/J%C3%B6rg-Probe/, www.linkedin.com/in/jörg-probe
// with the ö in one code point or two, or /in/jörg-probe/de for a
// profile in a second language (Tim met someone he wrote to as new three
// times, 29 November 2026). The app never requests LinkedIn: it only
// reads the links it is given.
package linkedin

import (
	"net/url"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Link gives a LinkedIn profile's link the way the app keeps it,
// https://www.linkedin.com/in/ and the name in its own capitals, or
// nothing for any other link, like a company page or a profile's
// activity. A profile in a second language is the profile.
func Link(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !onLinkedIn(u) {
		return ""
	}
	path := strings.TrimSuffix(u.Path, "/")
	if i := strings.LastIndex(path, "/"); strings.Count(path, "/") == 3 && len(path)-i == 3 {
		path = path[:i]
	}
	if !strings.HasPrefix(path, "/in/") || strings.Count(path, "/") != 2 || len(path) == len("/in/") {
		return ""
	}
	return "https://www.linkedin.com" + path
}

// Key is whose profile a link is: the name after /in/, with its escapes
// read, in small letters and with each letter in one code point, so that
// every spelling of one profile has the same. A link that is no LinkedIn
// profile has none.
func Key(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !onLinkedIn(u) {
		return ""
	}
	rest, ok := strings.CutPrefix(u.Path, "/in/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return Name(name)
}

// Name is the name after /in/ of a link, already read from its escapes,
// as Key gives it.
func Name(name string) string {
	return norm.NFC.String(strings.ToLower(name))
}

// Words is the name in a profile's link as words, like "erika beispiel"
// for /in/erika-beispiel-71, empty for a link with none, like
// /in/ACoAAB12345, which LinkedIn gives for a profile in a list of
// connections or messages.
func Words(link string) string {
	var words []string
	for w := range strings.SplitSeq(Key(link), "-") {
		// LinkedIn adds numbers and letters, like 71 or 7a1b2c3, to tell
		// people of the same name apart. They are no part of a name.
		if w != "" && !strings.ContainsAny(w, "0123456789") {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}

// onLinkedIn says a link is on linkedin.com or one of its countries.
func onLinkedIn(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com")
}
