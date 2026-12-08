package store

import "github.com/timmrkz/speakertrail/internal/find"

// The words typed in the search on People look in a person's name, what
// they do, their city, the text of their profile and Tim's notes on them,
// see internal/find for how a word is found. Every word has to be found,
// and a person is as close as their word found furthest away: those with
// every word in their name come first, then those with every word in
// their name and work, then those found in their profile or notes, and
// those found only with a slip last. The order Tim picked holds within
// each (Tim, 4 December 2026).
const (
	inName = iota
	inWork
	inText
	withSlip
)

// The places a word is looked for in, in the order it is looked.
const (
	fieldName = iota
	fieldHeadline
	fieldCity
	fieldRoles
	fieldNotes
	fieldProfile
)

// placeOf is how close a word found in a field is.
var placeOf = [...]int{
	fieldName: inName, fieldHeadline: inWork, fieldCity: inWork, fieldRoles: inWork,
	fieldNotes: inText, fieldProfile: inText,
}

// lookIn are a person's fields as the words look in them, folded. The
// text of the profile is its vocabulary, kept with it.
func lookIn(p *Person) [6]string {
	return [6]string{
		fieldName: find.Fold(p.Name), fieldHeadline: find.Fold(p.Headline), fieldCity: find.Fold(p.City),
		fieldRoles: find.Fold(p.LinkedIn.Roles), fieldNotes: find.Fold(p.Notes), fieldProfile: p.LinkedIn.vocabulary,
	}
}

// long says a field is long, where a short word must be a whole word.
func long(field int) bool { return field >= fieldNotes }

// wordIn says in which field a word is found, as typed in any field
// first, then with a slip. ok is false when it is nowhere.
func wordIn(f *[6]string, w find.Word) (field int, slip bool, ok bool) {
	for i, text := range f {
		if _, ok := w.Exactly(text, long(i)); ok {
			return i, false, true
		}
	}
	for i, text := range f {
		if _, ok := w.In(text, long(i)); ok {
			return i, true, true
		}
	}
	return 0, false, false
}

// closeness is how close a person is to the words, inName to withSlip,
// and ok false when a word is nowhere in them.
func closeness(p *Person, words []find.Word) (int, bool) {
	f := lookIn(p)
	worst := inName
	for _, w := range words {
		field, slip, ok := wordIn(&f, w)
		if !ok {
			return 0, false
		}
		place := placeOf[field]
		if slip {
			place = withSlip
		}
		worst = max(worst, place)
	}
	return worst, true
}

// Match is a passage of a person's roles, Tim's notes on them or their
// profile, around a word typed in the search on People that their name,
// headline and city do not show, so the row can say why they are there.
// In is roles, notes or profile.
type Match struct {
	In MatchIn `json:"in"`
	find.Passage
}

// MatchIn is where a word of the search was found: the roles, Tim's notes
// or the profile.
type MatchIn string

// Where a word of the search can be found, see MatchIn.
const (
	InRoles   MatchIn = "roles"
	InNotes   MatchIn = "notes"
	InProfile MatchIn = "profile"
)

// How many characters a passage shows before the word and after it. The
// row shows one line, so the word stands near its start.
const (
	passageBefore = 24
	passageAfter  = 120
)

// MatchOf is the passage that shows why a person is among those the
// words q find, nil when their name, headline and city show every word.
func MatchOf(p *Person, q string) *Match {
	f := lookIn(p)
	for _, w := range find.Words(q) {
		field, _, ok := wordIn(&f, w)
		if !ok {
			continue
		}
		var in MatchIn
		var text string
		switch field {
		case fieldRoles:
			in, text = InRoles, p.LinkedIn.Roles
		case fieldNotes:
			in, text = InNotes, p.Notes
		case fieldProfile:
			in, text = InProfile, p.LinkedIn.Text
		default:
			continue
		}
		if passage, ok := find.Around(text, f[field], w, long(field), passageBefore, passageAfter); ok {
			return &Match{In: in, Passage: passage}
		}
	}
	return nil
}
