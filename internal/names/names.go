// Package names finds the parts of a person's name as LinkedIn and Exa
// show it, where titles, degrees, pronouns, emoji and a tagline can stand
// beside it, like "Dr. med. Mara Beispiel", "Mara Beispiel, MBA
// (sie/ihr)" or "Beispiel, Mara". It is the one place that says what a
// first name is.
//
// It reads the name the way a person would: titles before it, degrees
// after it, and the profile's link to find the name among other words,
// since LinkedIn makes the link from the first and the family name, like
// linkedin.com/in/mara-beispiel-4b1a2c93. Where the name and its link
// disagree on the order, the name as written wins, since the person page
// shows it and a handle can be written either way. No list of
// first names is needed, so a name never seen before is read as well as
// a common one.
// See docs/names.md for how well it reads the forms profiles use.
package names

import (
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// First is the first name, to greet someone by, in the case a greeting
// writes it, "Mara" of "MARA BEISPIEL". A nickname they show, like
// "Mimi" in "Mara (Mimi) Beispiel", is the name they go by. The link is
// their profile's, or empty. It is empty when neither the name nor the
// link holds a first name for sure, like "Dr. Beispiel", which is a
// title and a family name, or "Weber" alone. "Jonas Probe" at
// /in/probe-jonas is Jonas: the name as the person wrote it says the
// order, since a handle can be written either way.
func First(name, link string) string {
	return firstOf(read(name), link)
}

// firstOf is First of a name read.
//
// A greeting with a family name reads as an insult in German, "Hallo
// Probe", so where one word alone could be either name, it is empty and
// the draft greets without one (Tim, 7 December 2026). Where the name and
// its link put its words in opposite orders, the name wins, since the
// person page shows it and a handle is written either way (Tim, 15
// December 2026).
func firstOf(n parsed, link string) string {
	if n.business {
		// A firm, "Kanzlei Probe & Partner", names nobody to greet.
		return ""
	}
	if n.nick != "" {
		return cased(n.nick)
	}
	// The first name as written: the given name where the name says
	// which it is, the first of two words or more, or one word followed
	// by an initial, LinkedIn's own short form "Mara B.". One word
	// alone, "Weber" or "Mara", may be either name.
	written := ""
	switch {
	case n.given != "":
		written = n.given
	case len(n.words) > 1 || len(n.words) == 1 && n.short:
		written = n.words[0]
	}
	// The link orders the name's own words first. A tagline's words can
	// make a link too, "Mara Beispiel | Yoga Köln" at /in/yoga-koeln, so
	// other words count only joined to one of the name's own, as in
	// "Tischlerei Holtkamp – Bernd Holtkamp", or where the name's own
	// are fewer than two, as in "Gründerin & CEO Leonie Fuchs".
	own := func(a, b string) bool {
		if len(n.words) < 2 || n.given != "" {
			return true
		}
		for _, w := range n.words {
			if fold(w) == fold(a) || fold(w) == fold(b) {
				return true
			}
		}
		return false
	}
	// The words in the order the name says, the given name first where
	// it says which it is, as "PROBE Jonas" does.
	order := n.words
	if link != "" && n.given != "" && len(n.words) > 0 && n.words[0] != n.given {
		order = []string{n.given}
		for _, w := range n.words {
			if w != n.given {
				order = append(order, w)
			}
		}
	}
	byIt, turned := byLink(order, link, own)
	if byIt == "" && !n.titled {
		// After a title the name follows, so a word of a role or a
		// business, "Praxis" in "Praxis Dr. Ulrike Probe" at
		// praxis-probe, is none.
		byIt, turned = byLink(n.all, link, own)
	}
	if turned && fold(byIt) != fold(written) {
		// A link the other way round is the name's only in Tim's case,
		// the first two words the name writes, "Jonas Probe" at
		// probejonas. Otherwise it may join the family name with a trade
		// or a role, like coaching-probe for "Jonas Probe | Coaching" or
		// probe-coach for "Coach Jonas Probe", and nothing is sure.
		return ""
	}
	first := written
	if byIt != "" && fold(byIt) != fold(written) {
		// The written first word is no name, like "Coach" in "Coach Mara
		// Beispiel" at mara-beispiel, and the link finds the name.
		first = byIt
	} else if written != "" && len(n.words) > 1 && behind(written, n, link) {
		// The link starts the name with a word the name leaves out, like
		// petra-hausmann-coaching for "Hausmann Coaching", so the written
		// first word is the family name.
		return ""
	}
	if first == "" && (n.titled || n.initialed) || first != "" && !latin(first) {
		// A link can hold the first name the name leaves out, like
		// annette-beispiel for "Dr. Beispiel", or writes in Latin letters.
		if w := fromLink(n, link); w != "" {
			first = w
		}
	}
	return cased(first)
}

// behind says whether a profile's link holds a word the name leaves
// out right before its first word, which another word of the name
// follows, as petra-hausmann-coaching holds Petra before "Hausmann
// Coaching". A word of a tagline, like "Coach" in "Mara Beispiel |
// Coach" at coach-mara-beispiel, is no name.
func behind(first string, n parsed, link string) bool {
	p := pieces(link)
	if len(p) < 3 {
		return false
	}
	own, seen := map[string]bool{}, map[string]bool{}
	for _, w := range n.words {
		own[fold(w)] = true
	}
	for _, w := range n.all {
		seen[fold(w)] = true
	}
	for k := 1; k+1 < len(p); k++ {
		if p[k] == fold(first) && own[p[k+1]] && p[k+1] != p[k] && !seen[p[k-1]] && len([]rune(p[k-1])) >= 3 && !title(p[k-1], true) && !degree(p[k-1]) {
			return true
		}
	}
	return false
}

// Family is the last word of the family name, "Beispiel" of "Mara von
// Beispiel". It is empty when the name has one word and no title before
// it, since that word is more likely a first name.
func Family(name string) string {
	return familyOf(read(name))
}

// familyOf is Family of a name read.
func familyOf(n parsed) string {
	switch {
	case n.family != "":
		return n.family
	case len(n.words) >= 2 || (n.titled || n.initialed) && len(n.words) == 1:
		return n.words[len(n.words)-1]
	}
	return ""
}

// parsed is a name as read: its own words in the order written, every
// word with letters in all of it, for the link to order, whether a title
// or only initials stood before them, a nickname, and the given and
// family name where the name says which is which, as "Beispiel, Mara"
// does.
type parsed struct {
	words, all                         []string
	titled, initialed, short, business bool
	nick, given, family                string
}

// read reads a name.
func read(name string) parsed {
	name = plain(name)
	var n parsed
	name, n.nick = nickname(name)
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '-' && r != '\'' }) {
		// "Dipl.-Psych." falls apart into "Dipl" and "-Psych", which is
		// "Psych", a title.
		if w = strings.Trim(w, "-'"); w != "" {
			n.all = append(n.all, w)
		}
	}
	// What follows a bar, a slash or a colon is a tagline, or the name in
	// other letters, like "Олена Бондар | Olena Bondar", which a greeting
	// in Latin letters takes.
	segments := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("|/:", r) })
	if len(segments) == 0 {
		return n
	}
	name = segments[0]
	if !latin(name) {
		for _, s := range segments[1:] {
			if latin(s) {
				name = s
				break
			}
		}
	}
	before, after, comma := strings.Cut(name, ",")
	n.business = business(before)
	n.words, n.titled, n.initialed = wordsOf(before)
	n.short = len(n.words) == 1 && shortened(before)
	switch {
	case comma && familyOnly(n.words):
		// "Beispiel, Mara" is the family name, then the given name. After
		// a comma there are degrees most often, like "Mara Beispiel,
		// MBA", so only a family name before it, like "Beispiel" or "von
		// Beispiel", and a name after it read that way.
		given, _, initialed := wordsOf(after)
		family := n.words[len(n.words)-1]
		switch {
		case len(given) > 0 && named(given, family):
			n.given, n.family = given[0], family
			n.words = append(given, n.words...)
		case len(given) == 0 && initialed:
			// "Beispiel, M." holds no first name.
			n.initialed, n.family = true, family
		}
	case len(n.words) >= 2 && capitals(n.words[0]) && len([]rune(n.words[0])) > 2 && !capitals(n.words[1]):
		// "BEISPIEL Mara" writes the family name first, in capitals. Two
		// capitals, like "MJ", are more often initials.
		n.given, n.family = n.words[1], n.words[0]
	}
	return n
}

