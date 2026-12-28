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
// around it go too, and brackets with nothing left in them, so
// "Keramikerin | lea@studio.example | Köln" is "Keramikerin | Köln". A line with nothing to take out stays as it is.
func LineWithoutContact(line string) string {
	out := takenOut(line)
	if out == line {
		return line
	}
	out = brackets.ReplaceAllString(out, "")
	out = marks.ReplaceAllString(spaces.ReplaceAllString(out, " "), "$1 ")
	return strings.Trim(out, " \t|·•,/-–")
}

// HasEmail says a text holds an email address. Phone numbers were always
// taken out of the profile texts, and so were email addresses, but for
// those with an umlaut, see email.
func HasEmail(text string) bool {
	return joinedAt(text) && email.MatchString(text)
}

// joinedAt says a text holds an @ with something right before and after
// it, as every email address does and "Founder @ Studio" does not. Looking
// for one first keeps email off most of the profile texts, which would
// take a fifth of a second for 1000 people at every start of the app.
func joinedAt(text string) bool {
	for i := 1; i < len(text)-1; i++ {
		if text[i] == '@' && text[i-1] > ' ' && text[i+1] > ' ' {
			return true
		}
	}
	return false
}

// takenOut is text with nothing in place of each email address and phone
// number.
func takenOut(text string) string {
	if joinedAt(text) {
		text = email.ReplaceAllString(text, "")
	}
	return phone.ReplaceAllStringFunc(text, func(m string) string {
		if datelike.MatchString(m) || digits(m) < 8 {
			return m
		}
		// "(0171 2345678)" keeps both its brackets, or neither.
		if strings.HasPrefix(m, "(") && !strings.Contains(m, ")") {
			return "("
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
	// \w is only the letters of English, and info@bäckerei-probe.example is
	// an address too.
	email = regexp.MustCompile(`[\p{L}\p{N}_.+-]+@[\p{L}\p{N}_-]+(?:\.[\p{L}\p{N}_-]+)+`)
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
	marks = regexp.MustCompile(`(\s*[|·•,])(?:\s*[|·•,])+\s*`)
	// Brackets a contact taken out left empty.
	brackets = regexp.MustCompile(`\s*\(\s*\)`)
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
