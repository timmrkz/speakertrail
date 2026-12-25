package store

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/names"
)

// keyIs says whether a link's linkedin.Key is key. A link the way the app
// keeps it, https://www.linkedin.com/in/ and a name of plain letters,
// digits and dashes, is told without reading it as a link, since a check
// asks this of everyone for each profile it keeps.
func keyIs(link, key string) bool {
	if name, ok := strings.CutPrefix(link, "https://www.linkedin.com/in/"); ok && plainName(name) {
		return strings.EqualFold(name, key)
	}
	return linkedin.Key(link) == key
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

// hasLink says whether a person is known under a link, whose
// linkedin.Key is key, as their own or as one of LinkedIn.Also.
func (p *Person) hasLink(link, key string) bool {
	if p.LinkedIn.URL == link || key != "" && keyIs(p.LinkedIn.URL, key) {
		return true
	}
	for _, a := range p.LinkedIn.Also {
		if a == link || key != "" && keyIs(a, key) {
			return true
		}
	}
	return false
}

// KnownAs keeps a second link of a person's profile in LinkedIn.Also. A
// person whose link has no name in it, like /in/ACoAAB12345, takes the
// one with a name as theirs, which LinkedIn opens and Exa knows, and
// keeps their own among the others.
func (d *Data) KnownAs(p *Person, link string) {
	if p.knownAs(link) {
		d.textsChanged = true
	}
}

// knownAs is KnownAs, and says whether the person's own link changed,
// under which their text is kept.
func (p *Person) knownAs(link string) bool {
	key := linkedin.Key(link)
	if key == "" || p.hasLink(link, key) {
		return false
	}
	l := &p.LinkedIn
	if linkedin.Words(l.URL) == "" && linkedin.Words(link) != "" {
		l.Also = append(l.Also, l.URL)
		l.URL, l.Handle = link, link[strings.LastIndex(link, "/")+1:]
		return true
	}
	l.Also = append(l.Also, link)
	return false
}

// facts are what tells whose a profile is when its link does not: the
// name, as its first and family name, see names.Parts, the headline,
// the city, the roles held now and the likely year of birth.
type facts struct {
	name                  string
	first, family         string
	headline, city, roles string
	born                  int
}

// factsOf are a person's facts.
func factsOf(p *Person) facts {
	return facts{name: p.Name, headline: folded(p.Headline), city: p.City, roles: folded(p.LinkedIn.Roles), born: p.LinkedIn.BornAbout}
}

// facts are what a found profile says.
func (f Found) facts() facts {
	return facts{name: f.Name, headline: folded(f.Headline), city: f.City, roles: folded(f.Roles), born: f.BornAbout}
}

// named reads the parts of the name, once, since reading a name is
// what costs when a whole file is compared.
func (f *facts) named() {
	if f.name != "" && f.first == "" && f.family == "" {
		f.first, f.family = names.Parts(f.name)
		f.name = ""
	}
}

// samePerson says two profiles under links with different names are one
// person's, as when LinkedIn gave a profile a new link and Exa's index
// still holds the old one. Only what makes two people as good as
// certainly one counts: the same first and family name, in the same
// city, of about the same age, and the same work, the same roles at an
// organisation with a name, or the same headline of three words or more.
// A wrong match would put one person's profile under another's name,
// and a first message would be written from it, which Tim would not
// see, so a match that is only likely is none: a family name that
// changed, or two who are both "Yogalehrerin, Selbstständig" in Köln
// (the review of #146, 30 November 2026). A person with no work or city
// on their profile is told only by their link.
func samePerson(a, b *facts) bool {
	if !(sameText(a.roles, b.roles) && namedOrg(a.roles)) && !(sameText(a.headline, b.headline) && words(a.headline) >= 3) {
		return false
	}
	if a.city == "" || !strings.EqualFold(a.city, b.city) {
		return false
	}
	if a.born != 0 && b.born != 0 && (a.born-b.born > 1 || b.born-a.born > 1) {
		return false
	}
	a.named()
	b.named()
	return a.first != "" && a.first == b.first && a.family != "" && a.family == b.family
}

// words counts the words in a text, what has a letter in it, so a "·"
// or "|" between them is none.
func words(s string) int {
	n := 0
	for w := range strings.FieldsSeq(s) {
		if strings.IndexFunc(w, unicode.IsLetter) >= 0 {
			n++
		}
	}
	return n
}

// namedOrg says roles name an organisation of their own, like
// "inhaberin, studio beispiel", where many could have the same, like
// "yogalehrerin, selbstständig".
func namedOrg(roles string) bool {
	for role := range strings.SplitSeq(roles, " · ") {
		_, org, ok := strings.Cut(role, ", ")
		org = strings.TrimSpace(org)
		if ok && org != "" && !noOrg[org] {
			return true
		}
	}
	return false
}

// noOrg are what profiles write where an organisation would stand, in
// small letters, which name none.
var noOrg = map[string]bool{
	"selbstständig": true, "selbständig": true, "selbststaendig": true, "selbstaendig": true,
	"freiberuflich": true, "freiberuflerin": true, "freiberufler": true, "freelance": true,
	"freelancer": true, "self-employed": true, "self employed": true, "selfemployed": true,
	"eigenes unternehmen": true, "own business": true, "privat": true, "diverse": true,
	"various": true, "verschiedene": true, "nebenberuflich": true,
}

// folded is a text in small letters with single spaces, as facts keep
// the headline and the roles, so two are compared at once.
func folded(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// sameText says two texts of facts are the same, and not empty.
func sameText(a, b string) bool {
	return a != "" && a == b
}

// personLike finds the one person whose profile is one with these facts
// under another link, see samePerson, or nil when nobody is, or more
// than one, since then the facts do not tell whose it is. A person whose
// profile Tim rejected is never one, since what it says is not theirs.
func (d *Data) personLike(f facts) *Person {
	var like *Person
	for _, p := range d.People {
		// The city first, since most differ there, and nothing is read
		// of those.
		if p.Rejected() || f.city == "" || !strings.EqualFold(p.City, f.city) {
			continue
		}
		if pf := factsOf(p); !samePerson(&pf, &f) {
			continue
		}
		if like != nil {
			return nil
		}
		like = p
	}
	return like
}

// joinCopies makes one person again of everyone builds before 30
// November 2026 kept twice or more: under spellings of one link, see
// linkedin.Key, or under two links of one profile, see samePerson, as
// AddFound now knows them. Copies by their facts are joined only where
// each is the other's one match, and never two Tim worked on both. The first of them stays, with their id
// and link, and keeps what Tim did on any of them, see Person.join. It
// says how many people it took out.
func (d *Data) joinCopies() int {
	n := len(d.People)
	root := make([]int, n)
	for i := range root {
		root[i] = i
	}
	var find func(i int) int
	find = func(i int) int {
		if root[i] != i {
			root[i] = find(root[i])
		}
		return root[i]
	}
	union := func(i, j int) {
		a, b := find(i), find(j)
		root[max(a, b)] = min(a, b)
	}
	// One link, however spelled.
	byKey := map[string]int{}
	for i, p := range d.People {
		for _, l := range append([]string{p.LinkedIn.URL}, p.LinkedIn.Also...) {
			k := linkedin.Key(l)
			if k == "" {
				continue
			}
			if j, ok := byKey[k]; ok {
				union(i, j)
			} else {
				byKey[k] = i
			}
		}
	}
	// One profile under two links. Only those with the same first name
	// and the same roles or headline can be one, so only they are
	// compared.
	all := make([]facts, n)
	same := map[[3]string][]int{}
	for i, p := range d.People {
		all[i] = factsOf(p)
		if p.Rejected() {
			continue
		}
		f := &all[i]
		if f.roles == "" && f.headline == "" || f.city == "" {
			continue
		}
		f.named()
		for _, w := range [][2]string{{"roles", f.roles}, {"headline", f.headline}} {
			if w[1] != "" && f.first != "" {
				k := [3]string{w[0], w[1], f.first + " " + f.family + " " + strings.ToLower(f.city)}
				same[k] = append(same[k], i)
			}
		}
	}
	like := map[int]map[int]bool{}
	for _, group := range same {
		for x, i := range group {
			for _, j := range group[x+1:] {
				a, b := find(i), find(j)
				// Two Tim worked on, connected, wrote notes on or drafted
				// for, are two to him, whatever their facts say.
				if a == b || worked(d.People[i]) && worked(d.People[j]) || !samePerson(&all[i], &all[j]) {
					continue
				}
				for _, m := range [][2]int{{a, b}, {b, a}} {
					if like[m[0]] == nil {
						like[m[0]] = map[int]bool{}
					}
					like[m[0]][m[1]] = true
				}
			}
		}
	}
	for a, m := range like {
		for b := range m {
			if len(m) == 1 && len(like[b]) == 1 {
				union(a, b)
			}
		}
	}
	gone := map[int64]int64{}
	for i, p := range d.People {
		if r := find(i); r != i {
			into := d.People[r]
			into.join(p)
			gone[p.ID] = into.ID
		}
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

// worked says Tim did something on a person: connected with them, wrote
// notes on them or has a draft for them.
func worked(p *Person) bool {
	return p.Connected || p.Notes != "" || p.Draft != ""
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
// time, and o's profile when it is the better, see betterText. Nothing of either is
// lost: a second note is added below, and a second draft that differs
// goes into the notes.
func (p *Person) join(o *Person) {
	if o.Connected && (!p.Connected || o.ConnectedAt.Before(p.ConnectedAt)) {
		p.Connected, p.ConnectedAt, p.ConnectedFit, p.ConnectedPlace = true, o.ConnectedAt, o.ConnectedFit, o.ConnectedPlace
	}
	// The later snooze stays, so a copy a run made does not bring back
	// someone Tim set aside. Someone he connected with waits for
	// nothing, as in Connect.
	if o.SnoozedUntil.After(p.SnoozedUntil) {
		p.SnoozedUntil, p.SnoozedAt = o.SnoozedUntil, o.SnoozedAt
	}
	if p.Connected {
		p.SnoozedUntil, p.SnoozedAt = time.Time{}, time.Time{}
	}
	p.Unknown, p.LinkedIn.Unknown = p.Unknown.With(o.Unknown), p.LinkedIn.Unknown.With(o.LinkedIn.Unknown)
	p.Notes = joinText(p.Notes, o.Notes)
	switch {
	case p.Draft == "":
		p.Draft, p.DraftedAt = o.Draft, o.DraftedAt
	case o.Draft != "" && o.Draft != p.Draft:
		p.Notes = joinText(p.Notes, o.Draft)
	}
	// Tim's own rejection of either holds for both. A copy the model or
	// the app rejected brings that rejection on its judgement or its cut,
	// never in the review, which would undo his.
	if o.LinkedIn.Review == "rejected" {
		p.LinkedIn.Review = o.LinkedIn.Review
	}
	// The earlier rejection stays, as Rejected showed it.
	if !o.RejectedAt.IsZero() && (p.RejectedAt.IsZero() || o.RejectedAt.Before(p.RejectedAt)) {
		p.RejectedAt = o.RejectedAt
	}
	// The later coming back stays, as New showed it.
	if o.BackAt.After(p.BackAt) {
		p.BackAt = o.BackAt
	}
	// The later judgement stays, since it read the newer brief or text.
	if o.Judgement != nil && (p.Judgement == nil || o.Judgement.At.After(p.Judgement.At)) {
		j := *o.Judgement
		p.Judgement = &j
	}
	keepOwnRejection(p)
	// Tim opening one copy again holds for both, otherwise the app's cut
	// of either stays, and the next CutLongTail reads it again.
	if a := o.AutoRejected; a != nil && (p.AutoRejected == nil || a.TakenBack) {
		c := *a
		p.AutoRejected = &c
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
	if betterText(o.LinkedIn, p.LinkedIn) {
		if p.ToRead || p.Name == p.LinkedIn.Handle {
			p.Name = o.Name
		}
		p.Headline, p.City = cmp.Or(o.Headline, p.Headline), cmp.Or(o.City, p.City)
		url, handle, review, also, active, more := p.LinkedIn.URL, p.LinkedIn.Handle, p.LinkedIn.Review, p.LinkedIn.Also, p.LinkedIn.LastActive, p.LinkedIn.Unknown
		p.LinkedIn = o.LinkedIn
		p.LinkedIn.Unknown = o.LinkedIn.Unknown.With(more)
		p.LinkedIn.URL, p.LinkedIn.Handle, p.LinkedIn.Review, p.LinkedIn.Also = url, handle, review, also
		p.LinkedIn.LastActive = later(active, o.LinkedIn.LastActive)
		p.Signals, p.Score, p.Rubric = o.Signals, o.Score, o.Rubric
		p.ToRead, p.ReadError = false, ""
	}
	p.LinkedIn.LastActive = later(p.LinkedIn.LastActive, o.LinkedIn.LastActive)
	p.UpdatedAt = later(p.UpdatedAt, o.UpdatedAt)
	for _, l := range append([]string{o.LinkedIn.URL}, o.LinkedIn.Also...) {
		p.knownAs(l)
	}
}

// betterText says o's profile text is the one to keep over p's: a page
// Tim pasted over one Exa wrote, which is older, see Person.take, and
// else the one read last.
func betterText(o, p LinkedIn) bool {
	switch {
	case o.Text == "":
		return false
	case p.Text == "":
		return true
	case fromExa(o.Text) != fromExa(p.Text):
		return fromExa(p.Text)
	}
	return o.TextAt.After(p.TextAt)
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
