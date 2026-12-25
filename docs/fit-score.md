# The fit score: who comes first, and how the app learns from Tim

A spec for issue #68, written on 21 November 2026 before any code. It
says how People is ordered, what a person's **fit** is made of, how it
learns from whom Tim connects with, and how that steers the searches.
Tim agreed on it on 22 November 2026. The four fixed parts are built,
with People sorted by the fit. On 29 November 2026 Tim chose rounds with
Claude over the app learning by itself, see
[Rounds with Claude](#rounds-with-claude). Like your picks and the
searches made from Tim's picks wait until rounds show which patterns
hold.

## What Tim asked for

Tim, 21 November 2026: one measure of how well a person fits, with many
criteria, that orders the lists so he picks the best from the top. Age
already counts. A person who posted 5 days ago comes before one who
posted 5 months ago. A person near him comes before one far away. And
whom he connects with, and whom not, teaches the measure and the
searches, so the picks get better over time.

## What there was before the fit

- **The rubric**, `internal/rubric`, finds signals for and against a
  fit, each with the passage that shows it. The **score** is the
  signals for less those against, so a person has 1, 2 or 3 points.
- **Likely under 30** is one of those signals, guessed from the years
  on the profile. Older is not counted against.
- **Active on LinkedIn** is yes or no: anything in the last six months.
  Whoever is quieter is not kept at all.
- **The place** is only a gate: in NRW or not. Köln and Bielefeld count
  the same.
- **People** sorts by youngest first by default. Best fit sorts by the
  score, which ties almost everyone.
- **Searches** learn a little: a run takes the searches that led to the
  most connections first, `RankSearches` in `internal/store/rank.go`.
  Whom Tim connects with teaches nothing else.

## The fit

The **fit** is a number from 0 to 100. People, the newest people of a
run and every list of people are ordered by it, best first. Every point
has a reason Tim can read on the person, under Why. There is no hidden
number.

It has five parts. Four are fixed, in the order Tim gave on 22 November
2026: "the most important thing is that they are doing something. And
then the next most important thing is that they're actually active on
doing that thing and that they are talking about it. And then I think
the next important thing is that they are close to me. And then the next
important thing at the end is that they are younger."

| Part | At most |
| --- | --- |
| Who they are | 40 |
| Active lately | 30 |
| Near you | 20 |
| Younger | 10 |

They first counted 25 each. Tim found people at the top who showed
nothing beyond running a business and were not posting, there for being
young, and asked for this order. These are where the points start. A
round with Claude can change them, see
[Rounds with Claude](#rounds-with-claude). The fifth part, **Like your picks**,
learns from Tim and grows as he connects with people.

### 1. Who they are

Once the language model judged them, its verdict is the whole part. It
answers five questions, yes, no or unclear, `store.Questions`, the same
whatever the brief says: do they run
a business of their own, does it make something real, do a real
service or bring people together, where software and apps for
other businesses do not count, do they live from it, do they talk about
what they built, in posts of their own from the last months, their
About alone not enough, and does their profile show what they built,
both an About in their own words or the business described under
Experience, and a link to the business, to its website or its company
page on LinkedIn.
Tim, rejecting a martial arts school on 4 December 2026: "No link to
his Gym or Academy." And whether they are one of those
never for the podcast, like a coach, a consultant or an agency. The
model reads dates poorly,
so Talks about what they built is no, whether it said yes or unclear,
while Active lately gives no points, `rubric.NoPostLately`: with no
post of their own known, or none recent enough, nearly six months with
the points the fit starts with. The person says so, and why.
Tim, 4 December 2026, on a tick there beside no points for Active
lately, for a last post 19 months old: "a little bit of a
contradiction". The
verdict comes from the answers, not from the model,
`rubric.Verdict`: not for the podcast for someone excluded, without
a business of their own, or whose profile does not show what they
built, worth asking for a yes to all five, maybe for the rest. So worth
asking whose Talks about what they built counts as no is a maybe, on
the row and in the points, `rubric.VerdictOf`. Tim, 4 December 2026, on
people worth asking with empty profiles: "if there is no activity or
only comments being made and the profile is generally empty. Then this
should maybe even get demoted." No post of their own lately makes a
maybe. A profile that does not show what they built made a maybe too
until 5 December 2026, when Tim said "People that have an empty profile
don't make the cut", nor those who do not say what they do or do not
link their website. The verdict
sets how much the part can give, all of it for worth asking, half for
maybe, and the answers place the person within it: each yes a fifth,
each unclear a tenth. So worth asking gives 40, maybe 0 to 18, and not
for the podcast takes all of it away. A judgement from before the
fifth question counts the four it has until it is judged again.
So whom it turns down sinks far, to 20 points or fewer with the rest of
the fit, and below everyone worth asking. Its
profile is rejected at once too, so they move to Rejected until Tim
opens them again, see [api.md](api.md#judging). The person shows the
verdict with the model's line on why, and once Fit is opened one line
for each answer, which says no or not clear in words, with the signals,
which then count nothing, left out. A judgement from before the questions, of 2
December 2026, gave all of the part for worth asking and half for maybe,
and is judged again with the questions on the next Judge.

Tim, 3 December 2026, with three verdicts alone: "all of the top twenty,
thirty people here just have plus forty for who they are", and most
were worth asking, a frontend engineer and a student among them. "I
need somebody who talks about their business." Tim, 2 December 2026: "it's
great that we can find 1,000 profiles, but if we're just like matching
strings and put a number on something because something in the
description says the profile or the person works with people, like,
this is not good enough." How it judges, and how often it agrees with
Tim, is in [api.md](api.md#judging). Until it judged them:

The rubric's signals, as today, without age and activity, which have
parts of their own. Works with people, Makes things, Brings people
together, Built it from own means, Runs their own events, Author,
Athlete and Switched careers towards people are for. Coaching or
treatment, Raised money, Sells to companies, Backed by a startup
programme, Studies or in training, Employed elsewhere, Social media
work and Builds on AI are against. Why names them all, those against
with a minus in front of the points and no word more.

Tim, 1 December 2026, with almost 400 people: "I'm looking for people
who bring people together. And I'm looking for people who actually
build real products that you can touch, that you can wear, that you can
experience, that you can enjoy." The personal trainers, coaches and
consultants were "meaningless". So **Makes things**, like a fashion
label, a café, ceramics or sports equipment, and **Brings people
together**, like a dance school, a club, a festival or a coworking
space, count for, and **Coaching or treatment**, like personal
training, life coaching, nutrition advice or physiotherapy, counts
against. Of the top 50 of his open people by fit, 30 had coached,
trained or treated one person at a time, carried by Works with people,
and 6 made things or brought people together. Worked out again with the
new signals, 7 and 21. All three are read from the headline and the
roles held now, so a brand whose name says nothing, like "Probe GmbH",
shows none of them.

Each signal for is a third of the part, each against takes a third
away, from minus all of it to all of it, unless a round set the
signal's points. Below none it takes points
from the other parts, but never more than they give, so the fit stays
0 or more. Runs their own business is not counted, since everyone kept
has it.

Tim, 22 November 2026: people high up said they founded something, but
studied, or had a job at another organisation. "I would like to connect
with people who are actually doing this full time so that it pays the
bills." So **Studies or in training**, like "In Ausbildung/Studium", and
**Employed elsewhere**, like "Digitale Projekte beim 1. FC Beispielstadt"
beside "Founder of Probe AI", count against. A job counts only beside a
company the person runs by name, and not when they work with people
there or hold a role beside the work, like a member or a speaker. The
two Tim rejected stood at 33 and 32, and fall to about 20, below an
owner who shows nothing more. A company named after the person counts as
theirs here too, so a job beside it counts.

Tim, the same day, from a report: "I'm not interested in AI platforms
and social media managers or social media anything." So **Social media
work**, like "Social Media-Managerin", "Content Creator" or
"Influencer", and **Builds on AI**, like "AI" or "KI" as a word, count
against too. A creator whose content many people follow can still be
worth talking to, so neither leaves anyone out.

### 2. Active lately

From the newest post of their own the profile shows. The part halves
every 30 days:

| Last post | Part |
| --- | --- |
| 5 days ago | 89 % |
| 30 days ago | 50 % |
| 60 days ago | 25 % |
| 5 months ago | 3 % |

**How often they post** takes a share of that, since 6 December 2026.
A month is 30 days, counted back from the newest entry the profile's
activity lists, and the app counts in how many of the last 6 they
posted, `rubric.PostMonths`. How long ago that newest post was is the
fading above, from today. The months count from the list and not from
today because Exa's copy of a profile can be weeks old, and the weeks
since are not known either.

| Posted | Keeps | Why says, for example |
| --- | --- | --- |
| in 3 or more of the last 6 months | all | Posts regularly, in 4 of the last 6 months, last on … |
| in 2 of them | 0.8 | Posted in 2 of the last 6 months, last on … |
| in 1 of them | 0.6 | Posted once in the last 6 months, on …, or Posted in 1 of the last 6 months, last on …, for several posts in one month |
| in none | nothing | Stopped posting, last post on … |

A profile lists only its newest 8 to 17 entries of activity, likes
included, so for someone who posts and likes a lot the list can end
weeks back. A month is known when the list reaches back over all of
it, or when it holds a post. A month not known counts as a month
with a post. So someone who posted every week of a list that reaches
back 5 weeks posts regularly, and Why says "Posts regularly as far as
the profile shows, back to …". With 2 to 5 months known it says "in 2
of the 3 months the profile shows". A last post more than 90 days ago
says "Quiet since …" instead. Whom the app knows only the newest post
of keeps all of it.

Tim, 6 December 2026: "sometimes there's like just one post that they
made and then that counts full, even though they're not posting
regularly." In his report of that day, read this way, he connected with
54 % of the decided people 40 or younger who post regularly (51 of 95),
34 % of the others who posted in the last 6 months (32 of 95), 27 % of
those who stopped (16 of 60) and 13 % of those who never posted (10 of
76). Who posted in 2 months connected at 26 % (10 of 39) and who posted
in 1 at 39 % (22 of 56), too few people to tell those two apart. 0.8
above 0.6 follows Tim's words, not the report. Whoever measures again:
the report writes "[name]" in activity lines, and the "]" in it ends
the kind, so every like reads as a post. Replace it first.

Only a post of their own counts. A comment, a repost or a reaction
counts nothing, and so does activity whose kind the app cannot read,
since it has no profile text with dated entries. Tim, 2 December 2026:
"comments don't count", and 3 December: "I don't need somebody who's
writing comments. I need somebody who talks about their business."
The kind is read from the profile's
activity lines, `rubric.Writing`. Exa's index writes the name first,
like "Erika Beispiel liked this": "liked this", "reacted on this",
"loves this", "finds this insightful" and "gefällt das" are a reaction,
so is an entry that starts with "Gefällt mir" or "Likes". One rule,
`rubric.Reaction`, reads Exa's text and a page Tim pasted. "commented
on a post", "replied to a comment", "reposted this", "Reshared" and an
entry that starts with "Kommentar" are a comment or a repost,
`rubric.Posted`. Anything else, like "Posted", "posted this" or "shared
this", is a post of their own. So an entry in the text whose words the app
does not know counts as a post. A page
Tim pasted has its ages written as days the same way, a Reaction under
a line of their name and a reaction, like "Mara Beispiel likes this", a
Comment under one of a comment or a repost, like "Mara Beispiel
commented on this", a Post otherwise, see [api.md](api.md). Whom the
app has no profile text of, mostly people found before 20 November
2026, gets nothing here, since the app cannot tell a post from a like. A
search that finds them again brings the text. The words Exa's index
uses were read from Tim's own people in his report of 27 November 2026,
where about 1000 of 2400 entries were likes that had counted as
writing.

The date is what Exa's index last saw, which can be weeks old. It is
refreshed whenever a search finds the person again.

### 3. Near you

Settings gets **Where you are**, a city in NRW. The distance is a
straight line between the two cities, from a table of the cities the
app knows in `internal/place`, with no request to any map. The part
halves every 40 km. From Köln, for example:

| Person in | About | Part |
| --- | --- | --- |
| Köln | 0 km | all of it |
| Bonn | 25 km | 65 % |
| Düsseldorf | 35 km | 55 % |
| Dortmund | 75 km | 27 % |
| Münster | 125 km | 11 % |
| Bielefeld | 160 km | 6 % |

A person whose profile names only a region, like "Ruhr Region", or no
city at all, gets none. Until Tim sets Where you are, everyone gets
none and the part changes no order. What is not known gives no points,
so every point has a reason Tim can read. Until 27 November 2026 it gave
half, which showed +10 beside "City not known" (#91).

### 4. Younger

| Likely age | Part |
| --- | --- |
| 30 or younger | all of it |
| 31 to 34 | a fifth less for every year past 30, so 33 has 4 of 10 |
| 35 | none |
| 36 to 44 | below none, a fifth more for every year past 35, so 40 takes the part away |
| 45 or older | minus twice the part |
| not known | none |

Nobody turns a year older on 1 January. The language model says how old
someone is on the day it judges, so they are a year older a year later,
`store.Person.Age`. Where only a year of birth is known, a new year counts
from July on, when half of all birthdays are past, `rubric.Age`. Before,
the app counted years alone, so on 1 January 2027 it would have rejected
everyone of 40 as over 40 (the audit of 24 December 2026).

An age not known gives no points, as a city not known does. Until 27
November 2026 it gave half, and Tim saw +5 under Younger beside "Age not
known" (#91). An age people state themselves beats the guess, see below.
A guess that only says how old they are at least gives no points either,
but takes them away from 36 on, `rubric.OnlyYounger` (#208). The
fit leaves nobody out for age, but the app rejects whoever is likely
over 40, since 5 December 2026, see [api.md](api.md#judging). Until 4
December 2026 it gave none at 40 and minus twice
the part at 60. Tim rejected people of about 39 and 58 as too old, and
picked none from 35.

The steps are what the search answered when the person was found, and
the jobs and the education of their profile text, `rubric.StepsOf`, read
again whenever the rubric changes, so a degree the answer lacked counts
too. Several jobs at one company, single years and a page Tim pasted are
read as well. A Diplom, a Magister or a Staatsexamen is a first degree, begun at
about 20 and ended at about 25, so a Diplom from 2001 is a person born
about 1981, not 1978 as a master's would make them. A Fachwirt,
Betriebswirt or Kommunikationswirt counts like a bachelor's, a Meister
from 22, and a "Professional Merchant" like an apprenticeship. Whose
profile begins with a business of their own, with no school or degree
with years before it, is taken to have begun it at 25, not at 22 as a
first job or 20 as the years of work, `rubric.OwnFirst`: in Germany
founders were 34 on average in 2025, says the KfW-Gründungsmonitor, and
whoever began one at 20 shows a school or a student job beside it. Tim's
report of 5 December 2026 had people guessed at 33 to 39 from their own
studio of 13 to 19 years whom he found too old. Where the years of jobs
say more than the own business shows, the text leaves out jobs before
it, and they count from 20. Of the guesses in that report, 75 of 557
changed, all older. Two more of whom Tim rejected as too old came to
over 40, and one he connected with.

Tim, 9 December 2026: "the app is not very good at determining how old
somebody is", so people are rejected for an age they are not. "We just
need to get better at getting the age right", not reject fewer or more. Read
against their profiles in his report of that day, most of the 197
rejected for age show it, a degree or a first job of the 1990s. The
guesses near 40 rest on how old most people are at a step, so they can
be some years too old:

- A job titled as training or studies, like "Ausbildung zum Koch" or
  "Studium", is an apprenticeship from 17 or a student job from 19, not
  a first job at 22. Not a training people take later in life, like a
  yoga teacher's or a coach's.
- A job that begins up to 4 years before a first degree, an
  apprenticeship or a job as a student, `rubric.BeforeStudies`, is one
  held before studying, from 17. One longer before stays a first job,
  since people also go back to study.
- An MBA says nothing, since people take it at any age. An "Ausbildung"
  at a vocational school, like a Berufsschule, is an apprenticeship.
- An age is guessed from what the search answered, which is not kept,
  and read again from the profile text when the rubric changes. Until 9
  December 2026 a reading again only made people older. Now, where the
  text shows the step the age came from, `rubric.Shown`, the text
  decides, so a better reading makes them younger too.

On that report, 17 of the 197 rejected for age get a new guess, and 3
of them are 40 or younger now, 38 to 40, so they are open again. The
guesses that were far too young stayed: a profile that lists only its
latest years, like a yoga teacher's 9 years, looks 31 for someone of
about 50, and nothing on it says more. Since 23 December 2026 such a
guess says "at least 31" (#208).

So since 9 December 2026 the language model says the age too, when it
judges, from everything on the profile: the About, the posts, a long
career or a senior role with no early years shown, grown children, and
the step the guess from the dated steps comes from when the profile
text lost it, see
[api.md](api.md#judging). Tim: "I myself also don't know the age of a
profile either [...] The estimation just has to be as good as possible
in an automated fashion." Once it judged, its age counts here and for
the age cut, and Younger says why as "The language model: " and its
words. Until it judged, the guess from the dated steps counts. An age or
a year of birth they state themselves beats both, `rubric.Stated`. So
does the guess where a dated step rules the model's age out,
`rubric.Latest`: nobody begins an apprenticeship before 15 or a Diplom
before 17, and it had put 6 of 134 people at 14 or younger at such a step
(#232). Whom the age cut is judged once under Rejected, so the model's
age can open them again.

Tim, 23 December 2026, on all "where the app may make a mistake
interpreting how old a potential podcast guest is" (#232). His report of
9 December 2026 holds 1034 people, and read against it the age now comes
from these, the better one first, `rubric.Likely`:

1. What they state for sure: a year of birth in the headline or the
   About, like "(*1981)" or "Jahrgang 1988", then an age in the headline,
   like "23 Jahre alt", "Gründerin (17)" or "52 | Keramikerin". It is as old
   as the year it was first read in, so it grows with them, and it stays
   when the headline drops it. A birth of a child, a parent, a firm or an
   idea does not count.
2. The end of school, 19 after the Abitur, 16 after a Realschule. A
   pupil's "job", like "Schüler", is their school, and jobs beside it are
   no first jobs. How old someone still at school is, with no end given,
   the app does not guess.
3. The start of studies, a training, an apprenticeship or a service after
   school, and jobs before it. Jobs begun after it say nothing more. A
   trade like "Elektroniker" counts from 2 years on, a job in health like
   "Physiotherapeutin" too, and a university with no degree named from 3.
   A course, or a training people take later in life, never counts.
   An English diploma is no Diplom (#209): of a high school or an
   International Baccalaureate it is a school, any other says nothing.
4. The first job, at 22. A "Wissenschaftliche Hilfskraft" is one, since
   most have a bachelor's by then. With no school, training or studies shown it is only
   how old they are at least, "First job shown from 2017, so at least 31".

An age in their own words elsewhere, like "Ich bin 33 Jahre alt", has no
date, so it only corrects a guess that it rules out, `rubric.Said`, and
is at least their age too. The years of jobs Exa sums count where no
school, training or studies is shown, or where they make someone 5 years
older than those, since then the profile leaves out what came first. Not
where the first job shown is a business of their own.

The search answers steps the profile text may lack, and only the one that
decided the age is kept, in its reason. Read again, `rubric.Likely` counts
that step as the kind it was. Of the 1034, 170 get another age: 47 an
older one, 123 a younger one. 9 more are over 40 and 4 no longer are. 331
say at least.

Of the steps of one kind the guess takes the one that makes them oldest.
A first job counts when there are two jobs or more. A profile often lists only its latest jobs, so the years of work
it states count too, from a start at 20: "Total Experience: 18 years"
as Exa's index sums the jobs, or what the About says, like "23 Jahre
war ich bei …", "mit 20 Jahren Erfahrung", "über 15 Jahre
Führungserfahrung", "Seit über 30 Jahren stehe ich …" or "seit 15
Jahren selbstständig". Not "mit 20 Jahren" alone, which is an age, not
"in 15 Jahren möchte ich", which is to come, not "vor
12 Jahren", which is when, not "ab 10 Jahren", which is the age of
others, and nothing under 10 years. A sentence about a team, a firm,
clients or children counts for nothing, like "Gemeinsam bringen wir über
40 Jahre Erfahrung mit", since a young founder of an old family firm is
still young. A page Tim pasted is read the same way, and a newer rubric
reads such an age again, so it can also get younger. Tim's report of 29 November 2026 had someone
23 years at one company before guessed at 25. `rubric.WorkedSince`
reads it, and rubric version 7 reads every profile again. Like Who they are, Younger takes away no more than the
other parts give, so the fit stays 0 or more.

Tim, 27 November 2026, from a report: people around 50 should not make
it to the top. With none from 40 on, a 53 year old stood ninth of the
302 people under All. Going on below none, the first person over 50
stands 48th there. Under New, where he saw it, a 54 year old falls from
first to 17th.

### 5. Like your picks

What the people Tim connected with have in common, against the people
he rejected. Each person is described by a few plain **traits**, all
read from what the file already holds:

- each rubric signal they show
- each search that found them
- their city, and how far away: under 20 km, 20 to 50 km, further
- their age: under 25, 25 to 29, 30 to 39, 40 or older, not known
- how lately active: a week, a month, three months, longer, and
  whether they write or only react
- the words of their headline and roles, like "Yogalehrerin" or
  "BJJ", in lower case, without short words
- how many follow them: under 500, 500 to 5000, more
- whether the profile has an About

Only people Tim decided on teach it, those he connected with and those
he rejected. Open people are his to-do, not a no, so they teach nothing.
For each trait the app counts how often Tim connected, rather than
rejected, people who have it, against how often he connected overall. A
trait twice as common among his connections counts for, one half as
common counts against. A trait fewer than 3 decided people have counts
nothing. Every count starts with 5 people's worth of doubt, so a trait
seen once or twice moves little. The 5 strongest traits of a person add
up to the part, from none to all of it. Until Tim has both connected
with and rejected someone, every person gets half.

**It grows with Tim's choices.** The part's share of the 100 points
starts at nothing and grows with the number of people Tim connected
with or rejected, towards at most 40:

| People decided | Like your picks | The fixed parts |
| --- | --- | --- |
| 0 | 0 | 100 |
| 20 | 20 | 80 |
| 60 | 30 | 70 |
| 180 | 36 | 64 |

The fixed parts shrink together and keep their order, so at 20 people
decided Who they are gives at most 32, Active lately 24, Near you 16
and Younger 8.

So the order is plain at first and leans on Tim's picks as they show
something. The cap keeps the four fixed parts above half, so a person
unlike anyone before still gets seen.

### How it reads on screen

A row in People shows the fit as a badge at its right end, in the accent
from 60, quieter from 40 and plain below, `rubric.LevelOf`. The
person shows it as one list under Fit, each part with its points and its
why. Who they are is whole there and the other parts are one line each,
so the most important things show at once. A click on Fit opens every
part, a second one folds them again (Tim, 22 December 2026). Opened, each
part has a line for each thing it read, for example:

- +21 Who they are
  - Works with people, "BJJ-Lehrerin, Probe Kampfsportschule"
  - Brings people together, "BJJ-Lehrerin, Probe Kampfsportschule"
  - Runs their own business, "Inhaberin, Probe Kampfsportschule"
- +22 Active lately
  - Posted on 18 November 2026
- +10 Near you
  - Bonn, about 24 km
- +8 Younger
  - Bachelor from 2019, so about 26
- +14 Like your picks: "BJJ", 4 of 6 such people you connected with

Who they are lists the rubric's signals with the passages that show
them, for and against, `rubric.PartOf`, Runs their own business too,
though it counts nothing. A signal against ends in ", against". The other
parts show their why. The name of a part is green with half its points or
more, red with less than a quarter, and plain between them or when an age
or a city is not known. Active lately is red without a post of their own
known, since it gives no points then. Who they are is red only below 0
until it is judged, and then green for worth asking, plain for maybe and
red for not for the podcast. Until 23 December 2026 a tick, a cross or a dash
stood before every line instead, which said the points again and shifted
the text (Tim, that day). Until 22
November 2026 the person showed Fit and Why as two lists, which said the
same twice (Tim, that day: "let's take the best pieces of everything
and put it together").

### Worked example

Tim has decided on 20 people, so Like your picks has 20 points and the
fixed parts 80. A BJJ teacher in Bonn, about 26, who posted 4 days ago,
with the signals Works with people and Athlete:

| Part | Value | Points |
| --- | --- | --- |
| Who they are | 2 of 3, of 32 | 21 |
| Active lately | 91 %, a post, of 24 | 22 |
| Near you | 65 %, of 16 | 10 |
| Younger | all, of 8 | 8 |
| Like your picks | 70 %, of 20 | 14 |
| **Fit** | | **75** |

A shop owner in Bielefeld, about 25, whose newest activity is a like 80
days ago, with no signals beyond owning the business and traits Tim's
picks rarely have, reaches about 15: 0 + 2 + 1 + 8 + 4.

## Rejected is Tim's no

Tim rejects a profile with Not this person on the person. Since #67 a
rejected person leaves All and Under 30 for a list of their own,
Rejected, and Undo brings them back. A profile search finds a person by
their own profile, so the profile cannot be someone else's, and in
practice a rejection is Tim saying no to the person.

So the fit learns from it, with no new mark and no reason to give.
Tim, 21 November 2026: he either connects or rejects, and everyone else
is still his to do. A reason is not needed, because the traits of the
people he rejected, set against those he connected with, show what they
have in common. Undo takes the no back.

A rejected profile keeps its signals, its score and its fit. Until 29
November 2026 the engine emptied them, so the people who said most about
a no showed nothing in the report. Tim, that day: rejected is "not a
good fit, so that we can learn from it".

## How the fit steers the searches

**The order of the due searches.** Searches that never ran still come
first, so each gets one try. After them, `RankSearches` takes the
searches that led to connections, the most first, and among the same,
the larger share of the people found, `RankSearches`. Then those whose
people Tim never connected with, those that found more people first.

**A search pauses itself**, since 6 December 2026, `store.Data.PauseWeak`.
It goes by the kind of person, like "Fitnessstudio Inhaber" of
"Fitnessstudio Inhaber Köln", over all its searches, each person once.
Once 10 of the people a kind's searches found are decided, connected or
rejected, by Tim or by judging, a kind whose share of connections is
under half the share of all searches pauses every search of it as a run
starts, and Searches says why on each row, like "Paused itself: 1 of 12
connected for Tanzschule Inhaberin, under half of your 31 %". Judging
rejects at once and Tim connects days later, so whoever is under New and
worth asking, or still to be judged, counts as if he connected with
them, for 4 weeks after they came in, `store.WaitsFor`: a kind pauses
only when it stays under half even then. Until 25
December 2026 a new kind could pause at 0 of 10 while 15 people worth
asking waited for him (#259). Tim resumes one with one click, and the
app leaves that kind to him from then on. So does a search he adds for that kind, by hand or in a round:
it runs, and the searches that paused stay paused. Undo after a run
takes back whom it found, not the pauses at its start, which Tim
resumes on their rows. Until 6 December only runs that found nobody new
paused a search, so in his report of 6 December the Physiotherapie eigene Praxis searches
had 40 people rejected and 4 connected before a round paused them by
hand. One search seldom reaches 10 decided, so the kind decides: no
single Fitnessstudio Inhaber search did, the kind had 32 and none
connected. On that report the rule of that day, which counted nobody
who waits, would have paused Fitnessstudio Inhaber, Life
Coach, Ernährungsberaterin, Physiotherapie eigene Praxis,
Kampfsportschule and Tanzschule Inhaberin. A version made before 6
December 2026 drops `paused_why` and `kept` when it saves, so a kind Tim
resumed there may pause itself again.

**Searches spread to more cities.** Built on 27 November 2026, before
the rest of this section, after Tim pressed Run and got "No search is
due": he wants more people whenever he asks. A run takes
`profile_searches_per_run` searches, and when fewer are due it fills the
room with new ones, `store.Spread`. Each is a kind of person from a
search that led to a connection, like "Gründer unter 30" of "Gründer
unter 30 Köln", in one of the 30 biggest cities of NRW it was never asked
in, the nearest to Where you are first, and none further than 50 km,
`store.SpreadKm`. The kinds go by their rate, connected out of
connected and rejected, each with 5 people's worth of the overall rate
as doubt, the best first, and take turns. A kind below the overall rate
is left alone. Until 6 December 2026 the kinds went by their
connections, the most first, so 33 of the 45 searches Spread made asked
the general founder kinds, at 25 %, against 47 % for the makers, and the
searches in Dortmund and Essen led to 10 and 11 %. A search that paused
itself counts as paused against its kind here too, so a weak kind stops
spreading. Once every good kind is asked in every city within 50 km, Run
says no search is due, until a round or Tim adds a kind. A kind with more searches paused than searches Tim
added still going, or with words of an exclusion, is left alone. Searches
says which search each was made from. Each costs one call to Exa against
the month's budget, like any search.

**New searches from Tim's picks.** After a run, the app makes up to 2
new searches from the headline words that count most for Like your
picks, said by at least 3 people Tim connected with. Each word goes
with the city near Where you are where most of those people live, like
"BJJ Trainer Bonn". A search that is already there is not made again,
nor one with a word from the exclusions. They show on Searches as
**Made from your picks**, with the trait that made them, and run first
in the next run, after those Tim added. At most 10 of them wait to run
at once. Tim pauses one with one click. Each costs one call to Exa
against the month's budget, like any search.

**Exclusions suggested, never added.** A headline word found on at
least 5 people Tim rejected, and on nobody he connected with,
shows as a suggestion beside the exclusions. Tim adds it with one click. The app
never adds one itself, because an exclusion hides people.

**Later, to try first.** Exa can find pages similar to a link. Whether
its index finds people like a person Tim connected with this way, with
`livecrawl` never and only LinkedIn profiles in the answer, is checked
on Tim's Mac before anything is built on it.

**Later, in words.** The local language model that writes drafts could
read the headlines of the people Tim connected with and those he
rejected, and say in a sentence what sets them apart, as a suggestion
for new searches and exclusions. It adds nothing to the counting, which
already finds those traits, and a draft already takes a while on the
Mac. It waits until the counting has been tried.

## Rounds with Claude

Tim, 29 November 2026, after mockups of both ways: "I'm okay doing the
rounds here in Claude with you." He did not want a pull request for each
round, and asked for a place in Settings to paste into "so that we can
also log over time what has been pasted and how did the algorithm get
modified".

Why not the app by itself. His report of 27 November held 367 people,
50 connected and 17 rejected. The kind of person a search asks for
mattered most: he connected with 11 of 41 found for "Gründerin direkt
nach dem Studium", and with none of 49 found for Fitnessstudio Inhaber
and Tanzschule Inhaberin. Like your picks, tried on his choices with each
person left out of their own count, kept 8 of his 30 connections from
searches in the top 20, as before. Counting cannot make up a new kind of
person to look for, and it learns side effects, like the people Tim
added by link, who mostly have no activity known.

**A round:**

1. Tim makes a report with People on and asks Claude, in the project at
   claude.ai, to tune the searches.
2. Claude reads `people.json`, says what the people he connected with
   have in common, asks where what he said and whom he connected with
   differ, and ends with a block:

   ```
   Speaker Trail round 2
   add search: Jungunternehmerin Köln
   pause: Fitnessstudio Inhaber
   reject: 285 286 302
   ```

3. Tim pastes it into **Rounds** in Settings and presses Apply, which
   shows once something is pasted. The whole round is in place at
   once, and a toast says what changed.
4. Rounds shows the newest three rounds, one line each, and **All
   rounds** opens every round in a sheet, so a long history never
   takes over Settings (Tim, 29 November 2026: simple, not a page of
   buttons). A round opens to what it changed and the text pasted. The
   newest one in place opens to **Take back**, which undoes it,
   also after a restart, since the file keeps what it changed. A search
   it added goes, unless a run found people with it, and then it is
   paused, and so do the searches Spread made from it in other cities.
   A search it paused runs again, unless Tim changed it since. Undo
   cannot bring a round back, so Take back asks first.
5. A report with People on takes the searches and the rounds along,
   `searches.json` and `rounds.json`, see `Store.ShareTuning`, so the
   next round builds on what is in place: the searches with what they
   found, the points now and the round numbers already used.
   It takes Tim's notes on each person along too, and the draft of the
   first message, names and links taken out. The notes say in his words
   why someone is not right, and hold the message he sent, so how it
   differs from the draft can tune the template and the language model.

Tim, 29 November 2026, on the first round written from the counts
alone: whom he connected with is biased, he looked for a first female
guest, and a search whose people he passed over is not a wrong search,
"I still am interested in owners of a dancing school." Not everyone who
runs a business is on LinkedIn either. So a round never pauses a kind
of person only because he connected with few of them. It reads his notes
first, and what they say he does not want, like marketing and social
media people, becomes an exclusion or a signal against.

The app takes a round whole or not at all, see `ReadRound` in
`internal/store/rounds.go` and [api.md](api.md#rounds). Claude read
profile texts anyone can write, so a line the app does not know refuses
the round, a search has only letters, digits, spaces and hyphens, never
names LinkedIn and ends in a city of NRW, and a round adds at most 10.
A round never adds an exclusion, since one word can hide almost
everyone. A search a round added counts as one Tim added, so its kind
keeps spreading, see `Spread`.

**Points.** The points of the fit live in the file, `Data.Points`, not
in the code, so a round changes them without a build. A line like
`points: Works with people 5` sets what a signal of Who they are gives,
for or against, and `points: Who they are 35` what a part gives at most,
by the name Why shows. Only the signals Who they are counts have points
of their own. After the round the four parts still add up to 100, each
gives more than the next, in the order Tim set, and a signal gives at
most what Who they are gives, or the round is refused whole, see
`rubric.Points`. The round keeps the points before and after, so Take
back puts them back, unless Tim set them back to the start since.

Rounds shows what each points line changed, like Works with people
13 → 5, and **Points** closes the card: the four parts and every signal
a round set. Once they moved, **Back to the start** puts them where they began, the numbers in the
table above, and Undo in the Edit menu takes that back.

**Rejecting many at once.** Tim, 1 December 2026, with almost 400
people: "How can we automate this, or how can we just remove the rather
weak profiles". Claude sorts the people of the report into groups by
what they do, Tim says which groups go, and the round names them by
their id in the report, `reject: 285 286 302`, over as many lines as it
takes. Each who is open is rejected, as Not this person would, so they
move to Rejected in People and teach the fit like any other no. Whom
Tim connected with, rejected or snoozed stays as it is. The round lists
whom it rejected by name, so Tim sees what the ids were. Take back opens
them again, unless Tim connected with one since or took a rejection
back himself.

**The place at connecting.** When Tim marks someone open as connected,
the app keeps their fit and their place among everyone open by fit
alone, at that moment, `Data.Connect`, whatever order New shows, and the report takes both along, so a round can
see whether the people he picks come from the top. Searches shows the
line of [How we know it works](#how-we-know-it-works).

## How we know it works

When Tim connects with someone, the app keeps their fit and their place
in the order of open people at that moment. Searches shows one line:
"Of your last 20 connections, 13 were in the top 20 by fit," see
`Data.TopByFit`. Someone added from a link was in no such order, nor
someone he snoozed, who waits under Snoozed, nor whom he connected with
before 29 November 2026, so they are not counted, and someone snoozed
takes no place above anyone else. The aim
from [search-strategy.md](search-strategy.md) stands: at least half. If
the line stays below that after 40 connections, the weights are
revisited with the counts per part.

## Where it lives

- The fixed parts are plain Go functions in the rubric,
  `internal/rubric/fit.go`, beside the signals they read, so no new part
  is needed. The distances are `place.Km`, from the centres of the
  cities the app knows, as GeoNames gives them. The store gives each
  person's facts and Where you are, `Data.Fitter`. The traits of Like
  your picks will sit beside them.
- The fit is worked out when a list is asked for, never kept, because it
  depends on today's date, Where you are and every choice Tim made. The
  traits of everyone are counted once per list. On a file of 5000
  people that is about 150,000 counts, a few milliseconds, to be
  measured in the pull request. Nothing slow happens inside
  `Store.Update`.
- New in the file: the setting Where you are, `home_city`, the points
  of the fit, `points`, the rounds, `rounds`, and each connected
  person's fit and place at connecting, `connected_fit` and
  `connected_place`. What the profile text says, the newest
  post of their own so far, is read from the text whenever it is set or
  the file is read, never kept beside it.
- No paid service, no request to LinkedIn. The one reading is the
  language model's verdict, made on the Mac, see
  [api.md](api.md#judging), kept on the person as `judgement`.
- The app's log never names a person or a word from their headline.

## Order of work

One pull request each, as in the issue's Progress list:

1. The fit from the four fixed parts, Where you are in Settings, People
   sorted by fit by default, the parts under Why.
2. Rounds with Claude in Settings, the points in the file, the fit and
   place at connecting, and the line on Searches (29 November 2026).
3. Later, if rounds show patterns that hold: Like your picks, searches
   made from Tim's picks, and exclusions suggested.

## Not part of this

- The fit orders, and from 5 December 2026 it also rejects: the app
  moves whom it puts at 15 or less to Rejected, once the language model
  judged them or when it cannot, see [api.md](api.md#judging). Not this
  person takes that back. The rules for who is kept stay as they are.
- Until 2 December 2026, a local language model reading each profile
  for fit, since doing it for every person found would make runs far
  longer than Tim wants to watch. Judging now runs after a run, not in
  it, about 4 seconds a person, as a draft reads a profile in Tim's log
  of 29 November 2026, and can be stopped.
