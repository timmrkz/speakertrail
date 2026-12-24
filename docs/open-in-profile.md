# Opening LinkedIn in the right browser profile

The Mac app has to open a person's LinkedIn profile where Tim is logged in to
LinkedIn. He has several browser profiles, each with its own windows, and only
one of them holds his LinkedIn login. There is no LinkedIn API, so this is the
only way the app reaches LinkedIn.

## The answer: yes, it works

The app does not need to find the right **window**. It needs the right
**profile**. A login lives in the profile's cookies, and every window of that
profile shares them. So the app names the profile, and the browser picks one
of that profile's windows, or opens one.

How well a browser lets another app name a profile:

| Browser | How the app names the profile | Sure? |
| --- | --- | --- |
| Chrome, Brave, Edge, Vivaldi | `open -n -a "Google Chrome" --args --profile-directory="Profile 1" <link>` | Yes. Proven below, and the way Finicky has done it for years |
| Safari | It cannot. Safari's own setting does it instead: Settings, Websites, Open Links With Profile, linkedin.com set to Tim's profile. The app just hands Safari the link | Yes, set once in Safari. It does not apply while LinkedIn is open in another Safari profile |
| Arc | AppleScript: `tell front window to tell space "Work" to make new tab` | Likely. Spaces belong to profiles. Arc gets no new features since its makers moved to Dia |
| Dia | AppleScript can list and focus windows and tabs, no command to open a link in a profile is documented | Not yet |
| Firefox | `open -n -a Firefox --args -P "name" <link>` | Shaky. Before Firefox 137, a link from another app opened in whichever profile ran. Since then it goes to the last used profile, not yet tested with a named one |

Plain `open <link>`, which is what clicking a link does today, goes to the
default browser and lands in whichever profile was used last. That is the coin
toss to avoid.

## How Chrome does it

Chrome keeps each profile in a folder of its own under
`~/Library/Application Support/Google/Chrome`, like `Default` or
`Profile 1`. Its page chrome://version shows the whole path of the profile
it is open in, beside Profile Path. Tim pastes that into Settings, and the
app keeps the browser and the folder it names.

To open a link, the app starts a second copy of Chrome with `open -n` and the
profile's folder. That copy finds the Chrome already running, hands it the
link and quits. The running Chrome then:

- opens the link as a new tab in that profile's last used window, when the
  profile has a window open,
- opens a new window for that profile, when it has none,
- starts in that profile, when Chrome is not running.

All three were tested in a cloud session on 12 Nov 2026 with Chromium 153 on
Linux, which uses the same hand over as Chrome on a Mac. A small local web
server played LinkedIn. Each profile logged in as someone else, and every link
sent to `Profile 1` arrived with `Profile 1`'s login cookie, as a tab in its
window, never in the other profile's.

On 12 Nov 2026 Tim ran `scripts/open-in-profile.sh`, a proof of concept since
replaced by `internal/browser` and deleted, on his Mac, macOS with
Google Chrome and two profiles. It listed both, and a link sent to the second
profile, the one logged in to LinkedIn, opened there, logged in. This is the
way the app does it.

Two things to get right in the app:

- An unknown folder name makes Chrome create a new, logged out profile without
  a word. The app only uses a folder out of a Profile Path the browser
  showed. It cannot see that a profile was deleted since.
- The link is untrusted. A link that starts with `--` would reach Chrome as a
  command line switch. The app only passes links that start with `https://`
  and contain no spaces.

The app is not sandboxed, it is not sold through the App Store, so it may
start other apps with arguments.

## The path is pasted, never read

The app used to read the names of the profiles from Chrome's `Local State`.
macOS 27 may deny an app the files of other developers' apps, without asking,
and after Tim updated in December 2026 no LinkedIn link opened. The
switch that allows it did not stay on. So the app reads nothing of a
browser's any more, as in The Ether Times, see
[the decision](decisions/2026-12-24-the-linkedin-profile-is-pasted.md).

- Settings has one field, **LinkedIn opens in**, for the Profile Path. It
  takes the path whole, in quotes or with its name before it, of Chrome,
  Brave, Edge, Vivaldi or Chromium, and the line beside it says which
  browser and folder it stands for. Its info mark says where to find it.
- `internal/browser` holds the rules: `Profile` takes the path apart and
  refuses what is none, and the profile of a guest. `CheckLink` passes
  only an https link without spaces. `Open` checks both once more and
  starts `/usr/bin/open` by its full path, never through a shell.
- With nothing chosen, the LinkedIn button does not guess. It says so and
  leads to the field in Settings, because guessing is the coin toss this
  whole page avoids.
- Never plain `open <link>`, and never AppleScript window lookups.
  Chrome's AppleScript does not say which profile a window belongs to.
- Nothing in the tests starts a browser or touches the network.

## Why a click starts a second Chrome

Each click runs `open -n`, which starts a short second Chrome only to hand
the link to the one already open, over its `SingletonSocket`. Writing to
that socket ourselves would be faster. It is not built, because it is not
the standard way on a Mac: Finicky and Raycast use `open -n` as we do, and
the socket is Chrome's private detail. Tim builds only on standard,
supported paths, and chose on 16 November 2026 to leave it as it is,
issue #15.

## Why the app does not drive LinkedIn

Tim asked on 12 November 2026 whether the app could read the LinkedIn tab
and connect or send messages for him. It does not, and should not:

- LinkedIn's User Agreement, section 8.2, forbids plugins that copy
  profiles and bots that add contacts or send messages. LinkedIn looks for
  thousands of Chrome extensions, so the account is at risk.
- Chrome's "Allow JavaScript from Apple Events" opens every tab to any
  app. Remote debugging is refused on the real profile since Chrome 136.
- A language model that reads pages and can click is open to prompt
  injection from any profile it reads.

So the app drafts the first message from what Exa already gives, and Tim
opens the profile, pastes it and sends it himself.

## Try it on the Mac

In the Chrome profile logged in to LinkedIn, open chrome://version and copy
the path beside Profile Path. Paste it in Settings, **LinkedIn opens in**.
Then open a person and press LinkedIn. The profile shows Tim's own photo
top left when it landed in the right place.
