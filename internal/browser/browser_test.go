package browser

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const chrome = "/Users/someone/Library/Application Support/Google/Chrome/"

// The path is copied by hand from chrome://version, so it comes with a
// space, in quotes, with the words before it, or as Settings shows it.
func TestAProfilePathNamesItsBrowserAndFolder(t *testing.T) {
	for _, c := range []struct{ pasted, app, folder string }{
		{chrome + "Default", "Google Chrome", "Default"},
		{" " + chrome + "Profile 1/\n", "Google Chrome", "Profile 1"},
		{`"` + chrome + `Profile 1"`, "Google Chrome", "Profile 1"},
		{"Profile Path\t" + chrome + "Profile 1", "Google Chrome", "Profile 1"},
		{"~/Library/Application Support/BraveSoftware/Brave-Browser/Default", "Brave Browser", "Default"},
		{"~/Library/Application Support/Microsoft Edge/Profile 2", "Microsoft Edge", "Profile 2"},
		{"  ", "", ""},
	} {
		app, folder, err := Profile(c.pasted)
		if err != nil || app != c.app || folder != c.folder {
			t.Errorf("%q names %q in %q: %v, want %q in %q", c.pasted, folder, app, err, c.folder, c.app)
		}
		if again, back, err := Profile(Path(app, folder)); err != nil || again != app || back != folder {
			t.Errorf("%q kept as %q names %q in %q: %v", c.pasted, Path(app, folder), back, again, err)
		}
	}
}

func TestWhatIsNoProfilePathIsRefused(t *testing.T) {
	for _, pasted := range []string{
		"Profile 1",
		"https://www.linkedin.com/in/example",
		chrome,
		chrome + "Local State/x",
		chrome + "../../Evil",
		chrome + "..",
		chrome + "-x",
		chrome + "Pro\nfile",
		chrome + "Guest Profile",
		chrome + "System Profile",
		"/Users/someone/Library/Application Support/Google/Chrome Canary/Default",
		"/Users/someone/Library/Application Support/Firefox/Profiles/a.default",
	} {
		app, folder, err := Profile(pasted)
		if err == nil {
			t.Errorf("%q was taken as %q in %q", pasted, folder, app)
		} else if strings.Contains(err.Error(), "someone") {
			t.Errorf("%q is said again in the error, which the log holds: %v", pasted, err)
		}
	}
}

// FuzzProfile holds what is pasted to a browser the app knows and a
// folder that is one plain name.
func FuzzProfile(f *testing.F) {
	f.Add(chrome + "Profile 1")
	f.Add(chrome + "../x")
	f.Add("Profile Path '" + chrome + "a/b'")
	f.Fuzz(func(t *testing.T, pasted string) {
		app, folder, err := Profile(pasted)
		if err != nil || app == "" && folder == "" {
			return
		}
		if Path(app, folder) == "" || !plainFolder(folder) {
			t.Fatalf("%q names %q in %q", pasted, folder, app)
		}
	})
}

// What a click on LinkedIn starts. Only what could reach the browser as
// something else than a profile and a link is stopped, whatever the app's
// file says.
func TestOpenStartsTheBrowserInTheProfile(t *testing.T) {
	const link = "https://www.linkedin.com/in/lea-beispiel"
	started := []string{"-n", "-a", "Google Chrome", "--args", "--profile-directory=Profile 1", link}
	for _, c := range []struct {
		name, app, folder, link string
		want                    []string
	}{
		{"a profile", "Google Chrome", "Profile 1", link, started},
		{"a path for a folder", "Google Chrome", "../Evil", link, nil},
		{"no folder", "Google Chrome", "", link, nil},
		{"a browser the app cannot name", "Safari", "Default", link, nil},
		{"an unsafe link", "Google Chrome", "Profile 1", "--remote-debugging-port=1", nil},
	} {
		var got []string
		err := open(func(args ...string) ([]byte, error) {
			got = args
			return nil, nil
		}, c.app, c.folder, c.link)
		if !reflect.DeepEqual(got, c.want) || (err == nil) != (c.want != nil) {
			t.Errorf("%s: started %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

func TestOpenSaysWhatTheMacSaid(t *testing.T) {
	err := open(func(...string) ([]byte, error) {
		return []byte("Unable to find application\n"), errors.New("exit status 1")
	}, "Google Chrome", "Profile 1", "https://www.linkedin.com/in/lea-beispiel")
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
		{"http://www.linkedin.com/in/example", false},
		{"javascript:alert(1)", false},
		{"file:///etc/passwd", false},
		{"https://www.linkedin.com/in/a b", false},
		{"https://user:pw@x.com/x", false},
		{"https:///x", false},
		{"", false},
	} {
		if err := CheckLink(c.link); (err == nil) != c.ok {
			t.Errorf("CheckLink(%q) = %v, want ok %v", c.link, err, c.ok)
		}
	}
}

func TestCommand(t *testing.T) {
	link := "https://www.linkedin.com/in/example"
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
