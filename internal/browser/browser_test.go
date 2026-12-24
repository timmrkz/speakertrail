package browser

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"syscall"
	"testing"
)

func TestProfilesReadsLocalState(t *testing.T) {
	got, err := Profiles("testdata/support", "Google Chrome")
	if err != nil {
		t.Fatal(err)
	}
	want := []Profile{{"Profile 1", "Arbeit"}, {"Default", "Privat"}, {"Profile 3", "Profile 3"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestProfilesWithoutTheBrowser(t *testing.T) {
	if _, err := Profiles("testdata/support", "Vivaldi"); !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("got %v, want ErrNoBrowser", err)
	}
	if _, err := Profiles("testdata/support", "Safari"); err == nil {
		t.Fatal("Safari has no profiles the app can name, want an error")
	}
}

func TestProfilesOfABrokenOrEmptyFile(t *testing.T) {
	if _, err := Profiles("testdata/broken", "Google Chrome"); err == nil {
		t.Fatal("a broken Local State, want an error")
	}
	got, err := Profiles("testdata/empty", "Google Chrome")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v, want no profiles and no error", got, err)
	}
}

// refuses is macOS 27 keeping the app out of a browser's folder.
func refuses(path string) ([]byte, error) {
	return nil, &fs.PathError{Op: "open", Path: path, Err: syscall.EPERM}
}

func TestProfilesMacOSKeepsTheAppFrom(t *testing.T) {
	got, err := profiles(refuses, "testdata/support", "Google Chrome")
	if !errors.Is(err, ErrBlocked) || errors.Is(err, ErrNoBrowser) || got != nil {
		t.Fatalf("got %v, %v, want ErrBlocked", got, err)
	}
}

// What a click on LinkedIn starts. Where macOS keeps the app from looking,
// the profile chosen still opens, and a profile that is gone never does,
// since Chrome would make a new one.
func TestOpenStartsTheBrowserInTheProfile(t *testing.T) {
	const link = "https://www.linkedin.com/in/lea-beispiel"
	started := []string{"-n", "-a", "Google Chrome", "--args", "--profile-directory=Profile 1", link}
	for _, c := range []struct {
		name                       string
		read                       func(string) ([]byte, error)
		support, app, folder, link string
		want                       []string
	}{
		{"a profile that is there", os.ReadFile, "testdata/support", "Google Chrome", "Profile 1", link, started},
		{"macOS keeps the app from looking", refuses, "testdata/support", "Google Chrome", "Profile 1", link, started},
		{"a profile that is gone", os.ReadFile, "testdata/support", "Google Chrome", "Profile 9", link, nil},
		{"a browser that is gone", os.ReadFile, "testdata/support", "Vivaldi", "Default", link, nil},
		{"a Local State nobody can read", os.ReadFile, "testdata/broken", "Google Chrome", "Default", link, nil},
		{"a browser the app cannot name", refuses, "testdata/support", "Safari", "Profile 1", link, nil},
		{"an unsafe link", refuses, "testdata/support", "Google Chrome", "Profile 1", "--remote-debugging-port=1", nil},
	} {
		var got []string
		err := open(c.read, func(args ...string) ([]byte, error) {
			got = args
			return nil, nil
		}, c.support, c.app, c.folder, c.link)
		if !reflect.DeepEqual(got, c.want) || (err == nil) != (c.want != nil) {
			t.Errorf("%s: started %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

func TestOpenSaysWhatTheMacSaid(t *testing.T) {
	err := open(refuses, func(...string) ([]byte, error) {
		return []byte("Unable to find application\n"), errors.New("exit status 1")
	}, "testdata/support", "Google Chrome", "Profile 1", "https://www.linkedin.com/in/lea-beispiel")
	if err == nil || err.Error() != "Google Chrome did not open: Unable to find application" {
		t.Errorf("got %v", err)
	}
}

func TestCheckLink(t *testing.T) {
	for _, c := range []struct {
		link string
		ok   bool
	}{
		{"https://www.linkedin.com/in/erika-beispiel-123", true},
		{"https://de.linkedin.com/in/max-muster?trk=x", true},
		{"--remote-debugging-port=1", false},
		{"-n", false},
		{"http://www.linkedin.com/in/x", false},
		{"javascript:alert(1)", false},
		{"file:///etc/passwd", false},
		{"https://www.linkedin.com/in/a b", false},
		{"https://user:pw@www.linkedin.com/in/x", false},
		{"https:///in/x", false},
		{"", false},
	} {
		if err := CheckLink(c.link); (err == nil) != c.ok {
			t.Errorf("CheckLink(%q) = %v, want ok %v", c.link, err, c.ok)
		}
	}
}

func TestCommand(t *testing.T) {
	link := "https://www.linkedin.com/in/x"
	got := Command("Google Chrome", "Profile 1", link, false)
	want := []string{"-n", "-a", "Google Chrome", "--args", "--profile-directory=Profile 1", link}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	got = Command("Brave Browser", "Default", link, true)
	want = []string{"-n", "-g", "-a", "Brave Browser", "--args", "--profile-directory=Default", link}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
