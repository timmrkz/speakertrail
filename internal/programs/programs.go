// Package programs names the system programs the app starts, each by its
// full path. A name alone is looked up on the search path, and a program
// of the same name put earlier on it would run in its place, with the
// app's rights. These are the system's own, in the same place on every
// Mac, and xdg-open on Linux. See "Running programs" in the security
// skill. TestNoProgramByName holds the app to it.
package programs

const (
	// Open opens a file, a folder, an app or a link the way Finder does.
	Open = "/usr/bin/open"
	// PS lists processes.
	PS = "/bin/ps"
	// VMStat says how the Mac's memory is used.
	VMStat = "/usr/bin/vm_stat"
	// SwVers says the version of macOS.
	SwVers = "/usr/bin/sw_vers"
	// Sysctl reads what the kernel knows of the machine, like its chip.
	Sysctl = "/usr/sbin/sysctl"
	// Git and Make fetch and build the app from its code, for Build on
	// this Mac, see internal/updates/build. On a Mac both are Xcode's
	// command line tools, and XcodeSelect says whether those are there.
	Git         = "/usr/bin/git"
	Make        = "/usr/bin/make"
	XcodeSelect = "/usr/bin/xcode-select"
	// Nice starts a program below the work the person waits on.
	Nice = "/usr/bin/nice"
	// XDGOpen opens a folder on Linux, where make run works too.
	XDGOpen = "/usr/bin/xdg-open"
)
