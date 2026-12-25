# Calls

The window calls the app through Wails bindings. One service is bound,
`SpeakerTrail` in `cmd/speakertrail-app/routes.go`, which holds
`*api.API` from `internal/api`. Every exported method of either is a
call the window makes, and its arguments are the method's, in order.
The calls live inside the app and nothing outside it can reach them, so
there is no login. The app's own calls, the log, Report a Problem,
Dictate, the models, updates and the window, are in
`cmd/speakertrail-app/service.go`, the backups' in `backups.go` beside it.

Wails' binding generator writes the calls, and the types of what they
take and answer, from the Go into `web/bindings`, committed:
`go tool wails3 generate bindings -ts -names -d web/bindings
./cmd/speakertrail-app`, pinned in `go.mod`. A Go type with string
constants, like `store.Filter`, becomes a TypeScript enum, so the window
sends `PeopleFilter.FilterNew`, never `'new'`. A field Go leaves out when
it is empty, `omitempty`, is optional, and a pointer may be null.
The window calls them through `api` in `web/src/lib/api.ts`, which times
each call for the app's log and turns a failure into `ApiError`, and
re-exports the types under the names the window gives them, like
`PeopleFilter` for `store.Filter`. What a call answers is made into the
generator's classes, so a list Go sends as null is an empty one, and then
copied into plain objects, which Svelte can follow. FrameFairy writes its
types by hand and holds them to Go with tests, Speaker Trail does not,
see [the decision](decisions/2026-12-08-the-window-calls-go-through-wails.md).

`TestTheBindingsAreWhatWailsMakes` runs the generator and fails when
`web/bindings` is not what it makes. Outside CI it writes them anew,
so `make test` brings them up to date and they only need committing.
The window's types check every call against them, and `calls.test.ts`
that the window calls every method Go binds.

All times are RFC 3339 strings in UTC. A call that fails rejects with
`ApiError`, read from the `Failure` Go returns, `{"error": "…",
"refused": true, "choose": true}`. `error` is what the window shows.
`refused` says the call asked for what cannot be, like a search that is
there already, text that is no number, or a check while a run goes, and the
window says it beside what was typed. `choose` says a choice in Settings
is what it needs, like where LinkedIn opens. A call that names a person,
search or part the app does not have, taken out in the meantime, fails
with "Not found". Any other failure says only that something went wrong,
and the app's log says what.

What Go tells the window unasked is a Wails event, declared in
`cmd/speakertrail-app/events.go` and registered there with the type it
carries, so the generator writes its name and type too, and Wails
refuses data of another type. `api.ts` hears every one, which its types
check, and `TestEveryEventIsRegisteredAsItIsDeclared` holds the
registrations to the declarations.

Some fields say little in the app, left from the server that ran in
Docker: a person has no appearances, a search has no URL.

## People

`People({q: 'lea', filter: 'new', first: false})`

`filter` is `new`, the default, `connected`, `rejected` or `snoozed`.
`counts` says how many people each filter would show. There is no list
of everyone open and no order to pick (Tim, 6 December 2026). Each list
has its own order, the newest first and the best fit where it ties:

| Filter | First | Then |
| --- | --- | --- |
| `new` | the day they came in, the last 24 hours first, see `day` | the best fit |
| `connected` | when Tim connected with them, the last first | the best fit |
| `rejected` | when they were rejected, by Tim, a round, the language model or the app, the last first | the best fit |
| `snoozed` | when Tim snoozed them, the last first | the best fit |

So New reads, day by day, the way Judge goes down it.

With `first` true and words in `q`, a filter that has nobody with them
gives way to the first of `new`, `connected`, `rejected` and
`snoozed` that has someone, and `filter` in the answer says which filter
the people are of. People asks so for new words, with the filter Tim
picked, so a search never leaves him on an empty filter, and new words
his filter has someone for go back to it, as does an emptied search. A
filter he picks while searching stays, empty or not (Tim, 4 December
2026).

`q` holds words, and a person is listed when every word is found in
their name, headline, city, current roles, profile text or Tim's notes
(Tim, 4 December 2026). Case and accents do not count, so `koln` finds
Köln and `bergfuhrer` finds Bergführer. A word is found inside a word,
so `lehrerin` finds Yogalehrerin, except that a word of three letters or
fewer must be a whole word in the profile text and the notes, or `lea`
would find every Leadership. A word of five to seven letters is also
found with one slip at the start of a word, a letter wrong, missing,
added or two swapped, one of eight letters or more with two. How a word
is found is `internal/find`.

With words, the closest come first, in the list's own order within
each: every word in the name, then every word in name, headline, city
and roles, then in the profile text or notes, then found only with a
slip. A person whose name, headline and city do not show a word has
`match`, the passage of the roles, the notes or the profile where it was
found, so the row can say why they are there. `in` is `roles`, `notes`
or `profile`,
`hit` the word as the text writes it, `before` and `after` the words
around it, cut with an ellipsis, each line break a space:

```json
"match": { "in": "profile", "before": "…am liebsten beim ", "hit": "Wandern", "after": " im Siebengebirge." }
```

Someone Tim connected with is only under `connected`, someone whose
profile he rejected only under `rejected`, and someone he snoozed only
under `snoozed` until the snooze ends. Someone connected stays under
`connected` even when their profile is rejected or they were snoozed.
`new` holds everyone he has neither connected with, rejected nor
snoozed, however long ago they came in, so it shrinks as Tim connects
with people, rejects profiles and snoozes them. It has no cutoff in
days, since every profile has to be found there (Tim, 6 December 2026).
Someone added from a link is marked connected, so they are under
`connected`, and under `new` only once Tim takes that back.

Under `new` without words, each person has `day`, how many whole days of
24 hours ago they came in: 0 for the last 24 hours, 1 for the 24 before,
and so on. People draws a line between one day and the next, which says
the day of the list under it, like "1 day" (Tim, 6 December 2026). Under
the other filters and with words `day` is left out.

A person is one LinkedIn profile, whatever the spelling of its link.
LinkedIn reads the name after `/in/` in either case, and Exa's index
holds one profile under many spellings, like
`de.linkedin.com/in/J%C3%B6rg-Probe/`, `www.linkedin.com/in/jörg-probe`
with the ö in one code point or two, or `/in/jörg-probe/de` for a
profile in a second language. All are one person, so a run that finds
someone here under another spelling adds nobody and changes nothing Tim
did. Whose profile a link is is said in one place, `internal/linkedin`.

A profile can also have two links. LinkedIn gives it a new one when the
name in it changes, Exa's index can hold the old one for weeks, and a
list of connections gives links with no name in them, like
`/in/ACoAAB12345`. A run that finds a profile under a link nobody here
has looks for the one person who is as good as certainly the same: the
same first and family name, in the same city, of about the same age,
and the same work, the same roles at an organisation with a name or the
same headline of three words or more. When exactly one person fits, the
profile is theirs, and its link joins theirs in the file, so the next
run knows them by it. When two fit, or the profile was rejected, it is
someone new. So is one that only likely fits, like a family name that
changed, or two who are both "Yogalehrerin, Selbstständig" in Köln,
since a wrong match would put one person's profile under another's
name, and Tim would not see it. Someone whose link has no name in it
takes the one with their name as their own, which LinkedIn opens and
Exa knows. Until a run reads or Tim pastes their profile, they have no
name or work to be known by. A page Tim pastes with its links, see
`PastePage`, gives them their link at once.

Builds before 30 November 2026 kept such a profile as a new person,
open and new, without Tim's connection, notes or message. Opening the
file makes them one person again: those under one link, and those with
two links whose facts make each the other's one match, unless Tim
worked on both, connected, wrote notes or has a draft. The first of them
stays, with their link and keeps the others, connected the earliest
Tim did, with every note, the draft and a rejected profile, the later
snooze unless Tim connected with them, a second
draft that differs added to the notes, and a page Tim pasted, or else
the profile read last. The app's log says how many it joined.

When `q` holds links, like LinkedIn profile links pasted into the search,
it is no search for words. `links` then says what adding them would do:
`new` profiles nobody here has, `here` the ids of the people the links
lead to, and `other` links that are no person's profile, like a company
page. `act` is what Run turns into: `add` while any profile is new,
`open` for one link of someone here and nothing else, and `none` when
the links add nobody. `people` are those here, under any filter. Without
links, `links` is null.

```json
{ "people": [], "counts": { "new": 2, "connected": 1, "snoozed": 0, "rejected": 0 }, "links": { "new": 2, "here": [], "other": 1, "act": "add" }, "filter": "new" }
```