// shortened says whether a name is one word followed by an initial,
// like "Mara B.", the form LinkedIn shows a name in to those outside a
// person's network: the first name and the initial of the family name.
func shortened(name string) bool {
	var words []string
	for _, w := range strings.Fields(split(name)) {
		if w = strings.TrimFunc(w, edge); strings.IndexFunc(w, unicode.IsLetter) >= 0 {
			words = append(words, w)
		}
	}
	if len(words) != 2 {
		return false
	}
	r := []rune(words[1])
	return len(r) == 2 && unicode.IsUpper(r[0]) && r[1] == '.'
}

// business says whether a name is a firm's, with "& Partner", like
// "Kanzlei Probe & Partner", which no person's name holds. A legal form,
// like "GmbH" in "Probe GmbH", is no word of a name, see wordsOf, so
// "Probe GmbH" is one word alone, and "Mara Probe e.K." is Mara's firm.
func business(name string) bool {
	fields := strings.Fields(split(name))
	for i, w := range fields {
		switch {
		case w == "&" && i+1 < len(fields) && partners[strings.ToLower(strings.TrimSuffix(fields[i+1], "."))]:
			return true
		case w != "&" && strings.IndexFunc(w, unicode.IsLetter) < 0:
			// A dash or an emoji ends the name, and what follows is a
			// tagline, "Mara Beispiel – Probe & Partner".
			return false
		}
	}
	return false
}

