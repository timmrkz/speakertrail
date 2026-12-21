# First names

A first message greets a person by their first name, "Hallo Mara,". The
name comes from their LinkedIn profile as they wrote it, and people write
far more there than their name: "Dr. med. Mara Beispiel", "Mara
Beispiel, MBA (sie/ihr)", "𝗠𝗮𝗿𝗮 𝗕𝗲𝗶𝘀𝗽𝗶𝗲𝗹 🚀 Coach", "BEISPIEL, Mara".
`internal/names` is the one place that reads it. The draft, the prompt's
`{{first_name}}` and the fit rubric's company named after someone use it.

## How it reads a name

1. Bold, italic, script, wide and small capital letters are plain
   letters. Emoji and other symbols part words.
2. A nickname between the first and the family name, in quotes or
   brackets or after "aka", is the name a greeting takes: "Katharina
   „Kati“ Vogt" is Kati. Other brackets, like pronouns, "(FH)", a role
   or a maiden name at the end, are left out.
3. What follows a bar, a slash or a colon is a tagline. Where the name
   is in other letters, like Cyrillic, and the tagline holds it in Latin
   letters, the greeting takes those.
4. Titles before the name are skipped: Dr., Dr. med., Prof., Dipl.-Ing.,
   Mag.a, RA, StB, Dott., mgr inż. and the like, with or without dots and
   spaces. A word that only follows a title, like "med" or "Ing", is
   one, so "Phil" and "Ing" stay first names elsewhere. Initials are
   skipped too. A title after a word starts the name where a name
   follows it, and the words before it are a role or a business,
   "Praxis Dr. Ulrike Probe". A link word the name writes itself, like
   `praxis` of `praxis-beispiel` for "Praxis Dr. Beispiel", is never
   taken for the first name it leaves out.
5. Degrees and credentials after the name are left out: MBA, M.Sc.,
   PhD, ICF ACC. A word in small letters, like "für" or "geb.", starts
   a tagline. "von", "van" and "de" belong to the family name.
6. "Beispiel, Mara" and "BEISPIEL Mara" write the family name first.
   A legal form, like "GmbH" or "e.K.", is no word of a name, so "Mara
   Beispiel e.K." is Mara and "Probe GmbH" one word alone. A name with
   "& Partner" or "& Co." before any dash or emoji is a firm's, and
   greets nobody.
7. The profile's link helps last. LinkedIn makes it from the first and
   the family name, like `mara-beispiel-4b1a2c93`, so where two words
   of the name stand joined in it, those two are the name, and the one
   the name writes first is the first name. That finds Mara in "Coach
   Mara Beispiel", at `mara-beispiel` as much as at `beispiel-mara`. A
   word written twice, "Tischlerei Probe – Jonas Probe", is the family
   name a business is named after. Words of a tagline count
   only joined to a word of the name, so "Mara Beispiel | Yoga Köln" at
   `yoga-koeln` stays Mara. Where the name holds no first name, like
   "Dr. Beispiel", the word before the family name in the link is
   taken, like `annette-beispiel`.
