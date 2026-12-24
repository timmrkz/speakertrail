// Package browser opens a link in one profile of a Chromium browser on
// the Mac, the profile where Tim is logged in to LinkedIn. A login lives
// in the profile's cookies, so naming the profile is enough, and the
// browser picks one of its windows or opens one. See
// docs/open-in-profile.md for why and how this was tested.
//
// It reads nothing of a browser's. The profile is named by the path the
// browser itself shows, Profile Path on its page chrome://version, pasted
// into Settings, since macOS keeps every app from the browsers' folders
// from version 27 on. That is ported from The Ether Times'
// internal/browser, itself a port of this one.
package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/programs"
)

// Apps are the browsers the app can open a link in, and the folder under
// ~/Library/Application Support each keeps its profiles in.
var Apps = []struct{ App, Folder string }{
	{"Google Chrome", "Google/Chrome"},
	{"Brave Browser", "BraveSoftware/Brave-Browser"},
	{"Microsoft Edge", "Microsoft Edge"},
	{"Vivaldi", "Vivaldi"},
	{"Chromium", "Chromium"},
}

// support is the folder of the Mac every browser keeps its profiles
// under, in the home folder.
const support = "/Library/Application Support/"

// errNoProfile never holds what was pasted, which may be anything and
// would reach the app's log.
var errNoProfile = errors.New("this is no Profile Path of Chrome, Brave, Edge, Vivaldi or Chromium. Open chrome://version in the profile you want and copy it from there")

// Profile reads the browser and the profile's folder out of a Profile
// Path as it was pasted, whole, in quotes or with its name before it. Both
// are empty for no path. The window of a guest is refused: nobody is
// logged in there, and it is gone once closed.
func Profile(path string) (app, folder string, err error) {
	path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(path), "Profile Path"))
	path = strings.TrimRight(strings.Trim(path, `"'`), "/")
	if path == "" {
		return "", "", nil
	}
	_, rest, ok := strings.Cut(path, support)
	if !ok {
		return "", "", errNoProfile
	}
	for _, a := range Apps {
		folder, ok := strings.CutPrefix(rest, a.Folder+"/")
		if ok && plainFolder(folder) && folder != "Guest Profile" && folder != "System Profile" {
			return a.App, folder, nil
		}
	}
	return "", "", errNoProfile
}

// Path is the Profile Path of the profile folder of app, from the home
// folder on, and empty for one the app does not open links in.
func Path(app, folder string) string {
	for _, a := range Apps {
		if a.App == app && plainFolder(folder) {
			return "~" + support + a.Folder + "/" + folder
		}
	}
	return ""
}

// plainFolder is a profile folder the way Chrome names them, Default or
// Profile 1: one name, no path, no control character, not starting
// with a dash.
func plainFolder(dir string) bool {
	if dir == "" || dir == "." || dir == ".." || strings.HasPrefix(dir, "-") || strings.ContainsAny(dir, `/\`) || !utf8.ValidString(dir) {
		return false
	}
	return !strings.ContainsFunc(dir, unicode.IsControl)
}

// CheckLink passes only an https link without spaces. A link is
// untrusted, it came from Exa, and one that started with -- would
// reach the browser as a switch on its command line.
func CheckLink(link string) error {
	if link == "" || strings.ContainsAny(link, " \t\r\n") || strings.HasPrefix(link, "-") {
		return errors.New("the link is not one the app opens")
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("the app only opens https links")
	}
	return nil
}

// openable says why link cannot open in the profile folder of app, nil
// when it can. Whether the profile is still there is not known: Chrome
// makes one that is gone anew, empty.
func openable(app, folder, link string) error {
	if err := CheckLink(link); err != nil {
		return err
	}
	if Path(app, folder) == "" {
		return fmt.Errorf("%q of %s is no profile the app opens links in", folder, app)
	}
	return nil
}

// Command is what open is run with: a second copy of the browser, -n,
// that hands the link to the running one in the named profile and quits.
// -g leaves the browser behind the app.
func Command(app, folder, link string, background bool) []string {
	args := []string{"-n"}
	if background {
		args = append(args, "-g")
	}
	return append(args, "-a", app, "--args", "--profile-directory="+folder, link)
}

// Open opens link in the profile folder of app, once openable has checked
// them.
func Open(ctx context.Context, app, folder, link string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("only the Mac app opens links in a browser profile")
	}
	return open(func(args ...string) ([]byte, error) {
		// Never through a shell: every argument goes to open as it is.
		return exec.CommandContext(ctx, programs.Open, args...).CombinedOutput()
	}, app, folder, link)
}

// open is Open with the start of the Mac's open handed in, so a test sees
// what is started and starts nothing.
func open(start func(args ...string) ([]byte, error), app, folder, link string) error {
	if err := openable(app, folder, link); err != nil {
		return err
	}
	if out, err := start(Command(app, folder, link, false)...); err != nil {
		return fmt.Errorf("%s did not open: %s", app, strings.TrimSpace(string(out)))
	}
	return nil
}