// legalForms are the legal forms of a business, spelt as they are, so
// "Ek", a family name, is not "e.K.".
var legalForms = set("GmbH", "gGmbH", "UG", "AG", "KG", "OHG", "GbR", "e.K.", "e.Kfr.",
	"e.Kfm.", "PartG", "mbB", "KGaA", "Ltd", "Ltd.", "LLC", "Inc", "Inc.", "PLC", "B.V.", "SARL")

// partners are the words after "&" in the name of a firm, "& Partner",
// "& Co.", "& Söhne".
var partners = set("partner", "partners", "partnerin", "partnerinnen", "co", "cie", "söhne", "sohn", "kollegen", "team")

// familyOnly says whether the words before a comma are a family name
// alone, one word with particles, like "von Beispiel" or "Van Dijk".
func familyOnly(words []string) bool {
	others := 0
	for _, w := range words {
		if !particles[strings.ToLower(w)] {
			others++
		}
	}
	return len(words) > 0 && others == 1
}

// named says whether the words after a comma are a given name, not
// degrees or credentials. Those are written in capitals, like "ICF ACC",
// so a word in capitals is a name only where the family name is in
// capitals too, as in "BEISPIEL, MARA".
func named(given []string, family string) bool {
	for _, w := range given {
		if degree(w) || capitals(w) && !capitals(family) {
			return false
		}
	}
	return true
}

// capitals says whether a word of more than one letter is written in
// capitals only.
func capitals(w string) bool {
	return len([]rune(w)) > 1 && w == strings.ToUpper(w) && w != strings.ToLower(w)
}

// wordsOf finds the words of a name, whether a title stood before them,
// and whether only initials did, like "M." in "M. Beispiel".
func wordsOf(name string) (out []string, titled, initialed bool) {
	lower := name == strings.ToLower(name)
	fields := strings.Fields(split(name))
	for i, w := range fields {
		w = strings.TrimFunc(w, edge)
		lettered := strings.IndexFunc(w, unicode.IsLetter) >= 0
		switch {
		case !lettered && len(out) == 0:
			// An emoji before the name.
			continue
		case fields[i] == "·" && len(out) == 1 && i+1 < len(fields) && named1(strings.TrimFunc(fields[i+1], edge)):
			// An emoji between two names, "Mara 🌿 Beispiel", parts
			// them. After two words it starts a tagline.
			continue
		case !lettered || strings.HasPrefix(w, "#") || strings.HasPrefix(w, "@"):
			// A dash, a dot, an emoji or a hashtag after it ends the name.
			return trim(out), titled, initialed
		case len(out) > 0 && !lower && small(w) && !particles[w]:
			// A word in small letters after it, like "für" or "geb.",
			// starts a tagline or a maiden name. "von" and "de" are part
			// of the family name.
			return trim(out), titled, initialed
		case len(out) == 0 && (initial(w) || capitals(w) && len([]rune(w)) == 2 && i+1 < len(fields) && !title(w, titled)):
			// "M." and "H.-J." before a name are initials, and so are two
			// capitals, "MJ Beispiel".
			initialed = true
			continue
		case len(out) == 0 && (title(w, titled) || diplom(fields, i)):
			titled = true
			continue
		case legalForms[w]:
			// "GmbH" or "e.K." names a firm's legal form, no person.
			continue
		case len(out) > 0 && titles[strings.ToLower(strings.TrimSuffix(w, "."))] && nameAfter(fields[i+1:]):
			// A title after a word, "Praxis Dr. Ulrike Sander" or
			// "Zahnarzt Dr. Ben Probe", starts the name, and what stood
			// before it is a role or a business.
			out, titled, initialed = nil, true, false
			continue
		}
		out = append(out, w)
	}
	return trim(out), titled, initialed
}

