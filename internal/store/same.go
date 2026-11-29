package store

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// ProfileKey is who a LinkedIn profile link is of: the name after /in/,
// with its escapes read, in small letters and with each letter in one
// code point, so that every spelling of one profile has the same.
// LinkedIn reads the name in either case, and Exa's index holds one
// profile under many spellings of its link, like
// de.linkedin.com/in/J%C3%B6rg-Probe/ and www.linkedin.com/in/jörg-probe
// (Tim met someone he wrote to as new three times, 29 November 2026).
// A link that is no LinkedIn profile has none.
func ProfileKey(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "linkedin.com" && !strings.HasSuffix(host, ".linkedin.com") {
		return ""
	}
	rest, ok := strings.CutPrefix(u.Path, "/in/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return norm.NFC.String(strings.ToLower(name))
}

// keyIs says whether a link's ProfileKey is key. A link the way the app
// keeps it, https://www.linkedin.com/in/ and a name of plain letters,
// digits and dashes, is told without reading it as a link, since a check
// asks this of everyone for each profile it keeps.
func keyIs(link, key string) bool {
	if name, ok := strings.CutPrefix(link, "https://www.linkedin.com/in/"); ok && plainName(name) {
		return strings.EqualFold(name, key)
	}
	return ProfileKey(link) == key
}

// plainName says a name has only letters a to z in either case, digits and
// dashes, so its key is the name in small letters.
func plainName(name string) bool {
	for i := range len(name) {
		c := name[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-') {
			return false
		}
	}
	return name != ""
}

// joinSpellings makes one person again of everyone a build before 29
// November 2026 kept twice or more, under spellings of one link, see
// ProfileKey. The first of them stays, with their id and link, and keeps
// what Tim did on any of them: connected the earliest he did, every
// note, the draft, a rejected profile. The profile is the one read last.
// It says how many people it took out.
func (d *Data) joinSpellings() int {
	first := map[string]*Person{}
	gone := map[int64]int64{}
	for _, p := range d.People {
		k := ProfileKey(p.LinkedIn.URL)
		if k == "" {
			continue
		}
		into, ok := first[k]
		if !ok {
			first[k] = p
			continue
		}
		into.join(p)
		gone[p.ID] = into.ID
	}
	if len(gone) == 0 {
		return 0
	}
	d.People = slices.DeleteFunc(d.People, func(p *Person) bool { _, out := gone[p.ID]; return out })
	for _, r := range d.Runs {
		for i, id := range r.Links {
			if to, ok := gone[id]; ok {
				r.Links[i] = to
			}
		}
		r.Links = dedupe(r.Links)
		for i := range r.Reads {
			if to, ok := gone[r.Reads[i].PersonID]; ok {
				r.Reads[i].PersonID = to
			}
		}
	}
	d.textsChanged = true
	return len(gone)
}

// dedupe keeps the first of each id, in order.
func dedupe(ids []int64) []int64 {
	seen := map[int64]bool{}
	return slices.DeleteFunc(ids, func(id int64) bool {
		if seen[id] {
			return true
		}
		seen[id] = true
		return false
	})
}

// join takes into p what Tim did on o, the same person kept a second
// time, and o's profile when it was read later. Nothing of either is
// lost: a second note is added below, and a second draft that differs
// goes into the notes.
func (p *Person) join(o *Person) {
	if o.Connected && (!p.Connected || o.ConnectedAt.Before(p.ConnectedAt)) {
		p.Connected, p.ConnectedAt, p.ConnectedFit, p.ConnectedPlace = true, o.ConnectedAt, o.ConnectedFit, o.ConnectedPlace
	}
	p.Notes = joinText(p.Notes, o.Notes)
	switch {
	case p.Draft == "":
		p.Draft, p.DraftedAt = o.Draft, o.DraftedAt
	case o.Draft != "" && o.Draft != p.Draft:
		p.Notes = joinText(p.Notes, o.Draft)
	}
	if o.Rejected() {
		p.LinkedIn.Review = o.LinkedIn.Review
	}
	if o.FirstSeen.Before(p.FirstSeen) {
		p.FirstSeen, p.FirstRunID, p.Evidence = o.FirstSeen, o.FirstRunID, o.Evidence
	}
	for _, s := range o.FoundBy {
		i := slices.IndexFunc(p.FoundBy, func(x Sighting) bool { return x.SearchID == s.SearchID })
		switch {
		case i < 0:
			p.FoundBy = append(p.FoundBy, s)
		case s.At.After(p.FoundBy[i].At):
			p.FoundBy[i].At = s.At
		}
	}
	if o.LinkedIn.Text != "" && (p.LinkedIn.Text == "" || o.LinkedIn.TextAt.After(p.LinkedIn.TextAt)) {
		if p.ToRead || p.Name == p.LinkedIn.Handle {
			p.Name = o.Name
		}
		p.Headline, p.City = o.Headline, cmp.Or(o.City, p.City)
		url, handle, review, active := p.LinkedIn.URL, p.LinkedIn.Handle, p.LinkedIn.Review, p.LinkedIn.LastActive
		p.LinkedIn = o.LinkedIn
		p.LinkedIn.URL, p.LinkedIn.Handle, p.LinkedIn.Review = url, handle, review
		p.LinkedIn.LastActive = later(active, o.LinkedIn.LastActive)
		p.Signals, p.Score, p.Rubric = o.Signals, o.Score, o.Rubric
		p.ToRead, p.ReadError = false, ""
	}
	p.LinkedIn.LastActive = later(p.LinkedIn.LastActive, o.LinkedIn.LastActive)
	p.UpdatedAt = later(p.UpdatedAt, o.UpdatedAt)
}

// joinText adds b below a, unless a holds it already.
func joinText(a, b string) string {
	switch {
	case b == "" || strings.Contains(a, b):
		return a
	case a == "":
		return b
	}
	return a + "\n\n" + b
}

// later is the later of two times.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