People whom one of Tim's exclusions leaves out are not in the list or the
counts, unless Tim connected with them, see [Exclusions](#exclusions).

```json
{
  "people": [
    {
      "id": 7,
      "name": "Lea Beispiel",
      "headline": "Gründerin, Studio Beispiel",
      "city": "Köln",
      "first_seen": "2026-11-10T18:00:00Z",
      "run_id": 3,
      "fit_score": 64,
      "fit_level": "strong",
      "connected": false,
      "signals": [{ "key": "founder", "label": "Founded something", "for": true, "passage": "Gründerin", "found_in": "LinkedIn" }],
      "profiles": [{ "id": 7, "platform": "linkedin", "url": "https://www.linkedin.com/in/lea-beispiel", "review": "" }],
      "linkedin": { "url": "https://www.linkedin.com/in/lea-beispiel", "born_about": 2001, "age": 25, "age_reason": "Bachelor finished 2022", "age_from_model": false, "age_at_least": false, "roles": "Gründerin, Studio Beispiel", "last_active": "2026-10-10T00:00:00Z" },
      "snoozed_until": null,
      "back": false,
      "back_from_rejected": false,
      "day": 0
    }
  ],
  "counts": { "new": 1, "connected": 0, "snoozed": 0, "rejected": 0 },
  "links": null,
  "filter": "new"
}
```

`connected` says whether Tim connected with the person on LinkedIn.
`run_id` is the run that brought them in, by a search or a link, or 0.
People marks whom the going run, or the one that just ended, brought.
`age` in `linkedin` is about how old they are now, `store.Person.Age`, as
the fit counts it, null when not known. Once the language model judged
them, `born_about`, `age` and `age_reason` are its age, see
[Judging](#judging), and `age_from_model` is true. `age_at_least` is true
when the profile shows only how old they are at least, by their later
jobs or an age they once wrote, `rubric.OnlyYounger`, and People says "at least 31".
`fit_score` is their fit from 0 to 100, worked out as of now and never
kept, see [fit-score.md](fit-score.md). `fit_level` is how good that is,
`strong` from 60, `fair` from 40 and `weak` under that, `rubric.LevelOf`,
which colours the badge at the end of their row.
`linkedin` is null once the profile is rejected. Its link stays in
`profiles`, and the LinkedIn button still opens it.
`snoozed_until` is when someone Tim snoozed comes back to `new`, null
unless they are snoozed now. `back` says their snooze ended,
by its date or by Tim's hand, during the last week, and they
are neither connected nor rejected. Someone back is treated as if just
found that day: their `day` counts from then, and `first_seen` stays
when a search first found them. `back_from_rejected` says the app or
the language model opened them again during the last week, as a younger
age or a looser brief does, kept on the person as `back_at`,
`store.Person.BackFromRejected`. They too count as found then, so they
come back on top of New, marked Back from Rejected. Tim, 9 December
2026, of whom judging opened again: "I thought, well, yeah, they land
right at the top. as if they were just discovered today [...] Where
are those people now?" Until then they went back to the day a search
first found them, below everyone found since. Rejected again, they are
no longer back, so taking that back by hand, an undo, brings them to the
day a search found them. A build without `back_at` drops it when it
saves, which costs only the mark and the place.

`read` says where the profile of someone added from a link, or whose
text Exa cut, stands:
`reading` now, with `read_since` when it began and `read_ms` about how
long a read takes, measured from the last reads and null until there is
one, `waiting` its turn in the run, `next` for the next run, which reads
it, `not_indexed` when Exa's index does not hold it yet, neither under
the link nor by the name in the link, `failed` with
`read_error` when the last read failed, or empty once read. A run reads
the profiles before it asks its searches.

`AddPeople(text)` adds the people behind the
LinkedIn profile links in the text, as connected and named by the handle
in the link, and has a run read their profiles: the run going, or a run
of its own that reads only those and asks no search. Words and other
links in the text are passed over. Someone here already is only marked
connected. It answers `{"run": 12, "new": [31, 32], "here": [7],
"connected": [7], "other": 1, "drafting": false}`: `connected` are those here whom it marked
connected, and `open` is the person to open: the one here when the
links lead to that person alone, or the one they add when they add one
person and lead to nobody else, no one here and no other link (Tim, 27
November 2026, #115). For that one person the app also starts the first
message, as Connect does, when they have none yet,
also when they were here already (Tim, 2 December 2026), and `drafting`
says it did. A first message they have stays as it is, since Tim may have
changed it. The draft waits for the run's
read of their profile rather than ask Exa for it again, so one profile
is one read, and is written from the name the read found. Without the
Exa key or budget a profile still to read waits for the next run, so
the person opens and no draft starts, and one the app has is drafted
from. Without a language model the person still opens and no draft
starts. The draft is part of the links' step, so once it is written
one Undo takes back the links and the draft, and Redo does both again
(#161). Undo of links that marked them connected stops the draft, if
it still runs. Links to someone connected already change nothing Undo
could take back, so their draft runs on, and Undo takes back the draft
once it is written. Several
links, or one new person with any other link, open nobody and start no
draft. `run` is 0 when there is no profile to read: without the
Exa key or budget the people are added all the same, and `wait` says why
their profiles wait for the next run. A profile the going run read
already, or failed to, waits for the next run too, so no run reads one
twice. Someone whose profile Exa did not have, or could not give, is
asked for again when added again. Refused when the text holds no profile
link. Each read is one call to Exa's index, never LinkedIn, counted
against the month's budget. When the index has no copy under the link,
the read asks Exa's people search once more by the name in the link,
like "erika beispiel" for `/in/erika-beispiel-71`, since the index often
holds a profile under another link, like de.linkedin.com. That is one
more search, and only a profile under the same link name counts, never a
namesake. A link with no name in it asks nothing more.

A pasted page is a LinkedIn
profile page Tim copied in Chrome, all of it with ⌘A and ⌘C, kept as a
person's profile, for someone Exa's index lacks, see `PastePage` below. The app never requests
LinkedIn: Tim opened the page. The name is the line that spells the name
in the link, also without initials, on the page or in the link, like
"Mara Beispiel" under /in/mara-s-beispiel, or with a title or more around it,
the headline the line after it, the city from the first line after it
in the shape of a place, like "Köln, Nordrhein-Westfalen, Deutschland".
The page is read by its sections: the top, then About, Experience,
Education and the rest, and the feed of posts, Activity, last, so the
8000 characters it is cut at go to who they are first. Exa's text keeps
its activity in up to half of them, see
[search-strategy.md](search-strategy.md). LinkedIn dates each entry of
Activity by how long ago it was, like "2w •" or "5 Std. •", so each
becomes its day, counted back from the paste, in the shape Exa's index
writes it, like "[2026-11-13 · Post]". An entry under a short line of
their name and a reaction, like "Mara Beispiel likes this" or "Mara
Beispiel gefällt das", is a Reaction, see `rubric.Reaction`, under one
of a comment or a repost, like "Mara Beispiel commented on this", a
Comment, see `rubric.Posted`, each dated by the post it is on. The text of a post is never read as such a line. The newest entry is when they were last active, unless Exa knew of
something newer, and Active lately scores it as it scores Exa's, see
[fit-score.md](fit-score.md#2-active-lately).
LinkedIn's menu and buttons, and its blocks of other people, like
"People who follow … also follow", Highlights, Interests and "People
also viewed", are left out, so are LinkedIn's footer, from Accessibility
on, and the message window open over the page, with Tim's own name in
it, and so are email addresses and phone numbers, out of the headline
and every other line too, as with what Exa answers, see
`search.LineWithoutContact`. What older builds saved in a headline or a
role goes when the app opens. A read of them Exa is still asked for loses to
it, and a run that had not begun it drops it. A search that finds them
later keeps the page and its headline, and takes only what Exa adds,
like when they were last active, since Exa's copy is older. It answers `{"person": {…},
"named": true, "drafting": true, "added": false}`: `person` as `Person`
gives it, and `named` whether the name on the page is
the one in their link, which makes sure the page is theirs. A page whose
name is not is read all the same, its name the line LinkedIn puts above
"· 1st". `drafting` says the paste started the first message, as
Connect does, see [Drafts](#drafts), for anyone with no first message yet, new or
here already, connected or not, so a paste does the whole thing (Tim, 2
December 2026). A first message they have stays as it is. It is a step that `Undo` takes back, see
[Undo](#undo), which also stops the draft it started, if it still
runs. Once the draft is written it is part of the paste's step, so one
undo takes back the page and the draft, and a redo does both again
(#161). Refused for a paste with no text.

`PastePage(text, links, open)` keeps a page pasted anywhere on People as the profile of the
person it belongs to, and answers as above, so the window opens
them. `links` are every link in the HTML Chrome copied with the page,
of which the app takes the first 5000 profile links, `open` the person
open, or 0. The page is theirs whose profile link it
holds most often, since its own link stands in many of its links, like
`/in/mara-beispiel/overlay/contact-info/`, and others' in a few. A link
it holds less often counts when the name on the page is theirs too.
Without such a link the name on the page tells, against the name the app
has and the name in each link: the open person when it is theirs, else
the one person of that name. Else a page without its own link is the
open person's, as with the call above, and so is a page whose own link
is nobody's here when the open person's link has no name in it, like
`/in/ACoAAB12345` and they have no other name yet, or the page's. The
page's own link then joins the person's,
unless someone else has it, and a link with no name gives way
to it.

A page nobody here has adds them, as a link does, and answers the same
with `"added": true`. Adding them is a step that `Undo` takes
back, as for a link, see [Undo](#undo). The page kept as their profile, and
the draft it starts, are part of adding them, no step of their own. Their link is the page's own in `links`: the one in
the name on the page, else the one it holds most often. A page pasted
as text alone has none, so Exa is asked once for a LinkedIn profile by
the name and headline on it, a search from the month's budget, and only
a profile whose name is the page's counts. They are connected when the
page says "· 1st". Refused when the link stays missing, the page shows
no name above how Tim is connected to them, more than one
person has its name and no link tells them apart, no Exa search is
left this month, or the paste has no text.

`Person(id)` gives one person, with `notes`, `fit_evidence` and
`sightings`: each search that found the person, newest first. `draft` is
the first message to them, empty before the first draft, and
`drafted_at` when the language model wrote it. `profile_read_at` is when
Exa's index first gave the profile text a draft is written from as it is
now, or Tim pasted it, null while the
app has none and a draft reads it first. See [Drafts](#drafts).
`fit_parts` are what `fit_score` adds up, in the order the person's Why
shows them, each with its points, its why and its mark, like
`{"key": "near", "label": "Near you", "points": 13, "why": "Bonn, about 24 km", "mark": "for"}`.
The keys are `who`, `active`, `near` and `younger`, in that order. Only
`who` can be below 0, by signals against, never by more than the others
add up to.
`mark` is `for`, `against` or `neither`, by how much of the part it gave,
and colours the part's name.
Each part has `lines`, what the person shows under it, each
`{"text", "passage", "found_in"}`:
under `who` the signals with their passages, one against ending in
", against", or the verdict and the
answers it comes from, an answer of no ending in ", no", and under the
others the part's why. Folded, as the person opens,
each part shows its `why` alone. Once the language model
judged them, that of `who` is the verdict and its why.

`PatchPerson(id, patch)` with `{"connected": true}`, `{"connected": false}`,
`{"notes": "..."}`, `{"draft": "..."}` or `{"snooze_months": 6}` answers the person as `Person`
does. An empty `draft` clears `drafted_at` too. `snooze_months` is 3, 6
or 12, and snoozes the person until that many months from now, or 0,
which brings someone snoozed back now and leaves anyone else as they
are. Any other number is refused. Connecting with someone ends their snooze.
Connecting with someone who has no first message drafts it, and
`{"connected": false}` stops that draft, see [Drafts](#drafts).

`PatchProfile(id, how)` with `confirmed`, `rejected` or
`open`. A person has one profile, so its id is the person's.

Each of these is a step that `Undo` takes back, see
[Undo](#undo). The first message Connect has the language model write
is not, see [Drafts](#drafts).

## Searches

Every one is a profile search. The answer still calls them `sources`.

`Searches(q)`, like `Searches('köln')`, lists them in the order
runs take them, and with `q` only those whose words hold it. First the
searches due now, the way the next run takes them: those that never ran,
then those that led to connections, then the rest. Then those waiting for
their day, the soonest first, and the paused ones last, see
`store.Data.InRunOrder`. Each says how many
people it found, `people`, and how many of those Tim connected with,
`people_connected`. `all`, `led_to_connections` and `paused` count every
search, whatever `q` is, for the line above the list. `made_from` is the search a run made this one from, in
another city, and missing for a search Tim added. `paused_why` says why
the app paused a search itself, like "Paused itself: 1 of 12 connected
for Tanzschule Inhaberin, under half of your 31 %", and is missing for any other, see
`store.Data.PauseWeak`. Beside `sources`,
`top` is `{"of": 20, "last": 20, "top": 13}`, the line on Searches: of
the last people Tim connected with from People, up to `of`, how many
were in its top `of` by fit when he did. Someone he connected with from a link or
before 29 November 2026 has no place and is not counted.

`AddSearch('Yogalehrerin Bonn')` adds a search and
answers it. The same search again, in any case, is refused.

`PatchSearch(id, patch)` with `{"paused": true}` pauses a search, and
`{"paused": false}` resumes it, due in the next run. `{"notes": "..."}` keeps a note.

## Runs

`StartRun()` starts a run of the due searches, and of the profiles
of people added from links that a run before did not read, and answers
`{"run_id": 3, "started": true}`. When a run already goes, `started` is
false and `run_id` is that run. Without an Exa key, with the key kept
back by macOS because its password box was closed, with the month's
budget spent, or with nothing to search it is refused and says which.

A run takes `profile_searches_per_run` searches. When fewer are due, it
makes new ones to fill the room, so Run always searches: a kind of person
from a search that led to a connection, like "Gründer unter 30" of
"Gründer unter 30 Köln", in one of the 30 biggest cities of NRW it was
never asked in, the nearest to Where you are first. The kinds go by their
connections, the most first, and take turns. A kind with more searches paused than searches Tim
added still going, or with words of an exclusion, is left alone. Only when
no kind is left to spread is there nothing to search.

`RunNow()` answers `{"run": null, "took_seconds": 50,
"seq": 7}` or the going run in `run`. The app sends the same, `RunNow`,
as the Wails event `run` each time the going run moves on: it starts, a
search is asked or a profile read, or ends being, links join it or Undo
takes them out, and it ends, once its end is saved. The window asks once
when a screen that shows the run opens, and after Run or Add, and
otherwise only listens. Stop takes the run as its own answer gives it. `seq` is higher for each than for the one before,
so the window keeps the newest of an answer and an event that cross. `took_seconds` is the middle of how long the last 5
runs by hand took that ran to their end, null until one did. The going
run comes with
`progress`: how many searches it asks, `checks` and `checks_done`, how
many profiles it reads, `reads` and `reads_done`, `done` of `of` for both
together, with the reads it expects, and `fraction`, the one of the
other from 0 to 1, or -1 while there is nothing to count, which are being
asked or read now and since when, and `seconds_left`, measured from the last 200
searches asked and the last 200 profiles read. `seconds_left` is null until there is something to
measure.

`StopRun(id)` stops a going run and answers `{"run": …}`,
the run as it ended, once its end is saved, and is refused when that run
is not going.

`Run(id)` gives one run, with its `checks` and its `failures`.

A run's `state` is `going`, `finished`, `stopped`, or `interrupted` when
the app was closed while it went. A run started by adding links has the `kind`
`add`. Stopped, the profiles it did not read wait for the next run.
`reads_failed` counts the profiles Exa could not give in it. One not in
Exa's index yet is no failure, its person says so.

## Settings and the key

`Settings()` lists every setting with its value and what it
does, and a number setting with `min`, the least it takes, 0, which its field's
arrow keys step no lower than. `hook_prompt` is the prompt the language model writes the hook of a
first message from, see Drafts, and must keep `{{profile}}`. It was
`first_message_prompt` while the model wrote the whole message, and a
prompt kept under that name is dropped when the file is read. `home_city`
is Where you are, the city in NRW the fit measures distances from, empty
until Tim sets it. It takes a city the app knows in any spelling, like
`"Cologne"`, and keeps its German name, `"Köln"`. Any other place is
refused. Where LinkedIn opens is not one of them, it has its own calls
below. `PatchSetting(key, '5')` changes one, as
Tim typed it: the app reads it by the setting's `kind`, `number` or
`text`, a number with a full stop or a comma. Text that is no number is
refused with words the window shows, so is a negative
number, and a part of a number where the setting counts whole ones,
like `2.5` days. An unknown key is not found. Each setting says its `group`,
the part of Settings it sits in: `searches`, `drafts` for `hook_prompt`
with the language model, or `judging` for `judge_brief`. The window
checks nothing itself (#109).

`Keys()` says whether the Exa key is saved and how many searches
this month used, never the key itself:

```json
[{ "provider": "exa", "used": 12, "budget": 1000, "set": true }]
```

`SetKey(key)` saves the key in its file, `exa-key` in the app's folder.
An empty key, or one of only spaces, is refused with words
the window shows, and the saved key stays. `RemoveKey()`
removes it.

## Where LinkedIn opens

The LinkedIn button opens a profile in the browser profile that is logged
in to LinkedIn, with `open -n -a <browser> --args
--profile-directory=<folder> <link>`. The app never asks LinkedIn for
anything itself. See `internal/browser`.

`Linkedin()` answers the choice, each empty until Tim made one:

```json
{ "app": "Google Chrome", "folder": "Profile 1", "path": "~/Library/Application Support/Google/Chrome/Profile 1" }
```

`SetLinkedin(path)` chooses, by the Profile Path that chrome://version
shows, as it was pasted: whole, in quotes or with its name before it. One
that is no profile of Chrome, Brave, Edge, Vivaldi or Chromium is refused,
and an empty one takes the choice back. The app reads nothing of a
browser's, see [open-in-profile.md](open-in-profile.md#the-path-is-pasted-never-read).

`OpenLinkedin(id)` opens that person's LinkedIn
profile there. The interface names the person and the
app takes the link from its file, so it opens nothing else. A rejected
profile opens too, so Tim can look at it again. A person without a
profile is not found. With nothing
chosen it is refused with what to do and `"choose": true`, and the
interface leads to Settings.

## Updates

`Updates`, `CheckForUpdates`, `FollowChannel`, `SetUpdateMode`,
`RestartToUpdate` and `OpenCommit` are the app's own calls. See [UPDATES.md](UPDATES.md).

## The app's log

The log's calls are the app's own. See
[LOGGING.md](LOGGING.md) and `cmd/speakertrail-app/service.go`.

| Call | What it does |
| --- | --- |
| `Said(lines)` | the window's lines, `[{"at": 1763215200000, "level": "warn", "act": "a3", "toast": false, "text": "…"}]`, at most 400 written from one call, each cut at 2000 characters |
| `Acted(act)` | the person's act, `{"id": "a3", "at": 1763215200000, "what": "pressed button.btn \"Run\""}` |
| `AppLog()` | the log as Settings shows it, `{"path": "…/app.log", "files": 2, "bytes": 2430000, "lines": 9812, "toasts": [{"at": 1763215200000, "text": "…"}]}` |
| `WatchAppLog(on)` | true while Settings is open, so the log is sent as the Wails event `applog` as lines are written, at most once a second |
| `ShowAppLog()` | shows the log in Finder, refused while there is none |
| `RemoveAppLog()` | removes every file of the log, and nothing else in its folder, and answers the log as it is then |

The two the window says the log with are sent as they are, never timed
or said themselves. Every other call the window makes is timed, see
What the window says in LOGGING.md.

## Backups

The backups' calls are the app's own, not `internal/api`'s. See
[backup.md](backup.md) and `cmd/speakertrail-app/backups.go`.

| Call | What it does |
| --- | --- |
| `Backups()` | where the backups stand, `{"folder": "…", "shown": "~/Documents/Speaker Trail Backups", "chosen": false, "busy": false, "failed": "…", "backups": [{"name": "Speaker Trail 2026-12-08 at 22.15.03.zip", "made": "2026-12-08T22:15:03+01:00", "bytes": 412000}], "unreadable": "…"}`, newest first |
| `BackUpNow()` | makes a backup now and answers the state. Refused while one is being made, failed with why when the Mac could not write it |
| `ChooseBackupFolder(useDefault)` | false asks for a folder in the open box, true goes back to the one in Documents. A folder without a backup from today gets one, and then the state is answered |
| `ShowBackups()` | shows the newest backup in Finder, or the folder while it holds none |
| `LookAtBackup(name)` | what a backup in the folder holds, `{"app": "0.1.0-pr202.abc1234", "made": "…", "version": 1, "people": 412, "searches": 37, "sum": "…"}`, refused for a name or a file that is no backup there, or one larger than 256 MB |
| `RestoreBackup(name)` | backs up what is here, puts the backup in place for the next start, quits and opens again. Refused while a run goes or a backup is being made, and for a name or a file that is no backup. Failed when the Mac could not back up what is here or put the backup in place |

Where the backups stand is sent again whenever it changes, as the Wails
event `backups`, so a backup made by the hourly look shows at once.

## The title bar and the window's colour

`Chrome('app')` is the app's own call.
It says how tall the title bar macOS laid out is and where its three
buttons are, in whole CSS pixels, `{"bar": 30, "left": 12, "right": 72}`.
All zeros mean the system draws its own title bar. The page asks once
when it starts and hears every change after on the Wails event called
`chrome`. `Chrome('report')` answers the same for the
report window, whose changes come as `chrome-report`. See
`cmd/speakertrail-app/chrome.go`.

`Ground(window, dark)` is the app's own too.
The page says whether it shows dark, when it starts and whenever that
changes, the Mac's own or a theme picked in Settings, and the window
takes the page's ground, `--bg` in `app.css`, as its own colour. That
colour shows wherever the page has not painted yet, a strip along an
edge while it is dragged. `window` is `app` or `report`, the report
window's page. See `cmd/speakertrail-app/ground.go`.

## Copy

`Copy(text)` puts the text on the Mac's
clipboard. It is the app's own call, see `cmd/speakertrail-app/clipboard.go`. The window's own
`navigator.clipboard.writeText` is refused in the app's web view with a
`NotAllowedError`, so the copy mark
on a first message and Copy on the Updates page ask the app instead. When
the Mac does not take it, the call fails with an `error` that says to
select the text and press Cmd+C.

## Quitting

Cmd+Q dims the app at once and says what happens next, the way
FrameFairy does. The first press only asks, Press ⌘Q again to quit, for
three seconds, the way Chrome does, on every page and whether a run goes
or not. A click or Escape takes the question away, and the next press
asks again. The second press says Quitting while the app stops a run that
goes and puts a ready build in place, and then it goes. Before it stops
anything it waits until the window has saved what was being typed, for
five seconds at most. Closing the
window quits without asking, the window there until the app goes, and so does **Relaunch** on the Updates
page, which was asked for with a click. So does a logout, restart or
shutdown of the Mac, which a question would cancel. The stopping happens
away from the main thread, see `cmd/speakertrail-app/quit.go`.

The Go side tells the page on the Wails event called `quit`,
`{"what": "ask", "ms": 3000}` for the first press, with how long the
question stays, and `{"what": "going"}` once the app is on its way out.
The page answers with the app's own call
`StayOpen()`, the question taken away, with Escape or a click,
so the next Cmd+Q asks again rather than quitting. On `going` it lets go
of the field with the caret in it, ends a dictation, and calls
`TypedSaved()` once all of it is saved. A logout, restart or shutdown
waits for nothing. View in the menu has no Reload, which threw away what
was being typed.

## Exclusions

An exclusion is a word or phrase, like "Online Marketing". A profile
search leaves out anyone whose headline or current roles contain one, and
`People` hides those found before, unless Tim connected with
them. A phrase matches at the start of a word, in any case, whatever
stands between its words, and also written as one word: "Online
Marketing" matches "Online-Marketing-Expertin" and "#onlinemarketing", but
"Coach" does not match "Lifecoach".

`Exclusions()` answers `{"exclusions": [{"id": 1, "phrase":
"Online Marketing", "people": 3}], "hiding": 3}`, in the German order of
the phrases, "Ärztin" with the A, whatever their case. `people` is how
many people one hides now, and `hiding` how many they hide together.
Someone two exclusions match counts for the first.

`AddExclusion('Personal Branding')` adds one and
answers every exclusion the same way, since a new one may take
people from the others. The phrase keeps its words, with single spaces
between them, at most 60 characters, and `added` says it as it was
kept. The same phrase twice is refused, so is one without a word or longer
than 60 characters, with words the window shows. The window sends
what was typed as it is, and so does adding a search (#109).

`DeleteExclusion(id)` removes one and answers every exclusion
left. The people it hid come back, or count for another that
matches them. The window neither sorts nor counts exclusions itself
(#105).

## Rounds

A round is one pass of tuning the searches and the points of the fit
with Claude, pasted into Rounds in Settings, see
[fit-score.md](fit-score.md#rounds-with-claude).

`Rounds()` answers `{"rounds": [...], "points_now": {...}}`, the
newest round first. Each is `{"n": 2, "at": "...", "text": "Speaker
Trail round 2\n...", "adds": ["Jungunternehmerin Köln"], "pauses":
["Fitnessstudio Inhaber"], "paused": 6, "rejected": 120, "rejected_names": ["Mara Probe", ...], "points": [{"key":
"works_with_people", "label": "Works with people", "part": false,
"points": 5, "before": 13}], "taken_back": "...", "newest": true}`. `adds` and
`pauses` are what its text asks for, `paused` how many searches it
paused in all the cities, `rejected` how many people it rejected and
`rejected_names` their names, in its order,
`points` the points lines it set, with what
they found before, `taken_back` is there once Tim took it back, and
`newest` says Take back undoes this one. `points_now` is `{"parts":
[...], "signals": [...], "start": false}`: the four parts of the fit in
their order, the signals a round set, each as `{"key", "label", "part",
"points"}`, and whether they are where they began. `part` says the
points are what a part gives at most.

`ApplyRound(text)` applies a round whole and
answers every round. A round the app cannot take changes
nothing and is refused with what refused it, like `Line 2: the app does
not know this line`. The first line is `Speaker Trail round N`. The
lines after it are `add search: <a kind of person and a city of NRW>`,
`pause: <a kind of person>`, which pauses every search for it, and
`points: <a part of the fit or a signal of Who they are> <0 to 100>`
and `reject: <ids of people>`, separated by spaces or commas, which
rejects each who is open, as Not this person does. Whom Tim connected
with, rejected or snoozed, and an id nobody has, are left as they are. A
round rejects at most 1000 people.
After the round the four parts add up to 100, each gives more than the
next, and a signal gives at most what Who they are gives.
A search has only letters, digits, spaces and hyphens, never names
LinkedIn, and is not there already. A round adds at most 10 searches, has
at most 60 lines of 120 characters, and a kind it pauses is asked for by
some search. A round with the number of one in place is refused.

`TakeBackRound(n)` undoes the newest round and answers
`{"Removed": 1, "Paused": 0, "Resumed": 6, "Unrejected": 120, "Points": true, "rounds":
[...], "points_now": {...}}`. `Points` says the points are back as they
were before the round, which they are unless Tim set them back to the
start since. A search it added goes, unless a run found people with it
or is taking it now, and then it is paused, and so are the searches
Spread made from it. A search it paused runs again, unless Tim changed
it since. Whom it rejected is open again, `Unrejected`, unless Tim
connected with them or took the rejection back himself since. Another
round is refused, one not in place not found. A search a
round added says `"round": 2` in `Searches`.

`PointsToStart()` sets the points of the fit where they began,
Back to the start, and answers like `Rounds`. It is a step of
Undo, which shows `{"kind": "points"}`.

## Speech models

The speech models' calls are the app's own. They are
what Settings shows under Speech models, see
`cmd/speakertrail-app/speechmodels.go`. The models live in
`~/Library/Application Support/Speaker Trail/models`.

| Call | What it does |
| --- | --- |
| `Speech()` | every model, whether it is on this Mac, the folder written with `~`, and the download under way, `{"models": [{"name": "…", "installed": false, …}], "folder": "~/Library/…/models", "job": {"id": "speech-1", "state": "running", "progress": {…}}}` |
| `InstallSpeechModel(name)` | fetches that model and answers the download at once |
| `CancelSpeechDownload(id)` | with an id like `speech-1`, stops that download or its unpacking. What arrived stays and the next Download goes on from there, and an archive that arrived whole is unpacked again without being fetched again |
| `RemoveSpeechModel(name)` | takes that model off the Mac, after Settings asked, and lets go of it if Dictate had it loaded |

`progress` says what the download does now in `text`, `fetching …` or
`unpacking`, the share done from 0 to 1 in `fraction` and the seconds left
in `remaining`, each -1 where it cannot be said yet. While it unpacks, the
share is of what the model takes once unpacked, and the seconds left are
at the pace it has kept so far.

Where a download stands is sent as the Wails event `speech`, in the same
shape as `Speech`.

## Language models

The language models' calls are the app's own, the same as
[Speech models](#speech-models), see
`cmd/speakertrail-app/languagemodels.go`. It is what Settings shows under
Language model. The models live in the same folder.

| Call | What it does |
| --- | --- |
| `Language()` | every model, largest first, whether it is on this Mac, the folder written with `~`, whether the app carries llama-server to run one, and the download under way, `{"models": [{"name": "…", "title": "Gemma 4 26B A4B", "download": 14439363584, "needs": 16624595968, "fit": "fits", "recommended": true, "installed": false, "inUse": false, …}], "folder": "~/Library/…/models", "server": true, "job": {…}}` |
| `InstallLanguageModel(name)` | fetches that model and answers the download at once |
| `CancelLanguageDownload(id)` | with an id like `language-1`, stops that download. What arrived stays and the next Download goes on from there |
| `UseLanguageModel(name)` | picks the model that drafts, downloaded or not, and answers in the shape of `Language`. Refused with why for a model that is not offered |
| `RemoveLanguageModel(name)` | takes that model off the Mac, after Settings asked. Not while a draft writes with it. Removing the model picked lets the choice go |

`seq` in `Language` is higher for every state than for the one
before it, so the window keeps the newer of the answer to
`UseLanguageModel` and the event that says the model loads ahead,
whichever arrives last.

A model FrameFairy has whole in `~/.framefairy/models`, by its size and
checksum, is linked from there rather than downloaded, so the two apps
share it on disk. While it is checked, `progress.text` is `copying`, with
the share read so far and the seconds left as a download has them, and
Cancel stops it. Such a model is `shared` from then on. A download that
arrived whole before it was stopped is read through again the same way,
with `progress.text` `checking`, rather than fetched again. The speech
models do the same.

`loaded` marks the model in memory now. The model that drafts is loaded
as the app starts, after it is downloaded and after it is picked, and
stays until the app quits, so every draft writes at once. The event
`language` says when it is in.

`standing` is whether a draft can be written now, `{"mark": "ok", "why": ""}`,
and what stands in the way when it cannot: `warn` when the model that
drafts is not downloaded, `err` when this build has no llama-server or
the model needs more memory than this Mac has. `why` says it in a
sentence. Settings, the dot on Settings in the sidebar and the first
message of a person with none all show this, and none of them works it
out alone.

`needs` is the memory the model takes while it writes, in bytes, and
`fit` what this Mac can do with it: `fits`, `tight`, `too big` or
`unknown`. `recommended` marks the largest model this Mac holds
comfortably, the one Settings offers. `inUse` marks the one that drafts:
the one picked in Settings, kept in the app's file as `language_model`,
here or not, and with none picked the largest on this Mac. While the one
picked is not downloaded, no draft is started rather than one written
with another. `job` is in the shape of a speech model's
download.

Where a download stands is sent as the Wails event `language`, in the
same shape as `Language`.

## Drafts

A draft is a first message to a person, put together on the Mac from the
template in Settings, with one variation of each part picked at random.
The language model writes only its hook, the parts `portrait` and
`reason`, from their profile and the prompt in Settings, `hook_prompt`.
The reaction it also wrote went on 29 November 2026, since Tim never
found it useful. Reading the file takes `#reaction_part#` out of his
template, and a prompt that is still the default of before goes back
to the default of now. It answers in JSON held to `draft.HookSchema`, which
llama-server turns into a grammar and the app checks again. The
grammar ends a part at its `maxLength`, so a part that long was cut
off and does not fit. The app also checks that every part is written
in the Latin alphabet, since the grammar lets the model write a letter
of any script, and that the portrait has at most three words. An answer
that does not fit is asked for once more. The prompt
goes in two turns: the paragraphs before the one of its first field as a
system turn, the same for every draft, and the rest, filled in for the
person, as the user's. llama-server keeps a checkpoint where the last
user turn starts, so the next draft reads only the person's part again. See
`internal/draft`. Drafts are written one at a time, in the order they
were asked for.

There is no button to draft or draft again (Tim, 4 December 2026).
Marking a person connected, `PatchPerson` with `connected`
true, drafts their first message when they have none, and taking it
back stops the draft, if it still runs. On the person page Connect
carries the draft's beam and fill while it is written, and a click on it
then stops the draft, `CancelDraft(id)`, and leaves
them connected. Opening a person drafts
nothing, since Tim writes only to whom he connected with (Tim, 4
December 2026: "just opening a profile isn't the trigger anymore"). A
draft goes on when Tim leaves the person, so the message is there when
he comes back. None is written for someone whose profile Tim rejected
as not theirs, nor for someone whose profile Exa's index has no copy
of, which Tim pastes, and whose paste drafts. A message Tim emptied, or
Undo took back, stays empty until he writes one or marks them connected
again, which drafts it anew from the template as it is then. Rejecting
a profile stops its draft, if it still runs. A link or a pasted page
starts one too, connected or not, see [People](#people).

| Call | What it does |
| --- | --- |
| `DraftJobs()` | the latest draft of each person since the app started, oldest first |
| `CancelDraft(id)` | stops the draft of person `id`. Refused when none is under way |

A draft is

```json
{ "id": "draft-3", "person_id": 7, "state": "writing", "model": "Gemma 4 26B A4B", "text": "Hallo Lea, danke", "started_at": "2026-11-19T14:00:00Z", "fraction": 0.6, "seconds_left": 4, "ended": false, "seq": 12 }
```

`state` is `queued`, `reading` (their profile from Exa, when the app has
no text of it yet, by the link and then by the name in it, like a run's
read: a draft whose profile Exa lacks fails and says to paste it, see
`PastePage`. While the going run reads their profile,
or has it still to read, the draft waits for that read instead, and
when the run found no copy it fails without asking Exa again), `loading` (the model, when it is not loaded), `writing`,
`done`, `failed` or `cancelled`. `text` is the message, from `writing` on
with `…` where the model's parts go, and whole once it is done. What the
model wrote in it is untrusted and shown as text. `problem` is set on a
draft that is done when the model's answer did not fit twice: the
message then has `…` where the model's parts go, for Tim to write, and
`problem` says why in a sentence, never with the answer itself.
`no_copy` is true on a draft that failed because Exa's index has no
copy of their profile, which the person shows already, so the draft
need not say it again.
`fraction` and `seconds_left` come from how long earlier drafts took, -1
and null before there was one. `ended` is true once it is `done`,
`failed` or `cancelled`. `error` says why a draft failed, in a
sentence that can go on screen, while that still stands: a profile that
came after the draft began, like a page Tim pasted or one a run read,
takes it away, told as the event `draft` at once, and the draft stays
`failed` with no `error` (#88). `fix` says what in
Settings fixes the failure, when something there does: `exa_key` for
the Exa key or its monthly budget, `language_model` for the model and
`template` for the first message template. `seq` is higher for every change than for
the one before it, of any draft, so the window keeps the newer of the
answer to `DraftJobs` and the event, whichever arrives last.

A draft that is done is kept on the person as `draft`. Reading a profile
counts against Exa's monthly budget like a search. A draft that needs
the Exa key fails with why when macOS keeps it back, and opening the
person again asks macOS again. A draft a link or a pasted page started
is part of the step the link or the page took, so one `Undo`
takes back both, and a redo does both again, see
`store.Store.Follow` (#161). A link to someone connected already takes no step, so its draft is a
step of its own. One Connect started is the app's
own doing and no step, so an undo still takes back what Tim did last:
the Connect, which stops the draft if it still runs, or a Not this
person that opened the next person. When Tim emptied the message and
Connect drafted it again, an undo of the emptying brings back his old
message, and a redo empties it again.
Each change is sent as the Wails event `draft`, one draft at a
time, and once a second while one runs. Where the app runs no language
model, Connect starts none.

## Judging

The language model judges a person on the Mac: whether Tim should ask
them onto the podcast, `ask`, perhaps, as the profile or their posts
tell too little or not all is right, `maybe`, or they are not for the
podcast, `no`, with one line on why.
It answers five questions, `yes`, `no` or `unclear`, `store.Questions`,
and whether the person is one of those the brief lists as not for the
podcast whatever else is true, `excluded`, only that, since it rejects
at once. Software, no posts or age the questions answer (Tim's report
of 4 December 2026, 19:11, where the model excluded for them). The verdict and the points come from those answers,
`store.Checks`, see [fit-score.md](fit-score.md#1-who-they-are).
It also says how old the person most likely is today, `age`, and in a
few German words what shows it, `age_why`, or 0 and nothing when the
profile hints at no age, see `judge.AgeAsk`. The dated step the app's
own guess comes from goes with the profile, like "Bachelor from 2010",
`judge.Steps`, but only when the profile text no longer shows it, since
the search answered it, and never the age it makes, so the model is not
drawn to the app's age. An age with no why is asked for once more. Tim, 9 December
2026: "Let's try to get better age estimations from the language model
during judgment [...] The estimation just has to be as good as possible
in an automated fashion." The model's age then wins over the guess,
for the fit, the age cut and what People shows, `store.Person.Born`,
with a reason that begins "The language model: ". An age or a year of
birth they state themselves still wins over both, and the guess wins
where its dated step rules the model's age out, `rubric.Latest`. A build without the age, main or another
pull request, saves the judgement without it, and back on a build with
it the person is judged again.
Tim, 2 December 2026: matching words "is not good enough. There needs
to be an element of intelligence, and this is exactly why we have the
local language model for". It is the model that drafts, loaded once for
both. It reads the brief in Settings, `judge_brief`, and Tim's own
decisions so far as examples, `judge.Decisions`: up to 12 people he
connected with, with the reason of the first message in his notes or
in the draft the app kept, the words after "weil", and up to 12 whose
profile he rejected himself, with his note, those with his words
first, then the newest. Someone a round rejected is no example, since
a round was Claude's guess, and nobody is an example for themselves.
The brief is the system turn. The examples, framed as examples and not
instructions since they hold other people's headlines, today's date,
so the model can tell how old a post is, Tim's note on the person and
their profile text are the user's turn. His note on
someone he connected with or rejected is left out: it is mostly the
first message he sent or why he turned them down, so the model would
read his decision rather than judge, and Compare would only count it
back. What it answers and how, the five questions, the JSON and a why in
German, in the third person and its own words, is `judge.Format`, added
after the brief in the code, so a brief Tim writes cannot break it. The
brief says whom Tim looks for and who is never for the podcast. A brief
he saved on 2 December 2026 still asked for a verdict at its end, and
that part goes when the app opens the file. It answers in JSON held to
`judge.Schema`, and an answer that does not fit is asked for once more:

```json
{ "own_business": "yes", "real_thing": "yes", "lives_from_it": "unclear", "tells_story": "yes", "shows_it": "yes", "excluded": false, "why": "Töpfert in Köln und erzählt, wie die Werkstatt entstand.", "age_why": "Ausbildung 2008, seit 2016 eigene Werkstatt", "age": 34 }
```
See `internal/judge`.

| Call | What it does |
| --- | --- |
| `Judging()` | `{ "job": …, "agreement": … }`, the judging under way or the last since the app started, null before the first, and how often the model agrees with Tim |
| `Judge(filter)` | `Judge('new')` is Judge on People, down the list People shows, `store.Data.JudgeList`: under any list but Rejected everyone with a profile text once under New, from the top as People shows it, and under Rejected whom the model or the app rejected and the model has not judged on the brief and text there are now, a job `from` `rejected`. Answers the job at once. Refused with why when no language model is downloaded, or for a filter People does not have |
| `JudgeDecided()` | everyone Tim connected with or rejected himself not judged yet, Compare in Settings. Answers the job at once, refused as `Judge` is |
| `StopJudging()` | stops the judging. Whom it judged keeps the verdict. Refused when none is under way |
| `TakeBackJudged()` | opens again everyone the model rejected, Take back in Settings, one step of Undo, and answers `{"taken_back": 12}`. The model never rejects them again |

Judge on People works down New from the top, in the order People shows
it, the newest day first and the best fit within it, so the row it
judges is where Tim looks. A run's people go in the same order. Why is
one German sentence in the model's own words, as `judge.Format` asks,
and the person shows it with the verdict as the first line under Who
they are, never as a quote, and the answers as one line each below it.

One judging runs at a time. People asked for while it runs join it,
and once it found nothing left to judge they start one of their own. A
run's end starts one for whom it found new or read the profile of, if
they are open and not judged, `from` `run`, and so does a page Tim
pastes, `from` `paste`, and nothing when no model is downloaded. Once
the app closes, nothing judges, and a judging under way stops,
`Judger.Close`. Open is someone New can show: not connected, rejected,
snoozed or hidden by an exclusion, with a profile text. A person is judged
again once the brief or their profile text changed, or how the model is
asked, `store.JudgeVersion`, all three in `Judgement.Of`, but
not for Tim's decisions since, which would ask for everyone each time.

Judge on People works whenever someone is new. It goes once down New as
People shows it, from the top, from any list but Rejected, each person
with a profile text once,
whether judged already, `store.Data.ToJudgeAgain`, or not,
`store.Data.ToJudge`, see `store.Data.JudgeOnPeople`. Tim, 5 December
2026, of a Judge that first went through whom it had not judged and then
started at the top again: "I would really prefer if that would be
deterministic in a way, so that there's just one list and it goes
through it and then it's done." Asked that evening whether Judge on
New should judge only whom New shows, he chose "Only the list I'm on".
Since 6 December 2026 New is the only list of the open. Whom the model
or the app rejected waits under Rejected, judged again only on a new
brief or profile text, and only by Judge under Rejected,
`store.Data.JudgeUnderRejected`, so a looser brief opens whom it no
longer turns down. Whom the age cut it judges once on the brief and
text, for the age it reads, see below. Whom Tim rejected himself it
never judges there. His own rejection always wins over the model's: a
person he rejects loses the model's no, and a copy of someone he
rejected brings its judgement but never undoes his review, and opening
the file or bringing a judgement back from `judgements.json` keeps his
too, so judging never opens them,
`store.keepOwnRejection`. Tim, 8 December 2026: "the people that I
rejected don't have to be suggested again because I made the
decision." Until 8 December 2026 Judge went on to Rejected after
New, and Tim saw "Judging 2 of 191" with 92 under New: "So where does
the one hundred ninety one come from?" He chose "The list I'm on", so
Judge counts the list it goes down, Rejected under Rejected and New
under any other, `store.JudgeListOf`. Under Connected and Snoozed it
still goes down New, as since 6 December 2026. The title under Rejected
says why it judges fewer than Rejected holds. While
it judges, the button says how far it is, "Judging 12 of 104", and its
title about how long is left. The model
answers with some chance in it, so one profile can get yes once and
unclear the next time. Tim, 5 December 2026: "it just judges from
different angles, and my hope would be that it just improves the
results." So the answers of the last five judgements on the same brief
and text count together, `Judgement.Each` and `store.Together`: for
each question the answer most of them gave, a tie by their mean, yes
counting 1, unclear a half and no 0, yes from three quarters, no up to
a quarter, unclear between. Excluded counts when more than half say so. The age is the middle one
of those that give an age, the younger of the two middles when their
number is even, with the why of the newest that gave it.
The verdict comes from what they come to, and Why stays the one before
when only that one agrees with it. A new brief or text starts afresh.

A job is

```json
{ "state": "judging", "from": "open", "person_id": 7, "done": 12, "total": 120, "failed": 0, "model": "Gemma 4 26B A4B", "started_at": "2026-12-02T14:00:00Z", "fraction": 0.1, "seconds_left": 432, "seq": 40 }
```

`state` is `loading` (the model, when it is not loaded), `judging`,
`done`, `failed` or `cancelled`. `person_id` is whom it judges now,
missing between two. `failed` counts those it judged without a verdict,
since the answer did not fit twice or the model gave none, like for a
prompt it refuses. Whoever that is is passed over and the rest are judged.
Three in a row, or everyone asked for, end the job as `failed`, with why
in `error`. A model that stopped answering is loaded afresh for the next
person. `fraction` and `seconds_left` come
from how long the last 20 judgements took, `judge_times` in the file, -1
and null before the first. Each change is sent as the Wails event
`judge`, and once a second while it runs.

`agreement` is what the model made of the people Tim decided on
himself, counted by verdict:

```json
{ "connected": { "ask": 62, "maybe": 12, "no": 6 }, "rejected": { "ask": 3, "maybe": 7, "no": 25 }, "unjudged": 4 }
```

Only verdicts on the brief and the profile text there are now count.
`unjudged` counts the rest of them with a profile text, also those
judged on an earlier brief, so after a change to the brief Compare asks
again. A person judged while open and then decided on counts too. The
model judged them before Tim decided, but he may have seen its verdict
then, so they are no blind test.

A verdict is kept on the person as `judgement` in the file, with the
model and when. People shows it on the row as `judgement`, `{ "verdict":
"no", "label": "Not for the podcast", "why": "…", "rejected": true }`,
null until judged. Its verdict is the one as it counts now,
`store.Data.VerdictOf`: worth asking whose Talks about what they built
counts as no, for want of a post of their own lately, is `maybe`, here,
under Who they are and in Compare, while the file keeps the model's
own. `not_judged` is true for an open person the app has
no profile text of, so the model cannot judge them, `store.NotJudged`,
and their row says Not judged, with how to give the app the text in its
title (Tim, 4 December 2026: "Why is then there no label"). A page Tim
pastes on someone open has them judged at once, `from` `paste`. The person shows the
judgement as Who they are, see
[fit-score.md](fit-score.md#1-who-they-are). `People` says whom
Judge judges on the list it answers, `judge`, `{ "list": "new",
"total": 12, "first": 4 }`: the list it goes down, how many, and how
many of them for the first time on this brief and text,
`store.Data.JudgeCount`. Why is the model's,
untrusted, and shown as text. The app's log names the person by id and
the verdict, never the why.

The app rejects too, whatever the verdict, someone likely older than
40, `store.OverAge`, and someone whose fit is 15 or less,
`store.FitCut`, see `store.Data.CutLongTail`. Tim, 5 December 2026:
"chances are I don't need to talk to anyone who's over 40", and that
evening: "Let's be strict about the age, and then the points in
general, and the empty profile piece, and no link [...] if the number
checks out to be a fit score 15 or below, then it's automatically
rejected." It cuts everyone open when the app opens, at the end of each
run and with each judgement, so a verdict from an earlier brief, a newer
age guess or a fit that fell since counts too. The age cuts anyone. Whom it cuts the
model judges on Judge under Rejected, once on the brief and text, so
its age decides and can open them again, and not again with each
Judge. Tim, 9 December 2026, of a Judge that went over them again:
"why is it starting at the top? Like we've been here already." Whom the model
cannot judge, with no profile text, the fit cuts as the rubric gives it,
from the words of their headline and roles. Tim, 5 December 2026, of
three such people still open at 13, 5 and 2: "I'm not sure if the
judgment didn't happen or whether the rejection didn't happen because
I thought that's the requirement now." Whom the model is still to
judge, with a text and no judgement yet, waits for it. Whom it cut and no longer holds for, as a fit that
rose or an age read younger, is open again at the next cut, on top of
New as if just found, and the model judges them like anyone new. It lives on the person as
`auto_rejected`, `store.AutoRejection`, never in the profile's review.
The person says why as `rejected_because`, like "Likely 45, over 40" or
"A fit of 12, 15 or less", in the title of the row's verdict, with how
many judgements it comes from, `times`, or of its Not judged, and under
the buttons, "Rejected automatically: …". Builds of pull request 182
before 5 December 2026, 19:00, rejected the judgement itself for an age
or a fit, which opening the file takes off again, so the cut says why.
Not this person on someone the model never judged is kept on the person
alone, so a build without `auto_rejected` drops it, and the next cut
takes them again. Of the 53 people Tim connected with whose fit the app
kept, 2 stood at 15 or less then. Of the 48 he connected with since 1
December 2026, 9 are guessed over 40. In his report of 5 December,
18:11, 25 of 104 open people are over 40.
Everything below holds for these rejections as for a no, and opening
one again stops both for good.

A `no` rejects the person at once, Tim's choice of 2 December 2026,
`store.Data.Judge`, so they move to Rejected. Only someone still open
when the verdict comes: whom Tim connected with, rejected or snoozed
meanwhile keeps that. The rejection lives on the judgement alone,
`rejected` there, never in the profile's own review, so a build that
drops judgements when it saves leaves them open, never rejected by
Tim. The person's profile shows `review` `rejected` while it holds.
Not this person on the person, pressed, opens them again, and so does
Take back in Settings for everyone at once, one step of Undo. Either
marks the judgement `taken_back`, and the model never rejects them
again. A new brief judges again whom it rejected and Tim did not take
back, and whoever it no longer turns down is open again. A rejection of
the model's is no decision of Tim's: it is no example and Compare does
not count it, `store.Data.Decided`. `Judging` says how many it
rejected, not taken back, as `rejected`.

## First message template

The template a first message is put together from, as Tracery does it:
each part has variations, a draft starts at `origin` and picks one
variation of each part it meets at random, and `#name#` inside a
variation stands for a variation of the part `name`. An empty variation
leaves the part out now and then, a part with no variation at all leaves
it out always, and a variation written twice is picked twice as often. The app fills `#first_name#`, the language model `#portrait#` and
`#reason#`.
The first name is read from the name with the profile's link, skipping
titles like "Dr. med." and leaving out degrees, pronouns and taglines,
see [names.md](names.md). Where neither holds a first name for sure,
like "Dr. Beispiel", the greeting goes without one, "Hallo,", and the prompt's
`{{first_name}}` is the whole name.
A draft keeps the greeting it was made with. The first time the app
starts with this rule, a draft whose first line greets the person by
their family name, like "Hallo Probe," for "Jonas Probe", which older
builds could write, gets the first name in its place, or none, and
nothing else in it changes. A formal "Hallo Herr Probe," stays. It
runs once, `regreeted` in the file, and the log names whom by id.
What they fill in is put in as it is, never read for `#name#` again.
Tim's first template is `internal/store/first_message_template.json`.
In Settings a new variation is added the moment it is pasted, on Enter,
or when its box is left with something in it, and an empty box waits for
the next, so a second paste is a third variation. Shift and Enter starts
a new line in it. An empty variation is one added and then emptied.

| Call | What it does |
| --- | --- |
| `Template()` | the template, below, origin first and the other parts by name, whatever their place in the file |
| `AddTemplatePart('wave')` | adds a part of that name, as typed, with one empty variation, at the end, and answers the template with `added`, the name it was given. A name that is empty, wrong, or a part's already is refused with why, and the part there keeps its variations |
| `PutTemplatePart(name, ['Hallo', ''], 2)` | gives the part its variations, or adds it at `at` in the file, at the end when `at` is null. A part that is there keeps its place there |
| `DeleteTemplatePart(name)` | takes the part out. Not found for a part that is not there |
| `ResetTemplate()` | puts Tim's first template back |
| `TemplateExample(seed)` | `"Hallo [first_name], ..."`, one message put together at random, with what the app and the model fill in shown by name. The same seed makes the same picks, so Settings keeps its example while the text of a variation changes. Adding or removing one, or a `#part#`, can change the picks after it. New example picks a new seed |

Each change answers with the template:

```json
{ "parts": [{ "name": "origin", "variations": ["#greeting# #first_name#, ... #reason# ..."],
             "kept": "Origin is where the message starts, so it stays." }],
  "fields": [{ "name": "reason", "by": "model", "about": "Why they caught Tim's eye, the part after \"weil\"" }],
  "changed": true }
```

A change that leaves a template that cannot work is refused with why,
and changes nothing: a part named other than with small letters, digits
and `_`, or with the name of a field, `#name#` for a part there is not,
an invisible character, like a zero width space or a mark that turns text
right to left, where a control character other than a line break, the
joiner inside an emoji aside, counts as one, a part inside itself or more than 20 deep, no
`origin`, no `#reason#` that origin reaches, a longest message of more
than 3,000 letters, or origin taken out. Each part is walked once, so the
check takes as long as the template is. `kept` says why a part cannot be
taken out, origin or a part another part uses, and is missing when it
can. `changed` says the template is not Tim's first one any more.

## Report a Problem

Report a Problem's calls are the app's own. They
keep the draft of a report in `~/Library/Application Support/Speaker
Trail/report`, so a draft outlives the window and the app. See
`cmd/speakertrail-app/service.go`, `bugs.go` and `report.go`. A call
that fails says why in a sentence the window shows over the field of the
report.

| Call | What it does |
| --- | --- |
| `ReportDraft()` | the draft, `{"text": "…", "pictures": [{"id": "p1", "name": "Screenshot….png", "width": 1440, "height": 900}], "attached": 1, "people": false}`. A screen recording has `"recording": "mov"`, the ending it is kept under, and no size. Pictures removed are in it in their place with `"removed": true`, so the window offers one back where it was, and `attached` counts the rest. The window neither orders the pictures nor counts them itself (#109) |
| `ReportWindowOpen()` | true while the report window is open |
| `OpenReport(how)` | `OpenReport('bugs')` opens the report window, or brings it to the front |
| `ReportAbout(text)` | opens it with the words of a toast after what was written |
| `SaveReportText(text)` | keeps what was written |
| `AttachPictures()` | asks for pictures and recordings in a Finder dialog, PNG or JPEG, and MP4, MOV, M4V, MKV or WebM |
| `AttachPasted(name, data)` | adds a pasted picture or recording, `data` in base64. One too big is turned away by its name before it is read, with the reason in the draft |
| `RemovePicture(id)` | `RemovePicture('p1')` takes a picture out, and keeps it aside for Put it back |
| `PutBackPicture(id)` | puts it back |
| `ClearReport()` | empties the draft, and keeps it aside for Undo. People stays as it is |
| `TakePeople(on)` | true takes People along, and answers the draft. Every new draft starts with it off |
| `ReportProblem(what)` | makes the report, with `people.json` when the draft takes People, a zip on the Desktop, shows it in Finder, closes the window and answers where, `"~/Desktop/Speaker Trail report 2026-11-16 10.15.zip"` |

The window shows a picture from `/report-picture?id=p1`, the picture itself as PNG, which the app's asset server answers beside the interface. A recording has none.

At most 10 pictures and recordings, each at most 10 MB. A recording is
told by its first bytes and kept as it came, see
`cmd/speakertrail-app/recording.go`. The draft as it changes is sent
as the Wails event `report-draft`, and whether the window is open as
`report-window`. What goes into the zip is in
[LOGGING.md](LOGGING.md), Report a Problem.

## Dictate

Dictate writes what is said into Report a Problem and into the notes on
a person (Tim, 4 December 2026), one piece in the window for both,
`web/src/lib/dictate.svelte.ts` and `DictateButton.svelte`. In the notes
the microphone sits in the field's top right corner. It shows while the
pointer is on the notes or the keyboard on it, and while it listens and
writes (Tim, 6 December 2026, #185). What it hears and why it stopped
stand on the line over the notes, where Saved does.
What is said in the notes is saved once the dictation ends. Opening
another person ends it too, and its last words go into the notes they
were said for, also when they are written down only after that. Opened again
before those words are in, the notes take no typing until they are.

Dictate's calls are the app's own. See `cmd/speakertrail-app/listen.go`.

| Call | What it does |
| --- | --- |
| `Listen()` | opens the microphone and answers the recording's number, like `3`. Without a speech model it is refused and says to download it in Settings |
| `StopListening()` | closes it and answers what was said, `{"recording": 3, "said": ["…"], "hearing": ""}` |
| `SettleListening(recording, pieces, text)` | the window took those pieces into its field |
| `BreakListening(recording, pieces)` | the window took them in and moved on, so the next piece starts afresh |

While the microphone is open, how loud it is goes out as the Wails event
`loudness`, `{"recording": 3, "level": 0.4}`, and each piece the speech
model wrote down as `dictation`.

## Undo

Edit, Undo (Cmd+Z) and Redo (Cmd+Y) in the app's menu do not reach the
page as keys. The app sends the Wails event `undo`, `"undo"` or
`"redo"`, which reaches every window, and only the page that has the
focus takes it. It decides: Report a Problem undoes its own steps, a
text field undoes what was typed in it, and anywhere else the app takes
back the last change Tim made. So does a field that shows what the app
put in it, with nothing typed since, so Cmd+Y in the notes does again
what Cmd+Z took back. Every text field keeps its own steps in the page,
`web/src/lib/fieldundo.ts`, and the browser's undo is never asked: it
knows nothing of text the app puts in, keeps one list for the whole
page in WebKit, and put Tim's words in twice. See
`cmd/speakertrail-app/menu.go` and `internal/store/history.go`.

`Undo()` takes back the last change Tim made, and `Redo()`
does again what the last undo took back. A change is one
step: Connect, the notes, the first message, a draft a link or a paste
started, Not this person
and a pasted profile, each on one person. So is a search added, paused or
resumed, an exclusion added or removed, each change to the template,
Put back the first template among them, a setting changed, and the
browser profile LinkedIn opens in. Links added on People are one step, and
so is a pasted page that added someone. A change that changed nothing
is no step, and neither is a check or a read a run does. Steps are kept
while the app is open, up to 200, and a new step empties Redo. They
answer what they changed, so the page opens it, or `done` false when
there was nothing to take:

```json
{ "done": true, "shows": { "kind": "person", "id": 7 } }
```

`kind` is `person`, `search` or `exclusion` with its `id`, `template`,
`points` for the points of the fit, `setting` with its `key`, `linkedin_opens` for where LinkedIn opens, or
`people` for the people a run found or links or a page added.
The page opens the person, Searches, Settings or People.

A run is one step when it ends, finished or stopped: the people its
searches found new. Whom Tim added from a link while it went are no
part of it, adding them was a step of its own. The end of a run leaves
Redo as it is, since Tim did nothing then. Its undo takes them out,
their profile texts too.
Someone a step still in Undo changed, marked connected for example, was
changed since the run found them and stays. The undo of links added
takes out whom they brought in, and opens again whom they marked
connected. Whoever an undo takes out, their draft under way stops and
ends `cancelled`, and a draft that waits on the run's read of their
profile stops waiting. A redo puts the people back with their ids, as they were
when the undo took them out, but for someone here again under their
link since, who stays as they are. Such a step says what it did in
`said`, for the page to show:

```json
{ "done": true, "shows": { "kind": "people" }, "said": "Took out 10 people the run found. 2 you changed since stay" }
```

A run's searches and checks, and what it cost, stay as they were. A
run that still goes no longer reads whom an undo took out, or no longer
asks a read for, and reads whom a redo put back who waits for theirs,
so its count of reads holds. After a run, its step is above every change
Tim made while it went, so the first Undo takes the run and the next
takes those changes. A search or an
exclusion that was added is taken out by its undo, and one removed
comes back with its id. A search a run took since, one a run under way
takes, or one that found someone, stays, and so does an exclusion whose words were added again
since: the undo is refused, as below.

An undo of a pasted page, or of a link that marked someone here
connected, stops the draft it started, if it still runs, see
`draft.Drafter.Undone`. An undo puts back only the
fields the step changed, so what a run changed since stays. When one of those fields changed again since, it
writes nothing and is refused, "This has changed since, so it cannot be
taken back", and every step behind it in the same list goes, since they
rest on it.

The language model picked in Settings is no step, since picking one
loads it.
