# Backups

What Tim made in Speaker Trail, his people, his searches, his settings
and the language model's verdicts, lives in three files on his Mac. Tim
chose on 8 December 2026 that the app copies them once a day into a
folder apart from its own, which it only writes backups to, so that the
app breaking never loses them. Settings, Backups shows them and restores one.

## What a backup holds

A backup is one zip, like `Speaker Trail 2026-12-08 at 22.15.03.zip`,
named the way macOS names a screenshot, in the Mac's own time. It holds:

| File | What |
| --- | --- |
| `speakertrail.json` | people, searches, runs, exclusions, settings, the template of a first message, rounds |
| `profile-texts.json` | the text of each person's profile |
| `judgements.json` | the copy of the language model's verdicts, see `store.JudgementsName` |
| `about.json` | which build made it and when, how many people and searches it holds, and the SHA-256 of the three files |

`store.Backup` reads the three under the store's lock, so they are one
moment of the data, never one file from before a change and one from
after. The list is `store.Files`, which a build on trial keeps too, see
[UPDATES.md](UPDATES.md).

Left out on purpose, since each is pasted once or comes back by itself:

| Not in a backup | Why |
| --- | --- |
| the Exa key, `exa-key` | a paid key in plain text has no place in a cloud folder. On a new Mac, paste it in Settings, Exa, once |
| the models, `models/` | gigabytes, downloaded again in Settings |
| builds, `~/Library/Caches/Speaker Trail` | downloaded again on Updates |
| the log, `~/Library/Logs/Speaker Trail` | about this Mac, not about Tim's work |
| `updates.json`, `backups.json`, `update-before/`, `report/` | this Mac's own state. The new Mac follows main and backs up to Documents until told otherwise |
| where LinkedIn opens | it is in `speakertrail.json`, so it comes along. A new Mac may name its Chrome profile folders otherwise, then paste the Profile Path again in Settings |

## When a backup is made

`internal/backups`. The app looks when it opens and then every hour.
It makes one when the folder holds none from today and the files
changed since the last, by their SHA-256. A day without a change makes
none. Back up now makes one at once, whatever the day. While the app
holds nobody, as on a new Mac before Tim restores, it makes no daily
backup into a folder that holds one already, so the newest stays a real
one.

A backup is written to a hidden file in the folder and then renamed, so
the folder never holds half of one. Old ones thin out:

- every backup of the last 7 days stays
- of the last 30 days, the newest of each day
- before that, the newest of each month, for good

That is about 40 files after a year, a few megabytes each at most. Only
files named as a backup are ever removed. Whatever else is in the folder
stays.

## Where they go

`~/Documents/Speaker Trail Backups`, until Tim picks another with Change.
Use default goes back to it.

The folder picked is kept in `backups.json` in the app's folder, with the
SHA-256 of the last backup. It is a file of its own, as `updates.json`
is, so a build Tim tries that knows no backups never drops it.

A picked folder that is gone, renamed say, or in Google Drive while it is
signed out, is never made again. Settings says it is not there any more,
and Change picks it again. Once it is back, the next hourly look takes
that back.

The default folder is on the same Mac, so it covers the app breaking,
not a lost Mac or disk. A folder in Google Drive, picked with Change,
covers that too, and then Tim's people leave the Mac, into his own
account there. The app never picks a cloud by itself, and iCloud least of
all, which Tim does not use (24 December 2026).

The first time the app writes to Documents or a cloud's folder, macOS may
ask whether Speaker Trail may. Since every build is signed with Tim's
Developer ID, the answer holds across updates.

## Restore

Each backup in Settings has Restore, shown under the pointer. It asks
first, saying how many people and searches the backup holds. Then:

1. The app refuses while a run goes, as Relaunch does on Updates.
2. The backup is checked: a file of at most 256 MB, a zip with
   `speakertrail.json` that can be read, of a version this build knows,
   with texts it can read and judgements that are JSON. A backup of a
   higher `store.Version` is refused, as the app's file is. One of
   another build with the same version is taken, see
   [Backups of another build](#backups-of-another-build).
3. The files as they are now are backed up, so the restore can be taken
   back by restoring that one. If that backup fails, nothing is
   restored. While the app holds nobody, as on a new Mac, there is
   nothing to keep and no backup is made, as with the daily one.
4. Its files wait in `restore/` in the app's folder, written whole and
   then renamed into place.
5. The app quits and opens again, by a step of its own that waits for it
   to be gone, `reopen.go`, the way Relaunch opens a new build. A build
   of Updates that is ready does not go in place on this quit, since it
   would swap the app while the step opens it. Once the app is open
   again it gets the build ready anew, a downloaded one from its cache,
   one made on this Mac by making it again, and that goes in on the
   next quit.
   It is held from the moment Restore is pressed, so quitting while the
   backup of step 3 is made holds it too, and a Restore that fails lets
   it go again.
6. `store.Open` puts the waiting files in place before it reads the
   app's file. The files as they were go to `before-restore/` first. A
   file the backup lacks is removed, so verdicts of the people before
   never land on the people restored. Cut short by a crash, it is
   finished the next time the app opens. A waiting backup that cannot be
   read is set aside in `restore.unreadable`, and the app opens with the
   files it has.
7. The calls to Exa each month are the more of the backup's and those
   counted before the restore, so a backup of earlier in the month never
   lets a run spend past the budget.

The data in memory is never swapped under a run or a judgement. The app
starts again with the backup.

Restore needs an app that opens. With its file gone the app opens empty,
and Restore works. With its file damaged, so that it cannot be read, the
app does not open: move `speakertrail.json` out of the app's folder
first, then it opens empty. The app replaces that file whole on every
save, so a crash does not leave half of one.

## Backups of another build

A backup holds the app's files byte for byte, as the build that ran
then had saved them.

- **Of an older build:** it opens as an old file does, and what that
  build did not know starts empty.
- **Of a newer build, or of another pull request's:** as long as
  `store.Version` is the same it is restored, and what this build does
  not know in the three files is kept as it is and saved again, see
  `internal/unknown`. A build that knows it finds it there. A fourth
  file would not be: a build before it leaves it out without a word.

A build made from a branch without `internal/unknown` (#243) saves only
the fields it knows, and it saves as it opens. Restoring a backup in one,
or only switching to it, takes what it does not know out of the app's
file. The backup still has it, until it thins out, and restoring it from
a build that knows it brings it back. What was put in such a field since
the last backup is then in none, so Back up now comes before the switch
when that matters.

## On a new Mac

1. Bring the backups over: let Google Drive sync, or copy the folder.
2. Install Speaker Trail and open it.
3. In Settings, Backups, press Change and pick the folder they are in.
   It lists them. Restore the newest. The app opens again with
   everything in it.
4. In Settings, paste the Exa key and the Profile Path LinkedIn opens in,
   since the old Mac's profile folder may be another one here, and
   download the models.