// nameAfter says whether a name follows a title, after any more titles,
// as in "Dr. med. Mara", but not in "Mara Beispiel, Dr. med.".
func nameAfter(fields []string) bool {
	for _, f := range fields {
		f = strings.TrimFunc(f, edge)
		switch {
		case named1(f) && !title(f, true):
			return true
		case !title(f, true):
			return false
		}
	}
	return false
}

// named1 says whether a word can be a name, with a capital first and
// no degree, like "Beispiel" but not "MBA" or "für".
func named1(w string) bool {
	r := []rune(w)
	return len(r) > 1 && unicode.IsUpper(r[0]) && !degree(w) && !capitals(w)
}

// initial says whether a word is an initial, like "M." or "H.-J.".
func initial(w string) bool {
	letters := 0
	for _, r := range w {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return strings.HasSuffix(w, ".") && letters <= 2 && !titles[strings.ToLower(strings.TrimSuffix(w, "."))]
}

// diplom says whether the word at i is the subject of a diploma, like
// "Betriebswirtin" in "Dipl. Betriebswirtin Tanja Röder": it follows
// "Dipl." and two words of the name follow it.
func diplom(fields []string, i int) bool {
	if i == 0 || i+2 >= len(fields) {
		return false
	}
	before := strings.ToLower(strings.TrimSuffix(fields[i-1], "."))
	return before == "dipl" && !small(fields[i])
}

// split puts a space after the dot of a title written onto the name, so
// "Dr.Mara" reads as "Dr. Mara". "Dr.-Ing" and "Mag.a" stay one word.
func split(name string) string {
	r := []rune(name)
	var b strings.Builder
	for i, c := range r {
		b.WriteRune(c)
		if c == '.' && i+1 < len(r) && unicode.IsUpper(r[i+1]) {
			b.WriteRune(' ')
		}
	}
	return b.String()
}

// edge says whether a character at the edge of a word is no part of the
// name, like an emoji or a sparkle written onto it. A dot and a hyphen
// stay, since they mark titles and initials.
func edge(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '.' && r != '-' && r != '#' && r != '@'
}

// plain writes a name in plain letters: bold, italic, script and wide
// letters, and small capitals, as the letters they style, emoji and
// other symbols as a dot between words, so "Mara🌿Beispiel" is two
// words, and spaces nobody sees as spaces.
func plain(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(name) {
		switch {
		case smallCapitals[r] != 0:
			b.WriteRune(smallCapitals[r])
		case r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' || unicode.Is(unicode.Variation_Selector, r):
			// Joiners and selectors inside an emoji, and a space of no
			// width.
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) || unicode.Is(unicode.Cs, r) || unicode.Is(unicode.Co, r):
			b.WriteString(" · ")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// smallCapitals are the small capital letters some write a name in, like
// "ᴋᴀᴛʜᴀʀɪɴᴀ", which no normal form makes plain.
var smallCapitals = map[rune]rune{
	'ᴀ': 'a', 'ʙ': 'b', 'ᴄ': 'c', 'ᴅ': 'd', 'ᴇ': 'e', 'ꜰ': 'f', 'ɢ': 'g',
	'ʜ': 'h', 'ɪ': 'i', 'ᴊ': 'j', 'ᴋ': 'k', 'ʟ': 'l', 'ᴍ': 'm', 'ɴ': 'n',
	'ᴏ': 'o', 'ᴘ': 'p', 'ǫ': 'q', 'ʀ': 'r', 'ꜱ': 's', 'ᴛ': 't', 'ᴜ': 'u',
	'ᴠ': 'v', 'ᴡ': 'w', 'ʏ': 'y', 'ᴢ': 'z',
}

// nickname takes the nickname out of a name: one word in quotes, like
// "Mara „Mimi“ Beispiel", in brackets, like "Mara (Mimi) Beispiel", or
// after "aka". A nickname stands between the first and the family name,
// before any bar, slash or colon, so a role or a maiden name at the end,
// "Mara Beispiel (Inhaberin) | Atelier", is none. What else stands in
// brackets, pronouns, a maiden name or "(FH)", is taken out too, and
// everything after a bracket that is never closed.
func nickname(name string) (rest, nick string) {
	head, tail := name, ""
	if i := strings.IndexAny(name, "|/:"); i >= 0 {
		head, tail = name[:i], name[i:]
	}
	lettered := func(s string) bool { return strings.IndexFunc(s, unicode.IsLetter) >= 0 }
	var b strings.Builder
	fields := strings.Fields(head)
	inside := func(i, after int) bool {
		return lettered(strings.Join(fields[:i], " ")) && after < len(fields) && lettered(strings.Join(fields[after:], " "))
	}
	for i := 0; i < len(fields); i++ {
		w := fields[i]
		switch {
		case strings.EqualFold(w, "aka") && i+1 < len(fields):
			if nickable(fields[i+1]) && inside(i, i+2) {
				nick = cmpOr(nick, fields[i+1])
			}
			i++
			continue
		case quotes(w):
			if inner := strings.TrimFunc(w, isQuote); nickable(inner) && inside(i, i+1) {
				nick = cmpOr(nick, inner)
			}
			continue
		}
		b.WriteString(w)
		b.WriteByte(' ')
	}
	head = b.String()
	for {
		i := strings.IndexAny(head, "([")
		if i < 0 {
			break
		}
		j := strings.IndexAny(head[i:], ")]")
		if j < 0 {
			return head[:i], nick
		}
		inner := strings.TrimSpace(head[i+1 : i+j])
		if nickable(inner) && lettered(head[:i]) && lettered(head[i+j:]) {
			nick = cmpOr(nick, inner)
		}
		head = head[:i] + " " + head[i+j+1:]
	}
	return head + unbracket(tail), nick
}

// unbracket takes out what stands in brackets, and everything after a
// bracket that is never closed.
func unbracket(s string) string {
	for {
		i := strings.IndexAny(s, "([")
		if i < 0 {
			return s
		}
		j := strings.IndexAny(s[i:], ")]")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + " " + s[i+j+1:]
	}
}

// nickable says whether a word can be a nickname: one word with a
// capital first, not in capitals only like "(FH)", and no title or
// degree.
func nickable(w string) bool {
	r := []rune(w)
	if len(r) < 2 || !unicode.IsUpper(r[0]) || capitals(w) || degree(w) || title(w, true) {
		return false
	}
	for _, c := range r {
		if !unicode.IsLetter(c) && c != '-' {
			return false
		}
	}
	return true
}

// quotes says whether a word stands in quotes.
func quotes(w string) bool {
	r := []rune(w)
	return len(r) > 2 && isQuote(r[0]) && isQuote(r[len(r)-1])
}

func isQuote(r rune) bool {
	return strings.ContainsRune(`"“”„«»'‘’‚`, r)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// latin says whether a word holds a Latin letter, the script a greeting
// here is written in.
func latin(w string) bool {
	return strings.IndexFunc(w, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) >= 0
}

// trim takes the degrees and initials off the end of the name, but never
// its first word.
func trim(w []string) []string {
	for len(w) > 1 && degree(w[len(w)-1]) {
		w = w[:len(w)-1]
	}
	return w
}

// byLink is the first name of the two words of the name the profile's
// link joins: the link finds the name among other words, "marabeispiel"
// joins Mara and Beispiel in "Coach Mara Beispiel", and the name says
// which of the two comes first. Two words joined make sure the link is
// made from the name, not a business or a slogan that holds one of its
// words. The pair that stands first in the link counts. It is empty when
// the link says nothing. "von" and "van" start no first name, so
// von-probe-jonas joins Probe and Jonas. Turned says the link has the two
// the other way round, "beispielmara", so it may be made from something
// else, see firstOf. Where the two stand apart in the name as well, with
// a word between them that is no particle, it is empty.
func byLink(words []string, link string, keep func(a, b string) bool) (first string, turned bool) {
	handle := strings.Join(pieces(link), "")
	if handle == "" {
		return "", false
	}
	name := func(w string) bool {
		return len([]rune(fold(w))) >= 2 && !title(w, true) && !degree(w) && !particles[strings.ToLower(w)]
	}
	a, b, at := "", "", len(handle)
	for _, x := range words {
		for _, y := range words {
			if fold(x) == fold(y) || !name(x) || !name(y) {
				continue
			}
			if k := strings.Index(handle, fold(x)+fold(y)); k >= 0 && k < at && keep(x, y) {
				a, b, at = x, y, k
			}
		}
	}
	if a == "" {
		return "", false
	}
	// A word written twice is the family name a business is named after,
	// "Tischlerei Probe – Jonas Probe", so the other is the first name.
	// Otherwise the one the name writes first is.
	count := func(w string) (n, first int) {
		first = -1
		for i, v := range words {
			if fold(v) == fold(w) {
				if first < 0 {
					first = i
				}
				n++
			}
		}
		return n, first
	}
	na, ia := count(a)
	nb, ib := count(b)
	apart := func(i, j int) bool {
		for _, w := range words[min(i, j)+1 : max(i, j)] {
			if !particles[strings.ToLower(w)] {
				return true
			}
		}
		return false
	}
	switch {
	case na > 1 && nb == 1:
		return b, true
	case nb > 1 && na == 1:
		return a, false
	case ib < ia && apart(ib, ia):
		// Apart and the other way round, like probe-coach for "Coach
		// Jonas Probe", the link names no first name.
		return "", true
	case ib < ia:
		return b, true
	}
	return a, false
}

// fromLink is the first name the link holds where the name has none, or
// none in Latin letters: the word before the family name, like
// "annette" in annette-beispiel-3d4e for "Dr. Beispiel", or else the
// link's first word, like "olena" in olena-bondar for "Олена Бондар".
func fromLink(n parsed, link string) string {
	p := pieces(link)
	written := map[string]bool{}
	for _, w := range n.all {
		written[fold(w)] = true
	}
	usable := func(w string) bool {
		// Two letters are more often initials, like "hj" of
		// hj-beispiel, than a name. A word the name writes itself is
		// not the first name it leaves out, like "praxis" of
		// praxis-beispiel for "Praxis Dr. Beispiel".
		return len([]rune(w)) >= 3 && !title(w, true) && !degree(w) && !written[w]
	}
	if len(n.words) > 0 {
		family := fold(n.words[len(n.words)-1])
		if n.family != "" {
			family = fold(n.family)
		}
		for k := 1; k < len(p); k++ {
			if p[k] == family && usable(p[k-1]) && p[k-1] != family {
				return raw(link, k-1)
			}
		}
	}
	if len(n.words) >= 2 && !latin(n.words[0]) && len(p) >= 2 && usable(p[0]) {
		// The link must hold the name in its own order, Olena before
		// Bondar in olena-bondar for "Олена Бондар", told by the first
		// letters, and not the other way round as well.
		first, family := n.words[0], n.words[len(n.words)-1]
		if starts(p[0], first) && starts(p[1], family) && !(starts(p[0], family) && starts(p[1], first)) {
			return raw(link, 0)
		}
	}
	return ""
}

// starts says whether a word of a link, in Latin letters, can start
// the way a Cyrillic or Greek name does, like "olena" for "Олена" or
// "jurij" and "yuriy" for "Юрий". Other letters it cannot tell.
func starts(piece, name string) bool {
	r := []rune(strings.ToLower(name))
	if len(r) == 0 || piece == "" {
		return false
	}
	for _, c := range initials[r[0]] {
		if strings.HasPrefix(piece, string(c)) {
			return true
		}
	}
	return false
}

// initials are the Latin letters a Cyrillic or Greek name's first letter
// is written with, in German, English or the name's own way.
var initials = map[rune]string{
	'а': "a", 'б': "b", 'в': "vw", 'г': "gh", 'ґ': "g", 'д': "d", 'е': "ejy",
	'є': "jy", 'ё': "jye", 'ж': "zjs", 'з': "zs", 'и': "iy", 'і': "i", 'ї': "jyi",
	'й': "jyi", 'к': "kc", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p",
	'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "hkc", 'ц': "czt",
	'ч': "ct", 'ш': "s", 'щ': "s", 'ы': "y", 'э': "e", 'ю': "jyu", 'я': "jya",
	'α': "a", 'β': "bv", 'γ': "gy", 'δ': "dt", 'ε': "e", 'ζ': "z", 'η': "ie",
	'θ': "t", 'ι': "i", 'κ': "kc", 'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "xk",
	'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s", 'τ': "t", 'υ': "yi", 'φ': "f",
	'χ': "ch", 'ψ': "p", 'ω': "o", 'ά': "a", 'έ': "e", 'ή': "ie", 'ί': "i",
	'ό': "o", 'ύ': "yi", 'ώ': "o",
}

// pieces are the words of a link's handle, folded, like "mara",
// "beispiel" and "ba" of mara-beispiel-4b1a2c93. Digits make a word of
// their own, so "4b1a2c93" falls apart into letters nobody reads as a
// name.
func pieces(link string) []string {
	if link == "" {
		// Most names are read without a link, see Parts.
		return nil
	}
	var out []string
	for _, w := range strings.FieldsFunc(handleOf(link), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) }) {
		if f := fold(w); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// raw is the k-th word of a link's handle as it is written there, with
// its umlauts, like "jörg" of jörg-probe.
func raw(link string, k int) string {
	words := strings.FieldsFunc(handleOf(link), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) })
	if k < len(words) {
		return norm.NFC.String(words[k])
	}
	return ""
}

// handleOf is the part of a profile's link after /in/, like
// "mara-beispiel-4b1a2c93", with its escapes read.
func handleOf(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	_, handle, ok := strings.Cut(strings.Trim(u.Path, "/"), "in/")
	if !ok || strings.Contains(handle, "/") {
		return ""
	}
	return handle
}

// fold writes a name the way a link may, in small letters, without
// accents, hyphens or digits, and with "ae", "oe" and "ue" as the
// umlauts they stand for, so Jörg, Joerg and jorg are the same.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case r == 'ß':
			b.WriteString("ss")
		case unicode.IsLetter(r):
			b.WriteRune(r)
		}
	}
	return umlauts.Replace(b.String())
}

