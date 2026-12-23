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
// "2014 - 2018 (4 years)". Several jobs at one company, or degrees at
// one university, stand under its heading, each with a heading of its
// own, "#### Inhaberin", and its years below that. So the age is guessed
// from the text too, for everyone it has, whenever a newer rubric reads
// it again, and not only from what a search answered when the person was
// found. A page Tim pasted is read by pastedSteps.
func StepsOf(text string) []Step {
	var out []Step
	for _, sec := range []struct {
		heading   string
		education bool
	}{{"Experience", false}, {"Education", true}} {
		body := section(text, "## "+sec.heading)
		if body == "" && !strings.HasPrefix(text, "# ") {
			out = append(out, pastedSteps(text, sec.heading, sec.education)...)
			continue
		}
		for _, block := range strings.Split(body, "\n### ")[1:] {
			head, rest, _ := strings.Cut(block, "\n")
			head = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(head), "(Current)"))
			if parts := strings.Split("\n"+rest, "\n#### "); len(parts) > 1 {
				for _, part := range parts[1:] {
					title, below, _ := strings.Cut(part, "\n")
					s := Step{Education: sec.education, Title: strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(title), "(Current)")), Org: plainLink(head)}
					s.From, s.To = yearsOf(firstLine(below), sec.education)
					out = append(out, s)
				}
				continue
			}
			s := Step{Education: sec.education}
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
			s.From, s.To = yearsOf(firstLine(rest), sec.education)
			out = append(out, s)
		}
	}
	return out
}

// firstLine is the first line of text that is not empty.
func firstLine(text string) string {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// yearsLine is the line of a step's years, like "Jan 2019 - Present (7
// years and 9 months) in Bonn", "1996 - 2002 (6 years)", "Jan.
// 2021–Heute · 5 J." or "2024 - end year not listed", and yearLine one
// with a single year, like "1999" or "Sep 2019".
var (
	yearsLine = regexp.MustCompile(`^(?:\pL{3,9}\.? )?((?:19|20)\d\d) ?[-–] ?(?:(?:\pL{3,9}\.? )?((?:19|20)\d\d)|Present|Heute|end year not listed)(?:$|[^\pL\pN])`)
	yearLine  = regexp.MustCompile(`^(?:\pL{3,9}\.? )?((?:19|20)\d\d)(?:$| \(| in | ·)`)
)

// yearsOf reads the line of a step's years, zero for what it does not
// say. The single year of an education is the one it ended in, as a
// certificate carries, and that of a job the one it began in.
func yearsOf(line string, education bool) (from, to int) {
	if m := yearsLine.FindStringSubmatch(line); m != nil {
		from, _ = strconv.Atoi(m[1])
		to, _ = strconv.Atoi(m[2])
		return from, to
	}
	if m := yearLine.FindStringSubmatch(line); m != nil {
		year, _ := strconv.Atoi(m[1])
		if education {
			return 0, year
		}
		return year, 0
	}
	return 0, 0
}

// pastedHeading is a line that begins a section of a page Tim pasted, as
// search.Pasted writes them, after an empty line.
var pastedHeading = regexp.MustCompile(`\n\n(?:About|Experience|Education|Featured|Skills|Languages|Licenses & certifications|Volunteering|Honors & awards|Projects|Publications|Courses|Services|Organizations|Causes|Activity)\n`)

// pastedSteps reads the jobs or the education on a page Tim pasted,
// which has no headings, only lines: the title and then the company, or
// the school and then the degree, and below them the years. So each line
// of years closes a step, whose names are the two lines above it. Of
// several jobs at one company only the title stands above the years,
// under the place of the one before, so both lines are a job's title.
func pastedSteps(text, heading string, education bool) []Step {
	_, body, ok := strings.Cut(text, "\n"+heading+"\n")
	if !ok {
		return nil
	}
	if at := pastedHeading.FindStringIndex(body); at != nil {
		body = body[:at[0]]
	}
	var out []Step
	var above []string
	for line := range strings.Lines(body) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		from, to := yearsOf(line, education)
		if from == 0 && to == 0 {
			above = append(above, line)
			continue
		}
		names := above[max(0, len(above)-2):]
		above = nil
		s := Step{Education: education, From: from, To: to}
		switch {
		case len(names) == 2 && education:
			s.Org, s.Title = names[0], names[1]
		case len(names) == 2:
			s.Title = names[0] + ", " + names[1]
		case len(names) == 1 && education:
			s.Org = names[0]
		case len(names) == 1:
			s.Title = names[0]
		}
		out = append(out, s)
	}
	return out
}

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
