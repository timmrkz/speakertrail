package find

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Köln":               "koln",
		"KÖLN":               "koln",
		"Ko\u0308ln":         "koln", // an o and its dots, two code points
		"Straße":             "strasse",
		"Café, Crème-Brûlée": "cafe  creme brulee",
		"𝐋𝐞𝐚 𝐁𝐞𝐢𝐬𝐩𝐢𝐞𝐥": "lea beispiel",
		"Ｗｉｄｅ":                         "wide",
		"Søren":                        "søren",
		"Yoga & Keramik\nin Ehrenfeld": "yoga   keramik in ehrenfeld",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWords(t *testing.T) {
	got := Words("  Keramik, keramik  Köln e-Commerce Yogalehrerin ")
	var texts []string
	var slips []int
	for _, w := range got {
		texts, slips = append(texts, w.text), append(slips, w.slips)
	}
	if strings.Join(texts, "|") != "keramik|koln|e|commerce|yogalehrerin" {
		t.Errorf("words %q", texts)
	}
	// Four letters and fewer are found only as typed, five to seven with
	// one slip, eight and more with two.
	if want := []int{1, 0, 0, 2, 2}; !equal(slips, want) {
		t.Errorf("slips %v, want %v", slips, want)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// find is In for a query of one word in a text, both as Tim writes them.
func find(word, text string, long bool) (string, bool) {
	w := Words(word)[0]
	folded := Fold(text)
	h, ok := w.In(folded, long)
	if !ok {
		return "", false
	}
	return folded[h.Start:h.End], true
}

func TestIn(t *testing.T) {
	for _, c := range []struct {
		word, text string
		long       bool
		want       string // what is found, empty when nothing is
	}{
		// As typed, inside a word, in any case and without accents.
		{"lehrerin", "Yogalehrerin in Bonn", true, "lehrerin"},
		{"koln", "Studio in Köln-Ehrenfeld", true, "koln"},
		{"KÖLN", "studio in köln", false, "koln"},
		// A short word in a long text only as a whole word, in a short
		// one anywhere, as the search by name always found it.
		{"lea", "Leadership und Teams", true, ""},
		{"lea", "Ich bin Lea, Gründerin", true, "lea"},
		{"lea", "Leandra Beispiel", false, "lea"},
		{"ki", "KI für kleine Betriebe", true, "ki"},
		// A slip: one letter wrong, missing, added, or two swapped.
		{"keramik", "Kurse in Keranik und Glas", true, "keranik"},
		{"keramik", "Kurse in Kermik und Glas", true, "kermik"},
		{"keramik", "Kurse in Kerramik und Glas", true, "kerramik"},
		{"kreamik", "Kurse in Keramik und Glas", true, "keramik"},
		// Five letters forgive one slip.
		{"kunst", "Kunts im Park", true, "kunts"},
		// At the start of a word, so the end of a long word is no slip.
		{"keramik", "Töpferkeranik", true, ""},
		// The beginning of a longer word, with a slip.
		{"keramk", "Keramikkurse am Abend", true, "keramik"},
		// Two slips from eight letters on, never three.
		{"yogalehrerin", "Yogalehrrin und Yogalerherin", true, "yogalehrrin"},
		{"gruenderin", "Gründerin", true, "grunderin"},
		{"fotografin", "Photograf", true, ""},
		// The beginning of one word, never running on into the next.
		{"keramik", "Keram ik und Glas", true, ""},
		// Four letters are found only as typed.
		{"yoga", "Yoda und Toga", true, ""},
		// Two slips are too many for seven letters.
		{"keramik", "Kurse in Kxranxk", true, ""},
	} {
		got, ok := find(c.word, c.text, c.long)
		if ok != (c.want != "") || got != c.want {
			t.Errorf("%q in %q: found %q, want %q", c.word, c.text, got, c.want)
		}
	}
}

// osa is the optimal string alignment distance of a and the closest
// beginning of b, worked out the slow way, to hold the bit vectors of
// slipped to.
func osa(a, b string) int {
	m, n := len(a), len(b)
	d := make([][]int, m+1)
	for i := range d {
		d[i] = make([]int, n+1)
		d[i][0] = i
	}
	for j := range n + 1 {
		d[0][j] = j
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	best := m
	for j := range n + 1 {
		best = min(best, d[m][j])
	}
	return best
}

// TestSlippedAgreesWithTheSlowWay holds the bit vectors to the distance
// worked out cell by cell, for many words and texts of a few letters,
// where slips are likely.
func TestSlippedAgreesWithTheSlowWay(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	letters := "abcd"
	word := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = letters[r.IntN(len(letters))]
		}
		return string(b)
	}
	for range 20000 {
		w := Word{text: word(5 + r.IntN(6))}
		w.slips = 1 + r.IntN(2)
		text := word(1 + r.IntN(14))
		_, got := w.slipped(text)
		want := osa(w.text, text[:min(len(text), len(w.text)+w.slips)]) <= w.slips
		if got != want {
			t.Fatalf("%q with %d slips in %q: found %v, the slow way %v", w.text, w.slips, text, got, want)
		}
	}
}

func TestVocabulary(t *testing.T) {
	if got := Vocabulary("Keramik in Köln. KERAMIK für alle, in Köln!"); got != "keramik in koln fur alle" {
		t.Errorf("Vocabulary = %q", got)
	}
}

func TestAround(t *testing.T) {
	text := "Ich gebe seit Jahren Kurse.\n\nAm liebsten Keramik mit Kindern im Atelier in Köln-Ehrenfeld, jeden Dienstag."
	p, ok := Around(text, Fold(text), Words("keramk")[0], true, 20, 30)
	if !ok {
		t.Fatal("not found")
	}
	if p.Before != "…Kurse. Am liebsten " || p.Hit != "Keramik" || p.After != " mit Kindern im Atelier in…" {
		t.Errorf("passage %+v", p)
	}
	// The hit is as the text writes it, with its accents, also when the
	// dots of an ö come as a code point of their own.
	p, _ = Around("Studio in Ko\u0308ln", Fold("Studio in Ko\u0308ln"), Words("koln")[0], true, 20, 30)
	if p.Hit != "Ko\u0308ln" || p.Before != "Studio in " || p.After != "" {
		t.Errorf("passage %+v", p)
	}
	p, _ = Around("Gründerin der Straße", Fold("Gründerin der Straße"), Words("strasse")[0], true, 20, 30)
	if p.Hit != "Straße" {
		t.Errorf("passage %+v", p)
	}
	// Cut from the words of a profile, as the store keeps them, the
	// passage is the same as from the whole text folded, around the first
	// word that has it.
	for _, word := range []string{"keramk", "kurse", "ehrenfeld", "koln", "dienstag", "am"} {
		w := Words(word)[0]
		a, okA := Around(text, Fold(text), w, true, 20, 30)
		b, okB := Around(text, Vocabulary(text), w, true, 20, 30)
		if a != b || okA != okB || !okA {
			t.Errorf("%s: from the text %+v, from its words %+v", word, a, b)
		}
	}
	// A short text is all there, with no ellipsis.
	if p, _ := Around("Mag Keramik.", Fold("Mag Keramik."), Words("keramik")[0], true, 20, 30); p.Before != "Mag " || p.After != "." {
		t.Errorf("passage %+v", p)
	}
	if _, ok := Around("Nichts davon", Fold("Nichts davon"), Words("keramik")[0], true, 20, 30); ok {
		t.Error("found what is not there")
	}
}