// umlauts are "ae", "oe" and "ue" as the umlauts they stand for, made
// once, since making a Replacer costs more than using it.
var umlauts = strings.NewReplacer("ae", "a", "oe", "o", "ue", "u")

// cased writes a name in capitals or small letters only, like "MARA" or
// "mara", the way a greeting does, "Mara", and "ANNA-LENA" as
// "Anna-Lena". A name in mixed case, like "McKenzie", stays as it is.
func cased(w string) string {
	if w != strings.ToUpper(w) && w != strings.ToLower(w) {
		return w
	}
	// Turkish writes the capital of i as İ and the small letter of I as
	// ı, so "IŞIL" is "Işıl" and "İBRAHİM" is "İbrahim".
	var c unicode.SpecialCase
	if strings.ContainsAny(w, "İıŞşĞğ") {
		c = unicode.TurkishCase
	}
	parts := strings.Split(strings.ToLowerSpecial(c, w), "-")
	for i, p := range parts {
		r := []rune(p)
		if len(r) > 0 {
			r[0] = c.ToUpper(r[0])
		}
		parts[i] = string(r)
	}
	return strings.Join(parts, "-")
}

// small says whether a word starts with a small letter.
func small(w string) bool {
	r := []rune(w)
	return len(r) > 0 && unicode.IsLower(r[0])
}

