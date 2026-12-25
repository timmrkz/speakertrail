package search

import (
	"regexp"
	"strings"
)

// WithoutContact is a profile's text with every email address and phone
// number taken out, because the app never stores either, see CLAUDE.md,
// Personal data. It runs where Exa's answer comes in, so no text with
// them reaches the file or the language model. The rubric's own contact
// pattern is wider and would take the dates of jobs too, "2019 - 2023",
// which a first message is written from.
func WithoutContact(text string) string {
	lines := strings.Split(takenOut(text), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(spaces.ReplaceAllString(l, " "), " \t")
	}
	return strings.Join(lines, "\n")
}

// LineWithoutContact is WithoutContact for what stands on one line, like
// a headline or a role. Where it took something out, the marks that stood
// around it go too, so "Keramikerin | lea@studio.example | Köln" is
// "Keramikerin | Köln". A line with nothing to take out stays as it is.
func LineWithoutContact(line string) string {
	out := takenOut(line)
	if out == line {
		return line
	}
	out = marks.ReplaceAllString(spaces.ReplaceAllString(out, " "), "$1 ")
	return strings.Trim(out, " \t|·•,/-–")
}

// takenOut is text with nothing in place of each email address and phone
// number.
func takenOut(text string) string {
	text = email.ReplaceAllString(text, "")
	return phone.ReplaceAllStringFunc(text, func(m string) string {
		if datelike.MatchString(m) || digits(m) < 8 {
			return m
		}
		return ""
	})
}

// withoutContact takes the email addresses and phone numbers out of every
// line of a profile. Both ways a profile comes in, Exa's answer and a page
// Tim pasted, end with it. The text is cleaned where it is read, before it
// is cut to length, and the link stays, since it is who they are.
func (p *Profile) withoutContact() {
	for _, l := range []*string{&p.Name, &p.Headline, &p.Location} {
		*l = LineWithoutContact(*l)
	}
	for i := range p.Career {
		p.Career[i].Title, p.Career[i].Org = LineWithoutContact(p.Career[i].Title), LineWithoutContact(p.Career[i].Org)
	}
}

var (
	// An address has a dot after its @, so "Founder @ Studio" is none.
	email = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	// A number starts with + or a 0, the way German and international
	// numbers are written, and runs on through spaces, slashes, dashes,
	// dots and brackets.
	phone = regexp.MustCompile(`(?:\+|\(?\b0)\d[\d /().-]{5,}\d`)
	// A run of digits that holds a date, "01.03.2020" or "10/2019", is a
	// date range, not a number to call.
	datelike = regexp.MustCompile(`\b\d{1,2}[./]\d{1,2}[./]\d{2,4}\b|\b\d{1,2}/\d{4}\b`)
	spaces   = regexp.MustCompile(`[ \t]{2,}`)
	// Two marks or more with nothing between them, as a contact taken out
	// leaves them.
	marks = regexp.MustCompile(`(\s*[|·•])(?:\s*[|·•])+\s*`)
)

func digits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}
