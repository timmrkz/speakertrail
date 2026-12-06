package rubric

import (
	"regexp"
	"strconv"
	"strings"
)

// StepsOf reads the jobs and the education a profile text shows, as
// Exa's index writes it: under "## Experience" and "## Education", one
// heading each, like "### Inhaberin - [Studio Beispiel](https://…)
// (Current)" or "### Diplom-Kauffrau at Universität Beispiel", with its
// years on the first line below, like "Jan 2019 - Present (7 years)" or
// "2014 - 2018 (4 years)". So the age is guessed from the text too, for
// everyone it has, whenever a newer rubric reads it again, and not only
// from what a search answered when the person was found. A text written
// otherwise, like a page Tim pasted, gives none.
func StepsOf(text string) []Step {
	var out []Step
	for _, sec := range []struct {
		heading   string
		education bool
	}{{"## Experience", false}, {"## Education", true}} {
		body := section(text, sec.heading)
		for _, block := range strings.Split(body, "\n### ")[1:] {
			head, rest, _ := strings.Cut(block, "\n")
			s := Step{Education: sec.education}
			head = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(head), "(Current)"))
			sep := " - "
			if sec.education {
				sep = " at "
			}
			if i := strings.LastIndex(head, sep); i >= 0 {
				s.Title, s.Org = strings.TrimSpace(head[:i]), plainLink(head[i+len(sep):])
			} else if strings.HasPrefix(head, "[") {
				s.Org = plainLink(head)
			} else {
				s.Title = head
			}
			for _, line := range strings.Split(rest, "\n") {
				if line = strings.TrimSpace(line); line == "" {
					continue
				}
				if m := yearsLine.FindStringSubmatch(line); m != nil {
					s.From, _ = strconv.Atoi(m[1])
					s.To, _ = strconv.Atoi(m[2])
				}
				break
			}
			out = append(out, s)
		}
	}
	return out
}

// yearsLine is the line of a step's years, its first, like "Jan 2019 -
// Present (7 years and 9 months) in Bonn" or "1996 - 2002 (6 years)".
var yearsLine = regexp.MustCompile(`^(?:\pL{3,9}\.? )?((?:19|20)\d\d) - (?:(?:\pL{3,9}\.? )?((?:19|20)\d\d)|Present|Heute)\b`)

// markdownLink is a link as Exa's index writes it, [Name](https://…).
var markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// plainLink is s with each link in it as its name alone.
func plainLink(s string) string {
	return strings.TrimSpace(markdownLink.ReplaceAllString(s, "$1"))
}

// section is the part of a text from heading to the next heading of its
// level, empty when the text has none.
func section(text, heading string) string {
	i := strings.Index(text, "\n"+heading+"\n")
	if i < 0 {
		if !strings.HasPrefix(text, heading+"\n") {
			return ""
		}
		i = -1
	}
	text = text[i+1+len(heading):]
	if j := strings.Index(text, "\n## "); j >= 0 {
		text = text[:j]
	}
	return "\n" + text
}