// particles are the small words that are part of a family name, like
// "von" in "Mara von Beispiel" and "al" in "Fatma al Beispiel".
var particles = set("von", "vom", "van", "der", "den", "de", "del", "della",
	"di", "da", "das", "dos", "du", "des", "le", "la", "zu", "zum", "zur",
	"ten", "ter", "op", "al", "el", "bin", "ibn", "y")

// titles are the titles that stand before a name, in small letters and
// without their dots, so "Dr." and "Dr" are the same. "Mag.a" is "mag".
var titles = set("dr", "drs", "dres", "prof", "professor", "professorin",
	"doktor", "dipl", "mag", "pd", "priv", "univ", "apl", "habil", "herr",
	"frau", "mr", "mrs", "ms", "sir", "dott", "dott.ssa", "mgr", "inż", "inz",
	"lic", "eidg")

// fields are the words that say a doctor's field, like "med" in "Dr.
// med", or a degree's, like "Ing" in "Dr.-Ing". They are titles only
// after another, since "Phil", "Nat" and "Ing" are first names too.
var fields = set("med", "dent", "vet", "rer", "nat", "pol", "oec", "phil",
	"jur", "theol", "soc", "sc", "hc", "mult", "ing", "univ", "medic", "psych",
	"iur")

// professions are the letters of a profession written before a name, as
// they are spelt, like "RA", a lawyer, "StB", a tax adviser, "DI", an
// Austrian engineer, and "HP", a Heilpraktiker.
var professions = set("RA", "RAin", "StB", "WP", "DI", "HP")

