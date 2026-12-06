package find

import (
	"strings"
	"testing"
)

// BenchmarkVocabulary reads the words of a profile of about 6000
// characters, as each text that arrives and every opening of the file
// does for each profile.
func BenchmarkVocabulary(b *testing.B) {
	syllables := strings.Fields("ge ber in un ter ma ra ke mik stu dio yo ga leh re rin grün de kur se kin der wer kstatt bon köln ar beit team pro jekt")
	var text strings.Builder
	for j := 0; text.Len() < 6000; j++ {
		n := (j * 17) % 1200
		for k := range 2 + n%3 {
			text.WriteString(syllables[(n+k*7)%len(syllables)])
		}
		text.WriteString(" ")
	}
	b.ResetTimer()
	for range b.N {
		Vocabulary(text.String())
	}
}
