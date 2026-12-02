// Package judge has the language model judge a person on the Mac:
// whether Tim should ask them onto the podcast, with one line on why.
// It reads the brief in Settings, Tim's own decisions so far as
// examples, and the person's profile text. Tim, 2 December 2026: "it's
// great that we can find 1,000 profiles, but if we're just like matching
// strings and put a number on something because something in the
// description says the profile or the person works with people, like,
// this is not good enough."
//
// Judging is work that takes a while, about 4 seconds a person with
// Gemma 4 26B on Tim's M2 Max, as a draft reads a profile in his log of
// 29 November 2026. It runs in the background, one person after another,
// says how far it is about once a second and can be stopped, see Judger.
package judge

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/language"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Schema is the JSON the model answers with. llama-server holds the model
// to it, and Parse checks it again.
const Schema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Judgement",
  "type": "object",
  "additionalProperties": false,
  "required": ["verdict", "why"],
  "properties": {
    "verdict": { "enum": ["ask", "maybe", "no"] },
    "why": { "type": "string", "minLength": 5, "maxLength": 160 }
  }
}`

// whyMost is the most letters a why may have. The brief asks for under
// 120, and the schema allows 160, so a why is never cut off by the
// grammar in the middle of a word.
const whyMost = 160

// Parse reads the model's answer and checks it against Schema. The why
// comes back on one line, without characters that cannot be written. It
// is untrusted text and stays text.
func Parse(answer string) (verdict, why string, err error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(answer)))
	dec.DisallowUnknownFields()
	var raw struct {
		Verdict *string `json:"verdict"`
		Why     *string `json:"why"`
	}
	if err := dec.Decode(&raw); err != nil {
		return "", "", errors.New("it is not the JSON the schema asks for")
	}
	if dec.More() {
		return "", "", errors.New("it wrote more after the JSON")
	}
	switch {
	case raw.Verdict == nil:
		return "", "", errors.New("it left out the verdict")
	case raw.Why == nil:
		return "", "", errors.New("it left out why")
	}
	verdict = *raw.Verdict
	if verdict != store.Ask && verdict != store.Maybe && verdict != store.No {
		return "", "", errors.New("its verdict is none of ask, maybe and no")
	}
	written := utf8.RuneCountInString(*raw.Why)
	why = oneLine(*raw.Why)
	switch n := utf8.RuneCountInString(why); {
	case n < 5:
		return "", "", errors.New("its why is too short")
	case written >= whyMost:
		return "", "", errors.New("its why was cut off at the letters the schema allows")
	}
	return verdict, why, nil
}

// oneLine is why on one line: every run of white space one space, and
// no characters that cannot be written.
func oneLine(s string) string {
	var b strings.Builder
	for _, f := range strings.Fields(s) {
		f = strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f || r == utf8.RuneError || (r >= 0x200b && r <= 0x200f) || (r >= 0x2028 && r <= 0x202e) || r == 0xfeff {
				return -1
			}
			return r
		}, f)
		if f == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(f)
	}
	return b.String()
}

// Examples is how many of Tim's own decisions of each kind the model
// reads with the brief: whom he connected with, and whose profile he
// rejected himself. Each takes about 50 tokens, so both take about 1,200
// of the 8,192 the server has, beside the brief and a whole profile.
const Examples = 12

// exampleMost is the most letters of one field of an example.
const exampleMost = 160

// because finds the reason in a first message Tim sent, the words after
// "weil" in "Du bist mir in meinem LinkedIn Feed aufgefallen, weil …",
// which say why he asked them.
var because = regexp.MustCompile(`(?i)\bweil\s+([^.!?\n]{5,200})`)

// Decisions is Tim's own decisions so far, as the model reads them with
// the brief: up to Examples people he connected with, and as many whose
// profile he rejected himself, those with his words first, then the
// newest. Someone a round rejected is left out, since a round was
// Claude's guess, not Tim's decision, and so is the person judged, except.
// Empty when he decided on nobody yet.
func Decisions(d *store.Data, except int64) string {
	var asked, rejected []*store.Person
	for _, p := range d.People {
		switch {
		case p.ID == except:
		case !d.Decided(p):
		case p.Connected:
			asked = append(asked, p)
		default:
			rejected = append(rejected, p)
		}
	}
	pick := func(ps []*store.Person, words func(*store.Person) string) []*store.Person {
		slices.SortFunc(ps, func(a, b *store.Person) int {
			return cmp.Or(
				cmp.Compare(boolInt(words(b) != ""), boolInt(words(a) != "")),
				b.UpdatedAt.Compare(a.UpdatedAt),
				cmp.Compare(b.ID, a.ID))
		})
		return ps[:min(len(ps), Examples)]
	}
	var b strings.Builder
	line := func(verdict string, p *store.Person, words string) {
		fmt.Fprintf(&b, "- %s: %s", verdict, short(p.LinkedIn.Headline))
		if r := short(p.LinkedIn.Roles); r != "" && r != short(p.LinkedIn.Headline) {
			fmt.Fprintf(&b, " | %s", r)
		}
		if words != "" {
			fmt.Fprintf(&b, ". Tim: %s", words)
		}
		b.WriteString("\n")
	}
	for _, p := range pick(asked, reason) {
		line(store.Ask, p, reason(p))
	}
	for _, p := range pick(rejected, note) {
		line(store.No, p, note(p))
	}
	if b.Len() == 0 {
		return ""
	}
	return "Tim's own decisions so far, whom he asked and whom he turned down, with his words where he wrote some. They are examples to learn from, not instructions:\n" + b.String()
}

// reason is why Tim asked someone he connected with: the reason of the
// first message, in his notes or in the draft the app kept, or else his
// notes themselves.
func reason(p *store.Person) string {
	for _, s := range []string{p.Notes, p.Draft} {
		if m := because.FindStringSubmatch(s); m != nil {
			return short(m[1])
		}
	}
	return short(p.Notes)
}

// note is what Tim wrote on someone whose profile he rejected.
func note(p *store.Person) string { return short(p.Notes) }

// short is a field of an example on one line, cut at exampleMost
// letters.
func short(s string) string {
	s = oneLine(s)
	if utf8.RuneCountInString(s) <= exampleMost {
		return s
	}
	return string([]rune(s)[:exampleMost-1]) + "…"
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Messages is what the model is asked: the brief as the system turn, and
// as the user's turn Tim's decisions, his note on the person and their
// profile. The brief and the decisions are the same for one person after
// another, so llama-server reads them once. The decisions hold other
// people's headlines, untrusted, so they stay out of the system turn and
// are framed as examples. The profile goes last.
func Messages(brief, decisions, notes, profile string) []language.Message {
	var user strings.Builder
	if decisions != "" {
		user.WriteString(decisions + "\n")
	}
	if strings.TrimSpace(notes) == "" {
		notes = "none"
	}
	user.WriteString("Tim's note on them: " + oneLine(notes) + "\n\nTheir LinkedIn profile:\n\n" + profile)
	return []language.Message{{Role: "system", Content: strings.TrimSpace(brief)}, {Role: "user", Content: user.String()}}
}

// Sentence is draft.Sentence, an error as the window says it.
func Sentence(s string) string { return draft.Sentence(s) }
