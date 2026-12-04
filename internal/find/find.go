// Package find says whether the words Tim types in the search on People
// are in a text, as he typed them or with a slip of the keys. Tim asked on
// 4 December 2026 for a search that finds people by anything their
// profile says and by his own notes, not only by name, and forgives what
// he only half remembers.
//
// A text is compared folded, see Fold, so "koln" finds "Köln" and "KÖLN"
// finds "köln". A word is found inside a word of the text, so "lehrerin"
// finds "Yogalehrerin". A word of three letters or fewer in a long text,
// like a profile, must be a whole word there, or "lea" would find every
// "leadership". A word of five letters or more is also found with a slip
// at the start of a word of the text: one letter wrong, missing, added or
// two swapped, two such slips from eight letters on.
package find

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Fold writes s the way a search compares it: in lower case, letters
// without their accents, ß as ss, letters written in a style, like bold
// or wide ones, as the plain letters, and anything but a letter or a
// digit as a space.
func Fold(s string) string {
	out, _ := fold(s, false)
	return out
}

// fold is Fold, and with at set also where in s each byte of the folded
// text comes from, so a passage of s can be cut around what was found.
func fold(s string, at bool) (string, []int) {
	var b strings.Builder
	b.Grow(len(s))
	var from []int
	if at {
		from = make([]int, 0, len(s))
	}
	for i, r := range s {
		n := b.Len()
		switch {
		case 'a' <= r && r <= 'z' || '0' <= r && r <= '9':
			b.WriteByte(byte(r))
		case 'A' <= r && r <= 'Z':
			b.WriteByte(byte(r) + 'a' - 'A')
		case r < utf8.RuneSelf:
			b.WriteByte(' ')
		case r < rune(len(latin)):
			b.WriteString(latin[r])
		default:
			b.WriteString(foldRune(r))
		}
		if at {
			for range b.Len() - n {
				from = append(from, i)
			}
		}
	}
	if at {
		from = append(from, len(s))
	}
	return b.String(), from
}

