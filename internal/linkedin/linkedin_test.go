package linkedin

import "testing"

func TestLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://de.linkedin.com/in/lea-beispiel/":     "https://www.linkedin.com/in/lea-beispiel",
		"https://www.linkedin.com/in/Lea?trk=x":        "https://www.linkedin.com/in/Lea",
		"https://www.linkedin.com/in/lea-beispiel/de/": "https://www.linkedin.com/in/lea-beispiel",
		"https://www.linkedin.com/in/lea/details/x":    "",
		"https://www.linkedin.com/in/lea/recent":       "",
		"https://www.linkedin.com/company/beispiel":    "",
		"https://www.xing.com/profile/Lea_Beispiel":    "",
		"javascript:alert(1)//www.linkedin.com/in/lea": "",
	} {
		if got := Link(in); got != want {
			t.Errorf("Link(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.linkedin.com/in/lea-beispiel":         "lea-beispiel",
		"https://de.linkedin.com/in/Lea-Beispiel/":         "lea-beispiel",
		"https://LinkedIn.com/in/LEA-BEISPIEL?trk=x":       "lea-beispiel",
		"https://www.linkedin.com/in/J%C3%B6rg-Probe":      "jörg-probe",
		"https://www.linkedin.com/in/jörg-probe":          "jörg-probe",
		"https://www.linkedin.com/in/j%C3%B6rg-probe/de":   "jörg-probe",
		"https://www.linkedin.com/company/studio-beispiel": "",
		"https://www.xing.com/in/lea-beispiel":             "",
		"https://www.linkedin.com/in/%zz":                  "",
	} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
	// Every link Link keeps has the key of the link it came from.
	for _, in := range []string{"https://de.linkedin.com/in/J%C3%B6rg-Probe/de", "https://www.linkedin.com/in/Lea?trk=x"} {
		if Key(Link(in)) != Key(in) {
			t.Errorf("Key(Link(%q)) = %q, want %q", in, Key(Link(in)), Key(in))
		}
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.linkedin.com/in/Erika-Beispiel-71": "erika beispiel",
		"https://www.linkedin.com/in/ACoAAB12345":       "",
		"https://www.linkedin.com/in/jörg-probe-7a1b2c": "jörg probe",
	} {
		if got := Words(in); got != want {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
}
