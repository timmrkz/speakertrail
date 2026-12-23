package api

import (
	"testing"

	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Tim, 22 November 2026: Fit and Why said the same thing twice. One list
// now shows each part with its points, and under it the signals under
// Who they are, the why under the others. The part's mark, which colours
// its name, comes with it (Tim, 23 December 2026).
func TestFitPartsAreOneList(t *testing.T) {
	parts := []rubric.Part{
		{Key: "who", Label: "Who they are", Points: -13, Why: "Studies or in training", Mark: -1},
		{Key: "active", Label: "Active lately", Points: 0, Why: "Last active on 22 June 2026, not known whether they posted", Mark: -1},
		{Key: "near", Label: "Near you", Points: 11, Why: "Düsseldorf, about 36 km", Mark: 1},
		{Key: "younger", Label: "Younger", Points: 0, Why: "Age not known"},
	}
	signals := []store.Signal{
		{Key: "owner_operator", Label: "Runs their own business", For: true, Passage: "Inhaber, Probe Shop", FoundIn: "LinkedIn profile"},
		{Key: "active_on_linkedin", Label: "Active on LinkedIn", For: true, Passage: "Last active on 22 June 2026"},
		{Key: "studies", Label: "Studies or in training", Passage: "Student Business Law @Probe"},
	}
	got := fitParts(parts, signals, nil, "", false)
	want := [][]FitLine{
		{{Text: "Runs their own business", Passage: "Inhaber, Probe Shop", FoundIn: "LinkedIn profile"},
			{Text: "Studies or in training, against", Passage: "Student Business Law @Probe"}},
		{{Text: "Last active on 22 June 2026, not known whether they posted"}},
		{{Text: "Düsseldorf, about 36 km"}},
		{{Text: "Age not known"}},
	}
	marks := []string{"against", "against", "for", "neither"}
	for i, part := range got {
		if part.Mark != marks[i] {
			t.Errorf("%s is marked %q, want %q", part.Key, part.Mark, marks[i])
		}
		if part.Points != parts[i].Points || len(part.Lines) != len(want[i]) {
			t.Fatalf("%s: %+v", part.Key, part)
		}
		for j, l := range part.Lines {
			if l != want[i][j] {
				t.Errorf("%s line %d: %+v, want %+v", part.Key, j, l, want[i][j])
			}
		}
	}
	// Without a signal, Who they are says why it has none.
	if l := fitParts(parts[:1], nil, nil, "", false)[0].Lines; len(l) != 1 || l[0] != (FitLine{Text: "Studies or in training"}) {
		t.Errorf("no signals: %+v", l)
	}
}

// Talks about what they built shows as no while Active lately gives no
// points, whatever the model answered, and says why: a post too old, or
// none known. Tim, 4 December 2026: "a little bit of a contradiction".
func TestTalksAboutItSaysWhyItCountsAsNo(t *testing.T) {
	j := &store.Judgement{Verdict: store.Ask, Why: "Töpfert in Köln."}
	for _, tc := range []struct {
		tells  string
		active int
		posted bool
		want   FitLine
	}{
		{store.Yes, 12, true, FitLine{Text: "Talks about what they built", FoundIn: "Answered by the language model on this Mac"}},
		{store.Yes, 0, true, FitLine{Text: "Talks about what they built, but no post of their own lately", FoundIn: "Their last post of their own is too old to count in Active lately"}},
		{store.Unclear, 0, false, FitLine{Text: "Talks about what they built, but no post of their own known", FoundIn: "Only a post of their own counts, and none is known"}},
		{store.Unclear, 12, true, FitLine{Text: "Talks about what they built, not clear", FoundIn: "Answered by the language model on this Mac"}},
		{store.No, 0, true, FitLine{Text: "Talks about what they built, no", FoundIn: "Answered by the language model on this Mac"}},
	} {
		j.Checks = &store.Checks{OwnBusiness: store.Yes, RealThing: store.Yes, LivesFromIt: store.Yes, TellsStory: tc.tells, ShowsIt: store.Yes}
		parts := []rubric.Part{{Key: "who", Label: "Who they are", Points: 16}, {Key: "active", Label: "Active lately", Points: tc.active}}
		who := fitParts(parts, nil, j, store.Maybe, tc.posted)[0]
		lines := who.Lines
		// Folded, the person shows the why alone, so it says the verdict.
		if who.Why != "Maybe: Töpfert in Köln." {
			t.Errorf("%s with Active lately %d, the why says %q", tc.tells, tc.active, who.Why)
		}
		// The verdict as it counts now leads, then the answers in order.
		if lines[0].Text != "Maybe: Töpfert in Köln." || len(lines) != 6 {
			t.Errorf("%s with Active lately %d: %+v", tc.tells, tc.active, lines)
		}
		if got := lines[4]; got != tc.want {
			t.Errorf("%s with Active lately %d: %+v, want %+v", tc.tells, tc.active, got, tc.want)
		}
	}
	// A judgement from before the fifth question lists no line for it,
	// since it was never asked.
	j.Checks.ShowsIt = ""
	if lines := fitParts([]rubric.Part{{Key: "who", Points: 16}}, nil, j, store.Maybe, true)[0].Lines; len(lines) != 5 || lines[4].Text == store.Questions[4].Label+", not clear" {
		t.Errorf("from before the fifth question: %+v", lines)
	}
}
