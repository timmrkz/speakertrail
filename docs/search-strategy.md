# Who to look for: a search strategy for My First Memory

A brief for the next stage of the engine. It says who makes a good guest,
where such people are found in NRW, how the engine tells them apart, and in
which order to build it. What is built so far is under
[Where it stands](#where-it-stands). Since 8 November 2026 runs take only
profile searches, see [Profile searches only](#profile-searches-only).
The sections after it describe the wider engine of events, portfolios,
directories and post searches. Since 10 November 2026 Speaker Trail is a
Mac app and that engine is gone from the code, it stays in git history.

Speaker Trail stays the code name while the idea finds its shape. The
engine has moved from speakers at events towards people worth a
conversation.

## Profile searches only

Decided with Tim on 8 November 2026, after testing the engine as it was.
A run then did everything at once: it crawled event pages at one request
every 5 seconds per website, read events with the local model and looked
up imprints. It ran for 7 or 8 minutes and did not finish. Many of the
people it suggested could not be found on LinkedIn, and the one with a
confirmed profile was a management consultant, shown as a good fit.

So the engine has one way in now, the one that worked from the start:
people who are on LinkedIn and active there.

**A profile search** is a source that asks Exa for LinkedIn profiles of a
kind of person in a place, like "Yogalehrerin Köln" or "Gen Z Unternehmer
NRW". It is one call to Exa, which reads its own index and never
LinkedIn itself, so a run of ten takes well under a minute. Exa answers
with the profile's headline, place, roles, education and the dates of its
latest posts, comments and reactions. Exa is asked for up to 30,000
letters of the profile's text, since it writes the activity last, after
every job, and is billed by the page, not the length. The dates come
from all of it. Up to 8,000 letters are kept on the person, which is
what a draft writes a first message from: when the text is longer, the
end of the career and the education give way before the activity,
which keeps up to half. Builds before 27 November 2026 asked for 8,000
letters, so a long career took the activity along, and the person
showed No activity on LinkedIn known, or an older date. Everyone whose
text from Exa is 7,000 letters or more is read again once, in the next
run. A person found before it was kept has it read once from
Exa's index when a draft asks for it, one call against the month's
budget.

**Only who passes every one of these is kept**, nobody else is stored:

1. **A LinkedIn profile**, so Tim can reach the person in one click.
2. **Lives in NRW**, by the profile's place.
3. **Active on LinkedIn**: a post, comment or reaction in the last six
   months (`profile_active_days`, 183), and **a post of their own**
   among the activity the profile lists. Who only likes and comments is
   left out, since 6 December 2026: Tim connected with 9 of the 98 such
   people he decided on. Activity whose kind the text does not show
   keeps them, see `engine.Guest`.
4. **Runs their own business**: owner, founder, self-employed, freelance,
   managing partner, or a small company named after them, read from the
   headline and the roles held now.
5. **Not ruled out**: consultants, agencies, law and tax offices,
   recruiters, sales, politicians, therapists, large companies and
   corporate titles. A sales trainer or a psychological counsellor is
   not ruled out. Nor left out by one of Tim's exclusions, like "Online
   Marketing", see [Connections steer the searches](#connections-steer-the-searches).

Everyone kept is scored with the rubric as before, with **Likely under
30** on top, guessed from the years on the profile, see
[Next: younger owners](#next-younger-owners).

**The starting profile searches**, 82 of them, in
`internal/importer/data/profile_searches.csv`:

- 24 aimed at younger people, run first: "Gen Z Unternehmer", "Gründerin
  direkt nach dem Studium", "junger Gründer" and "Gründer unter 30", in
  Köln, Düsseldorf, Bonn, Essen, Dortmund and NRW.
- 18 for founders in English, run first too, because many young founders
  write "Founder" rather than "Gründer": "young founder", "founder under
  30" and "student founder", in the same six places. Added on 10
  November 2026.
- 40 for the archetypes in [Who fits](#who-fits): personal trainers,
  martial arts schools, yoga studios, life coaches, nutrition advisers,
  gym owners, physiotherapy practices and dance schools, in the five
  cities.

A run takes the ten that are due (`profile_searches_per_run`), the best
first, see [Connections steer the searches](#connections-steer-the-searches).
When fewer are due, it makes new ones to fill the ten: kinds of person
that led to connections, in more cities of NRW, see
[fit-score.md](fit-score.md#how-the-fit-steers-the-searches).
Each asks for 25 profiles (`profile_search_results`) and is due again
after 30 days (`profile_search_check_days`).

**Removed on 10 November 2026**, with the move to a Mac app: events,
portfolios, directories, website searches, lookups, reads by the local
model, post searches and the public calendar. They are in git history,
before pull request #9.

A live check on 8 November 2026, two runs of ten profile searches, each
run done in 4 seconds. The first took the ten aimed at younger people in
Köln, Düsseldorf and Bonn and kept 67 people, all with a confirmed
LinkedIn profile, 35 of them likely under 30. The second took personal
trainers, martial arts schools, yoga studios, life coaches and gym owners
in Köln and Düsseldorf and kept 52 more, owners of gyms, studios and
practices, most of them between 30 and 50. A founder who writes
"former founder" is no longer counted as running a business.

**The workspace** has three screens now:

- **People**, with the Run button. Only people a profile search found,
  and whoever Tim connected with before, the best fit first, see
  [fit-score.md](fit-score.md). Each row says its fit and
  about how old the person is and when they were last active on
  LinkedIn. Filters: all, under 30, connected, rejected. Someone Tim
  connected with is only under connected, and someone whose profile he
  rejected as not this person only under rejected, so all and under 30
  shrink to whom he can still reach out to. Marking a person connected
  drafts their first message on the Mac.
- **Searches**, the profile searches. Add one, pause one, see how many
  people each found and how many of them Tim connected with, in the
  order runs take them, see below. The exclusions sit here too, behind
  one click.
- **Settings**, the Exa key, the settings for profile searches, and the
  language model with the prompt it writes the hook of a first message
  from, and the template the rest of the message is picked from.

## Connections steer the searches

Decided with Tim on 10 November 2026.

**Connected, or not.** Tim marks a person as connected once he has
connected with them on LinkedIn. That is the only decision. Whoever he
does not connect with simply stays open, so there is no skipping any
more. People he kept before are connected now, people he skipped are
open again. The later steps of the funnel, contacted to recorded, count
as connected too.

**The best searches first.** Each profile search counts the people it
found and how many of them Tim connected with. Of the due searches, a run
takes, in this order, `RankSearches` in `internal/store/rank.go`:

1. Searches that never ran, so each gets one try. Those Tim added come
   before the starting ones.
2. Searches that led to connections, the most first, and among the same,
   those with the larger share.
3. Searches whose people Tim never connected with, those that found more
   people first. A search that found nobody runs only when there is room.

The Searches screen shows them in the order runs take them, as the
server sends it, `InRunOrder` in `internal/store/searches.go`: the due
searches in this order on top, so the first ones are those the next run
takes, then those waiting for their day, the soonest first, and the
paused ones last.

**Exclusions.** Some searches brought mostly online and LinkedIn
marketing experts, and Tim wants more kinds of people. An **exclusion**
is a word or phrase, like "Online Marketing". A profile search leaves out
anyone whose headline or current roles contain one, and People hides
those found before, unless Tim connected with them. They stay in the
file, so removing an exclusion brings them back. A phrase matches at
the start of a word, in any case and whatever stands between its words,
so "Online Marketing" also leaves out "Online-Marketing-Expertin" and
"#onlinemarketing", see `rubric.Excluded`. Six to start with: Online
Marketing, Social Media Marketing, Performance Marketing, Personal
Branding, LinkedIn and Sichtbarkeit. Tim edits them on the Searches
screen, which also says how many people each one hides.

A live check on 10 November 2026, ten founder searches, half of them the
new English ones, and two archetype searches: 85 people kept, 46 of them
likely under 30. 8 of the 85 had words like marketing, social media,
content or Sichtbarkeit in their headline, so the marketing experts Tim
saw may come from particular searches. The counts per exclusion will
show it.

**Founders in English.** Many young founders write "Founder", not
"Gründer". 18 starting searches ask for "young founder", "founder under
30" and "student founder" in the five cities and NRW.

**Since 27 November 2026** a run with room makes new searches itself, of
the kinds that led to connections, in cities they were not asked in yet.
Since 6 December 2026 the kinds with the best rate of connections go
first, only within 50 km of Where you are, and the searches of a kind
whose people Tim seldom connects with pause themselves, see
[fit-score.md](fit-score.md#how-the-fit-steers-the-searches).

**Next**: new searches made from what the people Tim connected with have
in common.

## What we learned

Two runs found real founders, and Find on LinkedIn reached their profiles
well. So the method works: find a person, see why they count, open their
profile in one click.

What does not work yet is the fit. Many founders the engine finds build
funded tech companies. They play the funding game, wear its suits and
speak its language. For a podcast about a person's first memory that is a
poor start. It is hard for them to step out of the role and talk about
something intimate.

The guests who worked, and the ones in the pipeline, share a pattern:

| Episode | Who, in short | What fits |
| --- | --- | --- |
| 1 | owns a Brazilian jiu-jitsu gym and teaches there as a black belt | athlete, coach, owner, close to people every day |
| 2 | built a skills company inside a founder community, runs his own events, sold companies, likely never raised money | scrappy, bootstrapped, runs events |
| 3 | very young, built a house cleaning business | bootstrapped, real world, close to people |
| 4 | switched from tech to emotional coaching | coach, career switch, cares about people |

Names stay out of this file, because the repository is public.

The first searches found the right kind of people, owners of studios and
gyms, but most of them are not on LinkedIn. Someone who fits but cannot be
reached there does not help. LinkedIn is where people talk about their
ideas, their convictions and their business, and where Tim has reached
guests before. Instagram accounts are often quiet or all show. So the aim
is people who fit **and are on LinkedIn**, best of all people who write
there.

A test with Exa on 30 September 2026 showed how to find them. See
[Active on LinkedIn](#active-on-linkedin).

## Who fits

**The core idea: people who work with people.** Their work is face to face,
they run it themselves, and they are used to talking about what matters to
someone.

Good fits:

- athletes, and coaches of any sport
- owners of gyms, combat sports academies, yoga and movement studios
- fitness, health, nutrition, habit and lifestyle coaches
- mental health coaches, emotional and life coaches, coaches for couples
- authors of books, above all non-fiction about life, body, mind and work
- owners of small businesses close to everyday life: cleaning, crafts,
  food, care
- founders who bootstrapped, sold companies, and run their own events,
  meetups or communities
- people who switched careers towards work with people

**Therapists are out** for now. Licensed psychotherapists have strict rules
about what they say in public. Coaches are in.

**Only NRW** for now, because the conversations are recorded in person.

**Younger, and running their own thing.** Best under 30, and running
their own business, startup, academy, practice or studio. These two weigh
the same. See [Next: younger owners](#next-younger-owners).

## Signals the engine can read

Every signal comes with the passage that shows it, like the founder rule
today. A claim without a passage does not count.

Signals for a good fit:

| Signal | Where it shows |
| --- | --- |
| **Likely under 30** | the years of education and first jobs on the LinkedIn profile, see [Next: younger owners](#next-younger-owners) |
| **Works with people:** coaches, teaches, trains, treats, counsels | titles, about pages, course and class pages |
| **Makes things:** food, drinks, fashion, jewellery, cosmetics, furniture, crafts, art, games, a physical product | the headline and the roles held now on the LinkedIn profile |
| **Brings people together:** a dance or martial arts school, a club, a festival, events, a coworking space | the headline and the roles held now on the LinkedIn profile |
| **Owner-operator:** runs it themselves, small team | imprint names an owner ("Inhaber") or one or two managing directors, the site speaks as "ich", the roles held now on the LinkedIn profile |
| **Bootstrapped:** built from own means, no investors named | about page, interviews, no funding news |
| **Runs their own events:** workshops, seminars, open mats, meetups, retreats | event pages where they are host or organiser, not only speaker |
| **Author:** has written a book | about page, reading events, publisher pages |
| **Athlete:** competes or competed | about page, belt or title, club pages |
| **Career switch** towards people | about page |
| **Still active** | the signs of life the lookup reads today |
| **Active on LinkedIn:** a post, comment or reaction in the last six months | the newest activity on the profile, or the post a post search found, with its date |

Signals against:

- coaching, training or treating one person at a time, **Coaching or
  treatment**: personal training, life coaching, nutrition advice,
  physiotherapy, from the headline and the roles held now
- funding rounds, investors, "Series A", "backed by"
- corporate titles like "Head of", "VP", "Chief … Officer" at a large
  company
- a large team, or a company without a person behind it
- enterprise software sold to other companies
- quiet on LinkedIn: the last known post is more than a year old
- still studying or in training, like "Studentin" or "In Ausbildung"
- employed elsewhere: a job at another organisation beside what they
  founded, like "Digitale Projekte beim 1. FC Beispielstadt" next to
  "Founder of Probe AI"
- social media work, like "Social Media-Managerin", "Content Creator" or
  "Influencer"
- building on AI, "AI" or "KI" as a word

Scoring is kept simple and readable: a list of signals, each with its
passage, for and against. There is no hidden number. Since 22 November
2026 People sorts by the fit, from 0 to 100, which adds these signals to
how young a person is, how lately they were active and how near they
are, each part with why, see [fit-score.md](fit-score.md).

## Where they are found in NRW

### Searches

A fixed list of sources is not enough. Most of these people are on no
list and on no stage. They have a website with an imprint, and a search
finds it, the way Tim would search "BJJ Gym Köln" himself.

A **search** is a source like any other: a query instead of a page. Its
results are websites, each followed to its imprint and about page, like a
directory's entries, and only NRW counts. The starting searches are eight
kinds of people who fit, in the eleven biggest cities of NRW:

- BJJ gyms, combat sports schools, CrossFit boxes
- yoga studios, personal trainers
- life coaches, couples coaching, nutrition advice

Tim adds more on Sources, by typing a search instead of a web address.

Search providers stand behind one interface, in `internal/search`. Why
not Google itself: its robots.txt forbids bots on `/search`, and it blocks
automated searches within a few requests. The providers are:

- **Exa**, the one to start with. Its free plan needs no card and gives
  $10 a month, about 1,400 searches at 10 results each.
- **Tavily**, whose free plan has 1,000 searches a month. Its sign-up may
  ask for a card.
- **Brave**, whose monthly credit covers about 1,000. It needs a card.

One is enough, because a run takes only three searches. Those with a key
are used together: each search goes to the one with the largest share of
its budget left, and to the next when it fails. Every call counts, also a
failed one, because it may be billed. Once a budget in Settings is spent,
the engine stops calling that provider. Another provider is one more type
with a `Search` method.

A search brings up to 20 websites, 10 from Exa. A run takes three due searches, and a
search runs again after 30 days, both set in Settings. Platforms and list
sites like Yelp, Gelbe Seiten or Eventbrite are left out of the results,
LinkedIn and Instagram always.

### Active on LinkedIn

A person who fits but never posts on LinkedIn is hard to reach there. So
the engine looks for people who **write** on LinkedIn, in NRW, now. It
never opens LinkedIn for that. Exa has public LinkedIn profiles and posts
in its index, and the engine asks Exa, only from that index, never with a
live fetch. An unknown profile costs nothing and counts as not found.

What the tests on 30 September and 1 October 2026 found, with 22
searches and about 170 profile lookups for about $0.31 in all:

- **Profile searches** like "Inhaberin Yoga Studio Köln", limited to
  `linkedin.com/in`, find people who fit, in NRW: 56 of 60. Each comes
  with jobs, company, place and dates as data, enough for the rubric.
  BJJ was the weakest and brought martial arts in general.
- **Most of them do not post.** A profile's full text lists its recent
  posts, comments and likes with dates. Only 11 of the 60 had posted in
  the last six months, 14 in the last year.
- **Post searches** limited to `linkedin.com/posts` find people who write
  about exactly what fits: quitting a job, the first year on their own,
  from employee to coach. Every post has a date, so the person is active
  by definition. But a post does not say where its author lives.
- **The author's profile says it.** A post's link names its author, and
  looking up the profile costs $0.001. 32 of 40 authors were found, the
  rest were company pages. Without a place in the search, only 7 of the
  32 lived in NRW, about NRW's share of the German speaking world.
- **A place in the query helps, a place required in the text does not.**
  With `#köln` in the query, 6 of 9 authors lived in NRW, with "in Köln"
  4 of 7. Requiring "Köln" in the post's text brought 1 of 6.

- **Posts aimed at a kind of person work for some kinds.** A second test
  on 1 October aimed post searches at yoga, BJJ, life coaching and
  personal training. Life coaches in Düsseldorf worked well, 5 of 6
  authors in NRW. BJJ and yoga brought mostly posts by gyms and studios
  as companies, and trainers mostly from elsewhere: 9 of 27 authors in
  NRW in all.

**One way: posts.** Both ways cost a fraction of a cent per active person,
so the cost does not decide. Posts win because everyone they find is
active, and the post is the reason to talk. A post search has a place in
the query, like "Ein Jahr eigenes Studio, was ich gelernt habe #köln",
and takes only posts of the last three months. Each author's profile is
looked up, and only authors in NRW count. Company pages are left out.
The post is why a person appears, with its date and link.

Profile searches with the activity check stay a fallback, only if posts
keep missing a kind of person Tim wants, like owners of gyms whose
studio posts instead of them.

The rubric reads the profile: works with people, owner, coach, and the
signals against. **Active on LinkedIn**, a post, comment or reaction in
the last six months, with its date, becomes a signal for a good fit. A
profile quiet for longer is a signal against.

What is kept of a profile: the name, the headline, the place and the
profile link. Of its jobs and education only two things: the year the
person was likely born, with the one step that shows it, like "Bachelor
from 2018", and the roles they hold now, like "Inhaberin, Studio
Beispiel". Of the post that brought the person: its link, its first
line and its date, in `person_posts`. Nothing else of a profile or a
post is stored.

Costs, from the tests: a search is $0.007, a profile lookup $0.001. One
active person in NRW costs about $0.005 to $0.01. Exa's free $10 a month
is enough for well over 1,000.

### Events

Today's sources are mostly startup events. The new people are on other
stages.

- workshops, seminars and open mats at gyms and academies
- readings in bookstores. The big chains and many independent shops keep
  event calendars, and the Literaturbüro NRW keeps one for all of NRW.
- health, fitness and lifestyle fairs. FIBO, the world's largest fitness
  fair, is in Cologne every April. In 2027 it runs from 8 to 11 April.
- retreats, breathwork and yoga events, running clubs
- the health, sports and self-growth categories on Meetup and Eventbrite
  in NRW cities

A shift that matters: **the host of a recurring event** is often the best
fit, not only the speaker. Someone who runs their own event for years is
scrappy and close to people by definition. The engine already knows
hosts, and they should count for more.

### Directories

Many of these people are listed, not on stage. A directory works like a
portfolio today: a list that leads to each website, then to its imprint
and about page.

- lists of gyms, like a national list of grappling gyms with a map
- the directories of the coaching associations, like ICF Germany, the
  Deutscher Coaching Verband and the DGfC, most of them searchable by
  region
- studio lists for yoga and movement

Each directory is checked against its robots.txt and its terms before it
becomes a source. A directory that forbids automated access becomes a
manual source, like any other site. No workarounds.

Directories are national. The imprint gives the postcode, and only NRW
counts.

### The person's own website

The imprint says who runs it. The about page, "Über mich" or "Über uns",
says who they are. That page carries most of the signals above: whether
they coach, whether they built it alone, whether they wrote a book.
Reading it is one more request per lookup and one question to the local
model.

## How it fits the engine

Most of the machinery exists. What changes:

1. **A fit rubric for the local model.** The model already reads event
   pages and says who is a founder, with passages. It gets a rubric with
   the signals above, and reads the about page too. The four guests serve
   as described examples, never by name.
2. **Directories as a kind of source**, next to portfolios, for lists of
   businesses run by people rather than startups. The lookup follows each
   entry to its website, imprint and about page.
3. **Owner-operators first.** The imprint rule today takes young
   companies. Sole traders and owners ("Inhaber") are the best case here,
   not an edge case.
4. **NRW by postcode**, for everything that comes from national lists.
5. **People by fit.** People opens on the best fits, with the reasons in
   one line, the way founders show today.
6. **Tim's decisions teach the engine.** Keeping or skipping someone is
   recorded already. Over time it shows which signals predict a keep, and
   the rubric is adjusted from that, by hand at first.
7. **Find on Instagram**, next to Find on LinkedIn. Coaches and athletes
   often live on Instagram rather than LinkedIn. It is a search in Tim's
   own browser, like the LinkedIn button. The engine never requests
   Instagram. The right search address still has to be checked.

## What stays the same

- The engine never requests LinkedIn or Instagram.
- robots.txt is respected, one request every 5 seconds per website.
- Only names, roles and profile links are stored, never email addresses
  or phone numbers. Coaches' directory pages often show phone numbers.
  They are not taken.
- The language model runs on Tim's Mac.
- Runs stay short.

## Order of work

Small batches, each one tested on Tim's Mac before the next.

0. **The workspace for the experiment:** People live and newest first,
   events stepped back, runs made solid. Tim reviews everything that
   follows here.
1. **The rubric on what we have.** Score the people already found, with
   reasons, and sort People by it. This shows whether the rubric matches
   Tim's sense of fit before any new source is added.
2. **About pages in lookups.** One more page per lookup, read by the model.
3. **A starting list of new sources**, events and directories from the
   lists above, each checked by hand for robots.txt and terms.
4. **Directories as a source kind**, with the NRW postcode filter.
5. **Find on Instagram.**
6. **Learning from keeps and skips.**
7. **Weekly suggestions**, once the experiment works.
8. **Searches**, added once the fixed sources proved too narrow: most
   people who fit are on no list, but a search finds their website.
9. **Active on LinkedIn**, see [Active on LinkedIn](#active-on-linkedin):
   post searches with the author's place, then the rubric signal for
   writing on LinkedIn.
10. **Younger owners**, see [Next: younger owners](#next-younger-owners):
    an age indicator and *runs their own business*, both from the
    profile, with the same weight.
11. **Learning from the funnel**: which searches bring people Tim
    contacts, who reply, and who record.

## Where it stands

Built, in the order above:

0. **The workspace.** People updates by itself while a run goes, newest on
   top. Runs show their true state, what they brought and what failed, in
   plain words with the action that fixes it. Events moved under More.
1. **The rubric**, in `internal/rubric`, over everyone found so far, with
   People sorted by it and every reason shown with its passage. One
   addition to the signals above: a startup's founders found through an
   accelerator's portfolio are *backed by a startup programme*, a signal
   against, because the imprint's one or two managing directors alone
   would put every portfolio founder at the top.
2. **About pages in lookups**, read by the rules and the local model.
4. **Directories** as a kind of source, with only NRW counting by postcode.
5. **Find on Instagram**, Instagram's keyword search in Tim's browser.
6. **Keeps and skips** on each person, counted per signal on Overview and
   in the report, with how the top 20 by fit were decided.
3. **The starting list of new sources**, 27 of them, each checked by hand
   for robots.txt and terms. Those that forbid automated access are
   manual sources.
8. **Searches**, with Exa, Tavily and Brave, see
   [Searches](#searches). Overview shows how much of each budget this
   month has spent.
9. **Post searches**, the first part of
   [Active on LinkedIn](#active-on-linkedin). 42 starting post searches,
   six kinds of story in seven places, two in each run. Each one is due
   again after 14 days.
10. **Writes on LinkedIn**, since renamed Active on LinkedIn, a rubric signal for, with the date and first
   line of the newest post. Once that post is more than a year old, the
   person is scored again at the start of a run and the signal becomes
   *Quiet on LinkedIn*, against. Someone without a known post gets
   neither.
11. **Likely under 30**, a rubric signal for, from the years on the
   profile of everyone a post search finds. See
   [Next: younger owners](#next-younger-owners) for how it is guessed.
12. **Runs their own business**, read from the roles a confirmed
   LinkedIn profile says someone holds now, like "Inhaberin, Studio
   Beispiel", "Gründerin" or "Freelance Designerin", or a small company
   named after them. A founder counts as running their own business, a
   corporate title in those roles counts against. All other signals read
   the roles too, like *Author* for "Autorin, Probe Verlag".
13. **Post searches aimed at younger people**, 28 more: "Mit 25
   selbstständig", "Direkt nach dem Studium gegründet", "Als Werkstudent
   angefangen, jetzt eigene Firma" and "Studium abgebrochen und mein
   eigenes Business gestartet", each in the seven places. They carry a
   point, so runs take them before the first 42. A live check on 28
   October 2026 found that the first post searches bring people aged 35
   to 55, none of 8 under 30. These four brought 9 of 24 under 30, and
   17 of 24 ran their own business.
14. **Profile searches only**, see
   [Profile searches only](#profile-searches-only). Everything else is
   paused. The signal Writes on LinkedIn became **Active on LinkedIn**, a
   post, comment or reaction in the last six months, and a new signal
   against, **Consultant, agency or office**, rules people out.
15. **Studies or in training** and **Employed elsewhere**, against, from
   22 November 2026. Tim rejected people high in People who said they
   founded something but study, or have a job at another organisation:
   "I would like to connect with people who are actually doing this full
   time so that it pays the bills." Both are read from the headline and
   the roles held now. A job counts only beside a company the person
   runs by name, and not when they work with people there, like a
   trainer at a gym, or hold a role beside the work, like a member or a
   speaker. Neither leaves anyone out, they only take points off the fit.
   When the rubric changes, the app scores everyone again as it starts.
16. **Social media work** and **Builds on AI**, against, the same day.
   Tim: "I'm not interested in AI platforms and social media managers or
   social media anything." A creator many people follow can still be
   worth talking to, so they only take points off the fit.
17. **Makes things** and **Brings people together**, for, and
   **Coaching or treatment**, against, from 1 December 2026. Of almost
   400 people, Tim found the personal trainers, coaches and consultants
   meaningless: "I'm looking for people who bring people together. And
   I'm looking for people who actually build real products that you can
   touch, that you can wear, that you can experience, that you can
   enjoy." See [fit-score.md](fit-score.md#1-who-they-are).

Waiting:

- **A key.** Searches wait until `EXA_API_KEY`, `TAVILY_API_KEY` or
  `BRAVE_SEARCH_API_KEY` is set, see the README.
- **Searches that learn.** Which searches bring people Tim keeps, and new
  searches made from what those people have in common.
- **The rest of [Active on LinkedIn](#active-on-linkedin):** adding a
  post search in Sources, and the post on the person's sheet.
- **Younger owners**, next, see
  [Next: younger owners](#next-younger-owners).

## First an experiment

Before anything is built for good, the strategy is tried as an experiment:
the rubric, the new sources and the tools they need. Tim reviews the
result where he does today, in the list of people.

Weekly **suggestions** come later, once the experiment shows the rubric
works. A suggestion is one person the engine puts forward as a likely
guest: the name, what they do, the signals with their passages, whether
they are still active, and Find on LinkedIn. Tim keeps them, to contact
them, or skips them, and a skipped person is not suggested again. How
many a week is decided then.

## The workspace for the experiment

Tim reviews on People while runs go. What that needs:

- **People updates by itself while a run goes.** New people appear
  without a refresh and without coming back later.
- **The newest on top, then the best fit.** People has no order to
  pick. New shows a day at a time, the last 24 hours first and the best
  fit first within each day, down to whom it found longest ago, with no
  cutoff in days. Connected, Rejected and Snoozed show whom Tim acted on last
  first (Tim, 6 December 2026).
- **Events step back.** They stay, as a source of people and for the
  public calendar, but they are no longer prominent in the workspace.
- **Runs need care.** Starting, watching and stopping a run feels
  rudimentary and brittle today. It has to feel reliable and solid:
  - a run always shows its true state: going, finished, stopped, or ended
    by a restart, and never a step that is no longer true
  - what it does now, by name, and what is left, with the time left
    measured, never stuck on a vague waiting message
  - when it ends, one line on what it brought: new people, new fits,
    startups looked up, and what failed
  - failures grouped by source, with the reason in plain words and the
    one action that fixes it, like retiring the source
  - Start and Stop answer at once and never leave the screen in between
  - the same state on every screen, the phone included, without a refresh

## Next: younger owners

Decided with Tim on 27 October 2026.

**Why.** The podcast's guests come from Tim's LinkedIn. Connecting with
people in his area is easy. The funnel thins out on the way to a
recording, and he is running out of new contacts. So the engine's job is
a steady flow of new people to connect with on LinkedIn.

**What counts, in order:**

1. **NRW.** It stays the limit, by the profile's place. No distance
   filter around the studio for now.
2. **Younger, best under 30**, and **runs their own business**: a
   founder, owner, coach, practice, academy or studio. Both weigh the
   same.
3. The archetypes in [Who fits](#who-fits).

**Age is an indicator, never a filter.** A profile rarely gives an age.
Exa's profile data has education and job dates. A degree finished in the
last eight years or so, or a first job about as recent, points to under
30. It becomes a signal for, with the dates that show it, like every
other signal. Nobody is dropped for it, and a guess is labelled as one.

How the guess works, in `internal/rubric/age.go`. Each step on the
profile that says something about age gives a year of birth, as if the
person were as old as most people in Germany are at that step:

| Step | Age at its start | Age at its end |
| --- | --- | --- |
| School, like the Abitur | | 19 |
| Realschule | | 16 |
| Apprenticeship | 17 | 20 |
| Service after school, like a Freiwilliges Soziales Jahr | 19 | 20 |
| Bachelor, a training in health, or studies with no degree named | 19 | 22 |
| Diplom | 20 | 25 |
| Meister | 22 | 25 |
| Master | 23 | 25 |
| Doctorate | 26 | 29 |
| Student job, internship | 19 | |
| Job shortly before studying | 17 | |
| First other job | 22 | |
| First job in a business of their own | 25 | |

An age or a year of birth people state themselves, like "19 year old
student", "23 Jahre alt" or "(*1981)", beats all of these. It is shown as
"Headline says 19 in 2026" or "Profile says born in 1981".

The end of school counts first, then the start of studies or a training,
then the first job, see [fit-score.md](fit-score.md#4-younger). Of the
same kind the earliest year counts, because a late degree makes someone
look younger than they are and an early start never does. With only jobs
shown, the age is the least they can be, so it says "at least" and is no
signal for. Jobs count only
when the profile lists two or more, because a single job held now is no
first job. An MBA, a course or a certificate says nothing, since they
come at any age. The passage is that one step and the age it gives, like
"Bachelor from 2018, so about 27", shown as a guess from the LinkedIn
profile. Under 30 is a signal for. Older is not counted against. Whoever
turns 30 is scored again at the start of the next run.

**Runs their own business** is read from the profile's current roles:
"Founder", "Inhaber", "Gründerin", "selbstständig", "Owner" at a small
company, or their own name as the company. A corporate title at a large
company counts against, as it already does.

**Then the funnel teaches the engine.** People already carry Tim's
steps: contacted, replied, call, yes, recorded. The engine counts these
per search and per signal. Searches whose people Tim contacts and who
reply run more often, those whose people he skips are retired, and new
searches are made from what the best contacts have in common.

## How we know it works

Tim looks at the newest people after a run, and at those sorted by fit.
Today few of them would be a guest. The aim is that at least half of the
top 20 by fit are people he would contact. The report counts keeps and skips per signal, so a signal that
misleads shows up.

## What a session needs

The cloud session cannot reach most websites. Its network is limited to a
list of allowed domains. To build and test this against real pages, the
environment needs a broader network access level, or the domains of the
chosen sources added to its list. Tim changes this in the environment's
settings.

## Open questions

- How many suggestions a week, and on which day? Decided after the
  experiment.