// degrees are the degrees and certificates written after a name without
// dots, as they are spelt, so "Ma", a family name, is not "MA". A word
// that ends with a dot is one too, like "M.Sc.", "LL.M." or an initial.
// Before a name, they are titles.
var degrees = set("MBA", "EMBA", "DBA", "PhD", "PHD", "MSc", "BSc", "MA",
	"BA", "MD", "LLM", "LLB", "MPH", "MEng", "BEng", "MAS", "CFA", "CPA",
	"ACC", "PCC", "MCC", "ICF", "Jr", "Sr")

// title says whether a word before a name is a title, given whether one
// stood before it. A word that ends with a dot is one, like "med." in
// "Dr. med.", and so is an initial, so "J. Mara Beispiel" is greeted as
// Mara. A word joined by hyphens is one only when each of its parts is,
// like "Dr.-Ing" and "Dipl.-Kfm.", so "Hans-J." and "Ing-Marie" are
// names.
func title(w string, titled bool) bool {
	if parts := strings.Split(w, "-"); len(parts) > 1 {
		// "Dipl.-Kauffrau" and "Dipl.-Psychologin" are titles, whatever
		// the diploma is in.
		if lead := strings.ToLower(strings.TrimSuffix(parts[0], ".")); titles[lead] && parts[1] != "" {
			return true
		}
		for _, p := range parts {
			if p == "" || !title(p, true) {
				return false
			}
		}
		return true
	}
	if strings.HasSuffix(w, ".") || professions[w] || degrees[w] {
		return true
	}
	first, _, _ := strings.Cut(strings.ToLower(w), ".")
	return titles[first] || titled && fields[first]
}

// degree says whether a word after a name is a degree or an initial.
func degree(w string) bool {
	return strings.HasSuffix(w, ".") || degrees[strings.ReplaceAll(w, ".", "")]
}

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Same says two names are one person's, the same first and family name
// however they are written, like "Dr. Mara Beispiel, MBA" and "mara
// beispiel". Two names that lack either part are never the same.
func Same(a, b string) bool {
	af, al := Parts(a)
	bf, bl := Parts(b)
	return af != "" && af == bf && al != "" && al == bl
}

// SameFirst says two names have the same first name, as a name that
// changed its family name keeps it.
func SameFirst(a, b string) bool {
	af, _ := Parts(a)
	bf, _ := Parts(b)
	return af != "" && af == bf
}

// Parts are the first and the family name, each folded the way a link
// writes it, so two names are the same when their parts are, see Same.
// Either is empty when the name does not hold it for sure.
func Parts(name string) (first, family string) {
	n := read(name)
	first = firstOf(n, "")
	if first == "" && len(n.words) == 1 && !n.titled && !n.initialed {
		// One word alone greets nobody, but two names of one word are
		// still the same.
		first = n.words[0]
	}
	return fold(first), fold(familyOf(n))
}