8. The link never turns a name round. A handle can be written either
   way, `probejonas` for "Jonas Probe" as much as `jonas-probe`, so the
   name as written, which the person page shows, says the order: "Jonas
   Probe" at `probejonas` is Jonas, and "Probe Jonas" at `jonas-probe`
   is Probe, unless a comma or capitals say the family name comes first.
   Until 15 December 2026 a link the other way round made the name
   unsure, and Tim found that dumb, since the app already showed the
   first name (#222). A link the other way round counts only where its
   two words are the first two the name writes, side by side, as in
   his case. Otherwise it may join the family name with a trade or a
   role, `coaching-probe` for "Jonas Probe | Coaching" or `probe-coach`
   for "Coach Jonas Probe", and the greeting goes without a name. The
   link also says nothing for sure where it starts with a word the name
   leaves out, like `petra-hausmann-coaching` for "Hausmann Coaching". A
   name in Cyrillic or Greek letters takes its first name in Latin
   letters from the link only where the first letters show the link in
   the name's order, `olena-bondar` for "Олена Бондар", and is greeted
   as written otherwise.
9. One word alone, like "Weber" or "Merle", may be a first or a family
   name, so it greets nobody. LinkedIn's short form, "Mara B.", is the
   first name and an initial, and greets Mara. An emoji between two
   words, "Mara 🌿 Beispiel", parts the first and the family name.
10. A name in capitals or small letters only is greeted "Mara", Turkish
   ones in Turkish case, "İbrahim", "Işıl".

Where nothing holds a first name for sure, the draft greets without
one, "Hallo,", and the prompt gets the whole name. A greeting by the
family name, "Hallo Probe,", reads as an insult in German, and a `…`
Tim forgot to fill in would go out as it is, so a greeting without a
name is always better than a guess (Tim, 7 December 2026). The draft
takes out what stood only for the name, a space and a comma before it
or a comma after it at the start of a line, so "Hallo #first_name#,"
is "Hallo," and "dir, #first_name#?" is "dir?".

A draft keeps the greeting it was made with, so one an older build made
could still greet a family name. The first time a build with this rule
starts, a draft whose first line is a greeting with the family name,
"Hallo Probe,", gets the first name these rules read now, or none, and
nothing else in it changes. A formal greeting, "Hallo Herr Probe,", and
the whole name, "Hallo Jonas Probe,", stay. It runs once, so a greeting
Tim writes afterwards is never changed. See `store.Regreet`.

## How well it reads

Measured on 25 November 2026 on invented names, since real ones never go
into the repository, all in `internal/names/testdata`.

- `realistic.tsv`: 265 names in the shares one meets on profiles of
  self-employed people in NRW, more than half a plain "First Last",
  each with the link its profile would have. It was written blind, by
  someone who had not seen the rules, and measured once, as it came.
  This is the number to go by.
- `blind.tsv`: 326 hard names, also written blind, 145 of them without
  a link. The rules were improved where it showed a kind of name read
  wrong, so its second number is no longer blind.
- `names.tsv`: 139 names written with the rules in mind, "Yoga mit
  Mara" only in a comment, since it is read wrong.

The libraries were run as they come, on the name alone, since none
reads a link, from a scratch module outside the repository. A first
name counts when it is written exactly as the greeting writes it, so
"MARA" for "MARA BEISPIEL" is wrong. Links without a number at their end
were given one afterwards, so no test holds a link a real person might
have.

| Way of reading | realistic.tsv | blind.tsv, first run | blind.tsv now | names.tsv |
| --- | --- | --- | --- | --- |
| the first word, before this change | 210 (79 %) | 148 | 148 | 69 |
| `internal/names` | 256 (97 %) | 264 | 303 | 138 |
| python-nameparser 3.2, the best open library found, Python, LGPL | 228 (86 %) | 220 | | 115 |
| Go: vinser/parse-full-name | 219 (83 %) | 177 | | 86 |
| Go: caffix/fullname_parser | 219 (83 %) | 175 | | 85 |
| Go: polera/gonameparts | 206 (78 %) | 152 | | 67 |
| probablepeople 0.5 | 179 (68 %) | 144 | | 70 |

Since 15 December 2026 the name as written says its order, also where
the link has it the other way round, rule 8 (#222). Before that, from 7
December, such a name was greeted without one. On the same sets a name
is greeted right, without a name, or wrong, before and now. "Family
name" counts greetings by a family name:

| Set | right, before | now | no name, before | now | wrong, before | now | family name, before | now |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `realistic.tsv`, 265 | 254 | 254 | 4 | 3 | 7 | 8 | 0 | 1 |
| `blind.tsv`, 326 | 305 | 305 | 5 | 4 | 16 | 17 | 1 | 2 |
| `names.tsv`, 151 | 145 | 145 | 6 | 5 | 0 | 1 | 0 | 1 |

No name read right before is read wrong now. The three names that went
from no name to a family name are written family name first, with the
link the other way round: "Zhang Wei" at `wei-zhang`, "Kessler Jonas"
and "Beispiel Mara". They are invented, and the person page shows them
so. Tim chose this on 21 December 2026: greet the first name
as the person page shows it, and accept that such a name is greeted by
its family name. Both real cases Tim reported, on 7 and 15 December, were the other
way, "Jonas Probe" at `probejonas`, which the sets did not hold, and
which is greeted right now. `names.tsv` holds two such names since, 153
in all.

The names still greeted without one are marked `# unsure` in the sets:
one word alone, like "Merle", a link that starts with a word the name
leaves out, like "Mara Beispiel" at `coach-mara-beispiel`, or a link
the other way round whose words stand apart in the name, like "Nguyen
Thi Mai" at `mai-nguyen`. The family names greeted are marked `# miss`,
the three above and "Krüger Gabriele", with no link, see below.

One of the nine names of `realistic.tsv` read wrong was a mistake,
"Dipl.-Psych. Claudia" greeted "Psych", fixed since, so it reads 257
now. The other eight are marked `# miss` there.

The Go libraries are made for English names, "Mr.", "Jr.", "III", and
know no German titles. python-nameparser knows many, but misses titles
without their dots, styled letters and the link, and would need Python
on the Mac. So none is used.

## What it still reads wrong

The names read wrong today are marked `# miss` in `realistic.tsv`, 8
of 265, `blind.tsv`, 17 of 326, and `names.tsv`, 1 of 153.

- A role or business before the name with no title between, like
  "Hebamme Lotte Brinkmann" or "Coach Imke", where the link does not
  hold the name.
- A role written into the link as well, "Fotografin Mara Beispiel" at
  `fotografin-mara-beispiel`, since "Anna Lena Beispiel" at
  `anna-lena-beispiel` looks the same.
- Two given names used together, like "Maria Grazia" or "Abdul Rahman",
  are greeted by the first alone.
- A family name first without a comma or capitals, "Krüger Gabriele"
  or "Zhang Wei", whatever the link says, since the name as the person
  page shows it says the order.
- A name inside a sentence, "Yoga mit Svenja", "Hey, I'm Grace Okoye".

A list of first names, like the given names of Wikidata, would find the
first name among other words. Tim turned it down on 7 December 2026:
the name is read from the name and its link alone, and where they leave
it open, the greeting goes without one.