// foldRune is a letter outside ASCII as Fold writes it.
func foldRune(r rune) string {
	if r == 'ß' || r == 'ẞ' {
		return "ss"
	}
	var b strings.Builder
	for _, d := range norm.NFKD.String(string(r)) {
		switch {
		case unicode.Is(unicode.Mn, d):
			// The dots of an ö, the accent of an é.
		case unicode.IsLetter(d) || unicode.IsDigit(d):
			b.WriteRune(unicode.ToLower(d))
		default:
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// latin are the letters of Latin-1 and Latin Extended as Fold writes
// them, worked out once, since nearly every letter outside ASCII in a
// profile written in German or English is one of them, and working each
// out again took most of the time a profile's words took to read.
var latin = func() []string {
	out := make([]string, 0x250)
	for r := range rune(len(out)) {
		if r >= utf8.RuneSelf {
			out[r] = foldRune(r)
		}
	}
	return out
}()

// Word is one word of a search, folded, with the slips it forgives.
type Word struct {
	text  string
	slips int
}

// Words are the words of what Tim typed, folded, each once. Anything but
// letters and digits parts them, so "e-commerce" is "e" and "commerce".
func Words(q string) []Word {
	var out []Word
	seen := map[string]bool{}
	for _, t := range strings.Fields(Fold(q)) {
		if seen[t] {
			continue
		}
		seen[t] = true
		w := Word{text: t}
		switch n := utf8.RuneCountInString(t); {
		case n >= 8:
			w.slips = 2
		case n >= 5:
			w.slips = 1
		}
		// The bit vectors of slipped hold a word of up to 64 bytes. A
		// longer one is only ever found as it was typed.
		if len(t) > 64 {
			w.slips = 0
		}
		out = append(out, w)
	}
	return out
}

// Short says the word has three letters or fewer, so in a long text it
// is found only as a whole word.
func (w Word) Short() bool { return utf8.RuneCountInString(w.text) <= 3 }

// Hit is where a word was found in a folded text, from Start to End in
// bytes, and whether it was found as it was typed.
type Hit struct {
	Start, End int
	Exact      bool
}

// In finds w in a folded text: as typed first, then with a slip. long
// says the text is long, like a profile or notes, where a short word
// must be a whole word. ok is false when w is not there.
func (w Word) In(folded string, long bool) (h Hit, ok bool) {
	if h, ok := w.exact(folded, long); ok {
		return h, true
	}
	if w.slips == 0 {
		return Hit{}, false
	}
	return w.slipped(folded)
}

// Exactly is In without slips.
func (w Word) Exactly(folded string, long bool) (Hit, bool) { return w.exact(folded, long) }

func (w Word) exact(folded string, long bool) (Hit, bool) {
	whole := long && w.Short()
	for from := 0; from <= len(folded); {
		i := strings.Index(folded[from:], w.text)
		if i < 0 {
			return Hit{}, false
		}
		start, end := from+i, from+i+len(w.text)
		if !whole || (wordStart(folded, start) && wordEnd(folded, end)) {
			return Hit{Start: start, End: end, Exact: true}, true
		}
		from = start + 1
	}
	return Hit{}, false
}

// slipped finds w at the start of a word of the text with at most its
// slips, a letter wrong, missing, added, or two letters swapped, each one
// slip, the way the optimal string alignment distance counts them. It is
// Myers' bit-parallel edit distance with Hyyrö's step for swapped
// letters, started anew at every word, and the hit is the longest
// beginning of the word that is closest to w, so "keramk" lights all of
// "Keramik" in "Keramikkurse".
func (w Word) slipped(folded string) (Hit, bool) {
	m := len(w.text)
	var peq [256]uint64
	for i := range m {
		peq[w.text[i]] |= 1 << i
	}
	last := uint64(1) << (m - 1)
	// A beginning of a word longer than w and its slips is never close
	// enough.
	reach := m + w.slips
	for start := 0; start < len(folded); start++ {
		if !wordStart(folded, start) {
			continue
		}
		vp, vn, d0, prev := ^uint64(0), uint64(0), uint64(0), uint64(0)
		score, best, end := m, w.slips, -1
		// The hit is a beginning of this word, so it ends where the word
		// does.
		for j := start; j < len(folded) && j < start+reach && folded[j] != ' '; j++ {
			pm := peq[folded[j]]
			tr := ((^d0 & pm) << 1) & prev
			d0 = (((pm & vp) + vp) ^ vp) | pm | vn | tr
			hp := vn | ^(d0 | vp)
			hn := vp & d0
			if hp&last != 0 {
				score++
			} else if hn&last != 0 {
				score--
			}
			// Every letter of the text before the word's beginning
			// costs one, so the top row grows by one each step.
			hp = hp<<1 | 1
			hn <<= 1
			vp = hn | ^(d0 | hp)
			vn = hp & d0
			prev = pm
			if score <= best && score <= w.slips {
				best, end = score, j+1
			}
		}
		if end > 0 {
			return Hit{Start: start, End: end}, true
		}
	}
	return Hit{}, false
}

// wordStart says a word of the text begins at i.
func wordStart(s string, i int) bool {
	return i < len(s) && isWordByte(s[i]) && (i == 0 || !isWordByte(s[i-1]))
}

// wordEnd says a word of the text ends at i.
func wordEnd(s string, i int) bool {
	return i == len(s) || !isWordByte(s[i])
}

// isWordByte says a byte of a folded text is part of a word, which is
// every byte but a space, see Fold.
func isWordByte(c byte) bool { return c != ' ' }

// Vocabulary is the words of a text, folded, each once, in the order they
// first come, a space between them. A long text is searched in it, which
// is about half as long as the text, and kept, so no search folds a
// profile again.
func Vocabulary(text string) string {
	folded := Fold(text)
	seen := make(map[string]struct{}, len(folded)/16)
	var b strings.Builder
	b.Grow(len(folded) / 2)
	for w := range strings.FieldsSeq(folded) {
		if _, ok := seen[w]; ok {
			continue
		}
		seen[w] = struct{}{}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
	}
	return b.String()
}

// Passage is a piece of a text around a word found in it: the words
// before it, the word as the text writes it, and the words after, each
// line break a space.
type Passage struct {
	Before string `json:"before"`
	Hit    string `json:"hit"`
	After  string `json:"after"`
}

// Around cuts a passage of text around w, about before characters before
// it and after characters after it, at the edge of a word, with an
// ellipsis where the text goes on. ok is false when w is not in text.
func Around(text string, w Word, long bool, before, after int) (Passage, bool) {
	folded, from := fold(text, true)
	h, ok := w.In(folded, long)
	if !ok {
		return Passage{}, false
	}
	start, end := from[h.Start], from[h.End]
	// The marks of the last letter, like the dots of an ö written as an
	// o and its dots, belong to it.
	for end < len(text) {
		r, n := utf8.DecodeRuneInString(text[end:])
		if !unicode.Is(unicode.Mn, r) {
			break
		}
		end += n
	}
	head, tail := text[:start], text[end:]
	if n := utf8.RuneCountInString(head); n > before {
		head = cutFront(head, before)
	}
	if utf8.RuneCountInString(tail) > after {
		tail = cutBack(tail, after)
	}
	return Passage{Before: oneLine(head), Hit: oneLine(text[start:end]), After: oneLine(tail)}, true
}

// cutFront keeps about the last n characters of s, from the start of a
// word, an ellipsis before them.
func cutFront(s string, n int) string {
	r := []rune(s)
	i := len(r) - n
	for i < len(r) && !unicode.IsSpace(r[i-1]) {
		i++
	}
	return "…" + strings.TrimLeftFunc(string(r[i:]), unicode.IsSpace)
}

// cutBack keeps about the first n characters of s, up to the end of a
// word, an ellipsis after them.
func cutBack(s string, n int) string {
	r := []rune(s)
	i := n
	for i > 0 && !unicode.IsSpace(r[i]) {
		i--
	}
	if i == 0 {
		i = n
	}
	return strings.TrimRightFunc(string(r[:i]), unicode.IsSpace) + "…"
}

// oneLine writes every run of spaces and line breaks as one space.
func oneLine(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return b.String()
}
