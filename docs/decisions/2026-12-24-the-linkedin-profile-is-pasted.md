# The browser profile LinkedIn opens in is pasted, never read

Decided on 24 December 2026. Tim: "Could you just fix it the way the Ether
Times app fixed it? Where you just post a link to the profile path, and
then this one is just used."

The Ether Times took this app's `internal/browser` and went on from there.
It met the same on macOS 27, and this ports what it settled on, from its
record
[Later: the browser profile is pasted, never read](https://github.com/timmrkz/the-ether-times/blob/main/docs/decisions/2026-12-11-the-brief-and-publishing.md#later-the-browser-profile-is-pasted-never-read).

## The problem

The app read the names of the profiles from Chrome's `Local State`, for
the list in Settings and again before every link. From macOS 27 on, reading
files another developer's app made "may be denied by default", where they
are often a target of malware, the
[release notes](https://developer.apple.com/documentation/macos-release-notes/macos-27-release-notes)
say under System Integrity Protection. Tim's Mac showed "Data Access
Blocked" for the app. After he updated, no LinkedIn link opened, and
Settings said the profile chosen was gone. The switch that allows it,
under Files & Folders in System Settings, went back off when he tried it.

## Five simulations

1. **Least change.** The profile chosen opens without a look, and Settings
   reads the list where macOS lets it. Built first in #237. LinkedIn
   opens, but another profile cannot be chosen.
2. **Ask the owner.** Settings leads to the switch in System Settings. It
   did not stay on, here or for The Ether Times.
3. **Widest right.** Full Disk Access opens every file of Tim's to an app
   that needs one name.
4. **The hand that opens a folder allows it.** An open panel on Chrome's
   folder. Nothing says macOS 27 takes that as leave, and the folder is
   hidden.
5. **Read nothing.** The browser shows the path of the profile itself, on
   chrome://version, and Tim pastes it.

## What converges

All but the fifth rest on a leave macOS may refuse or take back. What
every one of them needs in the end is two words, the browser and the
profile's folder, and the path Chrome shows holds both.

## The decision

- `internal/browser` takes a Profile Path apart, `Profile`, puts it
  together again, `Path`, and opens a link. It reads no file.
- `internal/api` checks what was pasted with it and keeps the browser and
  the folder in `linkedin_opens`, as before, so the profile Tim chose
  still stands.
- The window shows the path in a field and what it stands for, and holds
  no rule about it.

What differs from The Ether Times:

- With nothing chosen LinkedIn does not open anywhere else, it asks for the
  path, because a profile that is logged out is no use here.
- The field saves on Enter or when it is left, and one that is refused
  goes back to what is saved, as every setting here does. There it saves a
  moment after the paste and keeps what was refused.
- A test sees what is handed to the Mac's `open`, so starting it stays in
  the one file.

## What follows

- It needs no leave, holds for every build however it is signed, and takes
  away the one read of a browser's files, with its parser.
- Settings says the profile by its folder, Profile 1, not by the name Tim
  gave it.
- A profile deleted in Chrome is made anew by Chrome, empty and logged
  out, on the next link. The app cannot see that.
- The only profile of the only browser is no longer chosen by itself.
- What would show it wrong: Chrome no longer showing the path, or macOS
  showing "Data Access Blocked" for the app again.
