package store

import (
	"regexp"
	"strings"

	"github.com/timmrkz/speakertrail/internal/names"
)

// Regreet gives every first message that greets the person by their
// family name the greeting the app writes now, and says whom it changed,
// by id. A draft keeps the greeting it was made with, and older builds
// read some family names as first names: before 7 December 2026 where a
// link had the family name first, and a name the app held family name
// first until a run read the profile. "Hallo Probe," reads as an insult
// in German (Tim's report of 15 December 2026, #222). The draft's time
// stays, since only the greeting is new.
func (d *Data) Regreet() []int64 {
	var ids []int64
	for _, p := range d.People {
		if g := Regreet(p.Draft, p.Name, p.LinkedIn.URL); g != p.Draft {
			p.Draft = g
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// Regreet is a first message with its greeting mended, where it greets
// the person by their family name, "Hallo Probe," for "Jonas Probe": the
// first name in its place, or no name where the name holds none for sure,
// as a draft made now has it. Only a greeting the app writes counts, one
// or two words and the name, alone on the message's first line, so
// whatever else Tim wrote stays, and so does a formal greeting he wrote
// himself, "Hallo Herr Probe,". A name written family name first, "Probe
// Jonas", is greeted as the person page shows it, see names.First.
func Regreet(message, name, link string) string {
	m := greeting.FindStringSubmatchIndex(message)
	if m == nil {
		return message
	}
	family, first := names.Family(name), names.First(name, link)
	said, by := message[m[4]:m[5]], strings.Fields(message[m[2]:m[3]])
	if family == "" || !strings.EqualFold(said, family) || strings.EqualFold(first, family) || formal[strings.ToLower(by[len(by)-1])] {
		return message
	}
	if first == "" {
		return WithoutName(message[:m[4]] + NoName + message[m[5]:])
	}
	return message[:m[4]] + first + message[m[5]:]
}

// greeting is the greeting a template writes on a message's first line:
// one or two words, "Hallo" or "Guten Morgen", a name, and a comma, a
// mark or nothing after it.
var greeting = regexp.MustCompile(`^([ \t]*\pL+(?:[ \t]+\pL+)?)[ \t]+(\pL[\pL\pM'’-]*)[,!.]?[ \t]*(?:\n|$)`)

// formal are the words before a family name that make it right, "Hallo
// Herr Probe,". Titles, "Dr. Probe", have a dot, which greeting leaves
// out.
var formal = map[string]bool{"herr": true, "frau": true, "hr": true, "fr": true, "mr": true, "mrs": true, "ms": true}
