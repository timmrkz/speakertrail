// Package rubric says whether a person fits My First Memory, whose guests
// are people who work with people: face to face, running it themselves,
// used to talking about what matters to someone. See
// docs/search-strategy.md.
//
// It reads what is known about a person and finds signals for and against
// a fit, each with the passage that shows it. A claim without a passage
// does not count. The score is the number of signals for, less the number
// against, so every point has a reason Tim can read.
package rubric

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/timmrkz/speakertrail/internal/names"
)

// Version changes whenever the rubric does, its words or its labels, so
// everyone is scored again.
const Version = 11

// Where a passage comes from.
const (
	FromTitle     = "title"
	FromEventPage = "event page"
	FromEvent     = "event"
	FromImprint   = "imprint"
	FromLookup    = "lookup"
	FromPortfolio = "portfolio"
	FromAbout     = "about page"
	FromModel     = "model"
	FromPost      = "LinkedIn post"
	FromProfile   = "LinkedIn profile"
)

// QuietAfter is how long after their last post, comment or reaction a
// person no longer counts as active on LinkedIn.
const QuietAfter = 183 * 24 * time.Hour

// Def is one signal of the rubric.
type Def struct {
	Key   string
	For   bool
	Label string
	// Means says what the signal means, for the language model.
	Means string
	// pattern finds the signal in a text, unless finds what spoils it in
	// the same text, like "Product Owner" for an owner.
	pattern, unless *regexp.Regexp
}

// words matches whole words of expr, in any case. Go's \w knows only
// ASCII letters, so it stands for any letter or digit here, and
// "tanz\w*" finds "Tanzpädagoge" too.
func words(expr string) *regexp.Regexp {
	expr = strings.ReplaceAll(expr, `\w`, `[\pL\pN]`)
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:` + expr + `)(?:$|[^\pL\pN])`)
}

// Defs is the rubric, signals for first. The words cover German and
// English, the languages of pages in NRW.
var Defs = []Def{
	{Key: "young", For: true, Label: "Likely under 30",
		Means: "is probably younger than 30, by the years of their education and first jobs"},
	{Key: "works_with_people", For: true, Label: "Works with people",
		Means:   "coaches, teaches, trains, treats or counsels people face to face, or runs a gym, studio or academy where people train",
		pattern: words(`\w*coach(?:in|es|ing)?|mentor(?:in)?|\w*trainer(?:in)?|lehrer(?:in)?|teacher|dozent(?:in)?|instructor|übungsleiter(?:in)?|kursleiter(?:in)?|yoga\w*|pilates|physiotherapeut(?:in)?|ergotherapeut(?:in)?|ernährungsberater(?:in)?|heilpraktiker(?:in)?|hebamme|counsell?or|begleitet menschen|bjj|jiu[- ]?jitsu|kampfsport\w*|boxing|boxen|dojo|crossfit|gym|fitness\w*|tanzschule`),
		unless:  words(`agile coach|scrum|sales[- ]?trainer|vertriebstrainer`)},
	{Key: "owner_operator", For: true, Label: "Runs their own business",
		Means:   "owns and runs a small business, studio, gym or practice themselves, with a small team",
		pattern: words(`inhaber(?:in)?|unternehmensinhaber(?:in)?|owner|besitzer(?:in)?|einzelunternehmer(?:in)?|e\.\s?k\.|selbstständig\w*|selbständig\w*|freiberuflich\w*|freiberufler(?:in)?|freelance\w*|self[- ]employed|in eigener praxis|eigene[nrs]? (?:praxis|studio|schule|gym|laden|betrieb|café|cafe)|(?:co-?)?founder|(?:mit)?gründer(?:in|:in|\*in)?|co-?gründer(?:in)?|geschäftsführende[rn]? gesellschafter(?:in)?|gesellschafter(?:in)?|geschäftsführer(?:in)?|geschäftsführung`),
		unless:  words(`product owner|process owner|business owner at|(?:former|ex-?) (?:co-?)?founder|ex-(?:co-?)?founder|ehemalige[rn]? (?:mit)?gründer(?:in)?`)},
	// Tim, 1 December 2026: "I'm looking for people who bring people
	// together. And I'm looking for people who actually build real
	// products that you can touch, that you can wear, that you can
	// experience, that you can enjoy." Of the top 50 of his report by
	// fit, 6 did either, and nothing in the fit said so.
	{Key: "makes_things", For: true, Label: "Makes things",
		Means:   "makes something people can touch, wear, taste or play: food, drinks, fashion, jewellery, cosmetics, furniture, crafts, art, games or a physical product",
		pattern: words(`manufaktur\w*|(?:schokoladen|zigarren|keramik|seifen|kaffee|möbel|schmuck|leder|papier|glas|eis|wein|gin|kosmetik)manufaktur\w*|manufactur\w*|mode(?:label|marke|design\w*)|fashion\w*|streetwear|bekleidung\w*|apparel|sleepwear|footwear|sneaker\w*|schuh\w*|taschen|bags|schmuck\w*|jewel\w*|goldschmied\w*|keramik\w*|ceramics?|töpfer\w*|bildhauer\w*|sculpt\w*|künstler(?:in)?|artist|handwerk\w*|handmade|handgemacht\w*|möbel\w*|furniture|café|cafe|kaffee\w*|coffee|\w*rösterei|bäckerei|bakery|konditor\w*|patisserie|schokolade\w*|chocolat\w*|brauerei|brewery|craft beer|winemaker|winery|weingut|gastronom\w*|restaurant\w*|food[- ]?(?:truck|brand|startup|marke)|catering|snacks?|getränk\w*|drinks?|lebensmittel\w*|imker\w*|beekeep\w*|honig|kosmetik\w*|naturkosmetik|cosmetics?|skincare|hautpflege|seife\w*|soap|parfum\w*|perfume|hardware|3d[- ]?(?:druck|print)\w*|erfinder(?:in)?|inventor|equipment|sportprodukt\w*|sportartikel|sporting goods|produktdesign\w*|product design\w*|industriedesign\w*|industrial design\w*|spielzeug|toys?|brettspiel\w*|board ?games?|game developer|spieleentwickl\w*|vinyl|innenarchitekt\w*|interior design\w*|farm\w*|indoor farming|landwirt\w*|fliesen\w*|tischlerei|schreinerei|zimmerei`)},
	{Key: "brings_together", For: true, Label: "Brings people together",
		Means:   "runs a place, a community, a club, a school or events where people meet, like a dance school, a martial arts school, a festival or a coworking space",
		pattern: words(`communit(?:y|ies)|gemeinschaft|events?|eventkurator\w*|eventveranstalt\w*|teamevents?|veranstaltung\w*|festival\w*|meetups?|stammtisch|treffpunkt|begegnung\w*|coworking\w*|co-working|club|klub|tanzschule\w*|tanzstudio\w*|ballettschule\w*|ballet(?:t)?[- ]?studio\w*|kampfsportschule\w*|kampfkunstschule\w*|sportschule\w*|dojo|yogastudio\w*|yoga[- ]studio\w*|pilates[- ]?studio\w*|musikschule\w*|music school|tanz\w*|ballett\w*|salsa|martial arts|kampfkunst\w*|kampfsport\w*|selbstverteidigung|taekwondo|wing ?(?:chun|tzun)|judo|karate|budo\w*|bjj|jiu[- ]?jitsu|fußballschule\w*|football academy|academy of football|open[- ]air|schnitzeljagd|championship|combat series|fight night|fuckup night|bringt menschen zusammen|brings people together|menschen zusammen\w*|connecting (?:people|generations)|verbindet menschen|spaces? (?:for|in|where)|räume für|orte? für`),
		unless:  words(`community[- ]?manager(?:in)?|community member|mitglied|member|event[- ]?marketing`)},
	{Key: "bootstrapped", For: true, Label: "Built it from own means",
		Means:   "built the business from their own means, without investors",
		pattern: words(`bootstrapp\w*|ohne investor(?:en)?|ohne fremdkapital|eigenfinanziert|aus eigene[rn] (?:kraft|mitteln|tasche)|self[- ]funded|selbst finanziert`)},
	{Key: "runs_events", For: true, Label: "Runs their own events",
		Means:   "hosts or organises their own workshops, seminars, open mats, meetups, readings or retreats, not only speaks at them",
		pattern: words(`veranstalter(?:in)?|organisator(?:in)?|gastgeber(?:in)?|initiator(?:in)?|host of|organi[sz]er of|hosts (?:a|the|her|his|their)`)},
	{Key: "author", For: true, Label: "Author",
		Means:   "has written a book",
		pattern: words(`autor(?:in)?|author|buchautor(?:in)?|bestseller\w*|schriftsteller(?:in)?|(?:sein|ihr|his|her|new|neues|erstes|first) (?:\w+ )?(?:buch|book)`)},
	{Key: "athlete", For: true, Label: "Athlete",
		Means: "competes or competed in a sport, holds a belt or a title",
		// A master craftsman is a Meister too, so only a champion's title counts.
		pattern: words(`athlet(?:in)?|athlete|(?:leistungs|profi|spitzen|kampf)sportler(?:in)?|(?:welt|europa|landes|bundes)meister(?:in)?|deutsche[rn]? meister(?:in)?|meistertitel|olympi\w+|world champion|champion|black ?belt|schwarzgurt|schwarzer gurt|profiboxer(?:in)?|triathlet(?:in)?|ultraläufer(?:in)?|marathonläufer(?:in)?|nationalspieler(?:in)?|nationalmannschaft|bundesliga\w*`)},
	{Key: "career_switch", For: true, Label: "Switched careers towards people",
		Means:   "left another career to work with people",
		pattern: words(`quereinst\w*|career (?:change|switch)|changed careers|switched careers|neuorientierung|beruflich neu \w+|umgesattelt|sattelte um`)},
	{Key: "still_active", For: true, Label: "Still active",
		Means: "what they run shows recent signs of life"},
	{Key: "active_on_linkedin", For: true, Label: "Active on LinkedIn",
		Means: "posted, commented or reacted on LinkedIn in the last six months"},

	{Key: "funded", For: false, Label: "Raised money",
		Means:   "raised money from investors: funding rounds, Series A, backed by investors",
		pattern: words(`series [a-d]|seed[- ]?(?:runde|round|finanzierung|investment|investition)|finanzierungsrunde|funding round|raised|eingesammelt|venture capital|risikokapital|backed by|finanziert von|funded by|investment von`)},
	{Key: "corporate", For: false, Label: "Corporate title",
		Means:   "a corporate title like Head of, VP or Chief … Officer at a large company",
		pattern: words(`head of|vp|vice president|chief \w+ officer|director of|senior director|managing partner|bereichsleiter(?:in)?|abteilungsleiter(?:in)?|vorstand\w*|country manager|global \w+ lead`),
		// The managing director an imprint names runs the company.
		unless: words(`managing director`)},
	{Key: "large_company", For: false, Label: "Large company",
		Means:   "a large team, or a company without a person behind it",
		pattern: words(`konzern\w*|corporation|\d{3,}\s*(?:mitarbeiter\w*|mitarbeitende\w*|employees)|weltweit führend\w*`)},
	{Key: "enterprise", For: false, Label: "Sells to companies",
		Means:   "sells software or services to other companies",
		pattern: words(`b2b|saas|enterprise|software (?:für|for) (?:unternehmen|companies|enterprises|businesses)|lösungen für unternehmen|plattform für unternehmen|für den mittelstand`)},
	{Key: "therapist", For: false, Label: "Licensed therapist",
		Means:   "a licensed psychotherapist, who has strict rules about what they say in public. Coaches are not therapists",
		pattern: words(`psychotherapeut(?:in)?|psychotherapist|psychotherapie|psychologische[rn]? psychotherapeut(?:in)?|approbiert\w*`)},
	{Key: "backed", For: false, Label: "Backed by a startup programme",
		Means: "listed in the portfolio of an accelerator, incubator or startup programme"},
	{Key: "inactive", For: false, Label: "No longer active",
		Means: "what they run is being wound up or gone"},
	{Key: "quiet_on_linkedin", For: false, Label: "Quiet on LinkedIn",
		Means: "nothing on LinkedIn in the last six months"},
	{Key: "studies", For: false, Label: "Studies or in training",
		Means: "still studies, is in training or works as a student or intern, so does not yet live from what they run",
		// A coach for students is not one.
		pattern: words(`student(?:in)?|studierender|werkstudent(?:in)?|studiere|studying|im studium|studium (?:an|bei|in)|in ausbildung|trainee|praktikant(?:in)?|internship`),
		unless:  words(`(?:für|for|mit|with) (?:student|studierende)\w*`)},
	{Key: "employed", For: false, Label: "Employed elsewhere",
		Means: "holds a job at another organisation beside what they founded, so what they run does not pay the bills"},
	// Tim, 22 November 2026: "I'm not interested in AI platforms and
	// social media managers or social media anything." A creator whose
	// content many people follow can still be worth talking to, so both
	// only count against, and leave no one out.
	{Key: "social_media", For: false, Label: "Social media work",
		Means:   "manages social media, creates content or works as an influencer, for others or for themselves",
		pattern: words(`social[- ]media\w*|content[- ]?creator(?:in)?|content[- ]creation|ugc|ugc[- ]creator(?:in)?|influencer\w*|community[- ]manager(?:in)?|tiktok\w*|instagram[- ]?(?:manager|marketing|coach)\w*`)},
	{Key: "ai", For: false, Label: "Builds on AI",
		Means:   "builds or sells AI, a platform or a service around it",
		pattern: words(`ai|ki|künstliche[rn]? intelligenz|artificial intelligence|machine learning|gen ?ai|llms?|chatgpt`)},
	// Tim, 1 December 2026, on 400 people in his report: "a bunch of
	// personal trainers … social media influencer, consultant type of
	// things. This is all meaningless." Of the top 50 by fit, 30 coached,
	// trained or treated one person at a time, all of them carried by
	// Works with people. This takes the head start back.
	{Key: "coaching", For: false, Label: "Coaching or treatment",
		Means:   "coaches, trains or treats one person at a time: personal training, life or business coaching, nutrition advice, physiotherapy or healing",
		pattern: words(`personal[- ]?train\w*|personaltrain\w*|\w*coach(?:in|es|ing)?|ernährungsber\w*|ernährungstherap\w*|ernährungsexpert\w*|diätassist\w*|oecotropholog\w*|heilpraktiker\w*|physiotherap\w*|physio|osteopath\w*|massage\w*|lebensberat\w*|healer\w*|heiler(?:in)?|hypnose\w*|psychologische[rn]? bera\w*|systemische[rn]? bera\w*`)},
	{Key: "advisor", For: false, Label: "Consultant, agency or office",
		Means:   "works as a consultant, in an agency, a law or tax office, in sales or recruiting, or in politics, rather than with people face to face",
		pattern: words(`(?:unternehmens|management|strategie|it-?|steuer|finanz|vermögens|versicherungs|personal|immobilien|business-?|digital-?)berater(?:in)?|unternehmensberatung|consultant|consulting|beratungsunternehmen|agentur\w*|agency|kanzlei|rechtsanwält\w*|rechtsanwalt|anwält\w*|steuerberat\w*|wirtschaftsprüf\w*|recruit\w*|headhunt\w*|personalvermittl\w*|makler(?:in)?|vertrieb\w*|account executive|sales|politiker(?:in)?|landtag\w*|bundestag\w*|abgeordnete[rn]?|kandidat(?:in)?|bürgermeister(?:in)?|ratsmitglied|fraktion\w*`),
		unless:  words(`ernährungsberater(?:in)?|lebensberater(?:in)?|sales[- ]?trainer|vertriebstrainer`)},
}

var byKey = func() map[string]*Def {
	m := map[string]*Def{}
	for i := range Defs {
		m[Defs[i].Key] = &Defs[i]
	}
	return m
}()

// Lookup returns the signal's definition, or nil for an unknown key.
func Lookup(key string) *Def {
	return byKey[key]
}

// Signal is one reason for or against a fit.
type Signal struct {
	Key     string
	For     bool
	Passage string
	Where   string
}

// Appearance is one event a person is on stage at.
type Appearance struct {
	Role     string
	Event    string
	Evidence string
}

// Company is what a person founded or runs, as lookups saw it.
type Company struct {
	Name         string
	Activity     string
	ActivityNote string
	// Founders is how many people its imprint names.
	Founders int
	// Portfolio names the startup programme that lists it, if any.
	Portfolio string
	// Note is what a lookup noted, like "not a young company (AG)".
	Note string
}

// Post is the newest post on LinkedIn a person is known to have written.
type Post struct {
	Title     string
	Published time.Time
}

// Person is everything known about a person that the rubric reads.
type Person struct {
	Headline    string
	FitEvidence string
	Appearances []Appearance
	Companies   []Company
	// Found holds signals found on pages that are not kept, like an about
	// page, by the rules or by the language model, with where they come
	// from. Unknown keys and empty passages are left out.
	Found []Signal
	// LastPost is their newest known post on LinkedIn, if any. Without one
	// nothing is known about their writing, which is no signal either way.
	LastPost *Post
	// Name is the person's name, to tell a company named after them.
	Name string
	// CurrentRoles are the roles their confirmed LinkedIn profile says they
	// hold now, like "Inhaberin, Studio Beispiel · Yogalehrerin".
	CurrentRoles string
	// BornAbout is the year they were likely born, by their profile's
	// education and jobs, with the step that shows it, see BornAbout.
	// Zero when the profile does not say.
	BornAbout int
	AgeReason string
	// LastActive is the newest post, comment or reaction their profile
	// shows, zero when it shows none.
	LastActive time.Time
	// Now is when the person is scored, to tell how old the post is, and
	// how old they are.
	Now time.Time
}

type text struct{ where, s string }

// Signals finds the rubric's signals in what is known about a person, each
// once, with the first passage that shows it. Signals for come first, in
// the rubric's order.
func Signals(p Person) []Signal {
	var texts []text
	if p.Headline != "" {
		texts = append(texts, text{FromTitle, p.Headline})
	}
	imprint := strings.Contains(p.FitEvidence, ", by its imprint")
	if p.FitEvidence != "" {
		where := FromEventPage
		if imprint {
			where = FromImprint
		}
		texts = append(texts, text{where, p.FitEvidence})
	}
	for _, a := range p.Appearances {
		if a.Evidence != "" {
			texts = append(texts, text{FromEventPage, a.Evidence})
		}
	}
	roles := splitRoles(p.CurrentRoles)
	for _, r := range roles {
		texts = append(texts, text{FromProfile, r})
	}

	found := map[string]Signal{}
	add := func(key, passage, where string) {
		d := byKey[key]
		if d == nil || passage == "" || contact.MatchString(passage) {
			return
		}
		if _, ok := found[key]; !ok {
			found[key] = Signal{Key: key, For: d.For, Passage: passage, Where: where}
		}
	}
	for _, d := range Defs {
		if d.pattern == nil {
			continue
		}
		for _, t := range texts {
			if d.unless != nil && d.unless.MatchString(t.s) {
				continue
			}
			if loc := d.pattern.FindStringIndex(t.s); loc != nil {
				add(d.Key, passage(t.s, loc[0], loc[1]), t.where)
				break
			}
		}
	}

	// Hosting an event, as the page puts it, or as its structure says.
	for _, a := range p.Appearances {
		if (a.Role == "host" || a.Role == "moderator") && a.Evidence != "" {
			add("runs_events", passage(a.Evidence, 0, 0), FromEventPage)
		}
	}
	for _, a := range p.Appearances {
		if (a.Role == "host" || a.Role == "moderator") && a.Event != "" {
			add("runs_events", `Hosts "`+a.Event+`"`, FromEvent)
		}
	}

	for _, c := range p.Companies {
		// The imprint names one or two people who run the company.
		if imprint && c.Founders >= 1 && c.Founders <= 2 {
			add("owner_operator", p.FitEvidence, FromImprint)
		}
		// A startup programme's portfolio is built to grow with investors.
		if c.Portfolio != "" {
			add("backed", "In the portfolio of "+c.Portfolio, FromPortfolio)
		}
		switch c.Activity {
		case "active":
			add("still_active", c.Name+": "+c.ActivityNote, FromLookup)
		case "dissolved", "gone":
			add("inactive", c.Name+": "+c.ActivityNote, FromLookup)
		}
		if strings.Contains(c.Note, "(AG)") || strings.Contains(c.Note, "(SE)") {
			add("large_company", c.Name+": "+c.Note, FromLookup)
		}
	}

	// A company named after them is theirs, like "Coach, Erika Beispiel
	// Coaching".
	for _, r := range roles {
		if _, org, ok := strings.Cut(r, ", "); ok && namedAfter(org, p.Name) {
			add("owner_operator", r, FromProfile)
			break
		}
	}

	// A job at another organisation beside what they founded. Tim, 22
	// November 2026: "I would like to connect with people who are actually
	// doing this full time so that it pays the bills."
	if job, where := employedElsewhere(p.Headline, roles, p.Name); job != "" {
		add("employed", job, where)
	}

	// The years on their profile point to their age. It is a guess, and
	// says so, and an older person is not counted against. One that is only
	// how old they are at least does not make them young.
	if p.BornAbout > 0 && p.AgeReason != "" && !OnlyYounger(p.AgeReason) && p.Now.Year()-p.BornAbout < YoungUntil {
		add("young", agePassage(p.BornAbout, p.AgeReason, p.Now.Year()), FromProfile)
	}

	// A post or a profile's activity is dated, so it says for certain
	// whether they are active there now. The newer of the two counts.
	lp := p.LastPost
	if lp != nil && lp.Published.IsZero() {
		lp = nil
	}
	switch {
	case !p.LastActive.IsZero() && (lp == nil || p.LastActive.After(lp.Published)):
		key := "active_on_linkedin"
		if p.Now.Sub(p.LastActive) > QuietAfter {
			key = "quiet_on_linkedin"
		}
		add(key, "Last active on "+p.LastActive.Format("2 January 2006"), FromProfile)
	case lp != nil:
		key := "active_on_linkedin"
		if p.Now.Sub(lp.Published) > QuietAfter {
			key = "quiet_on_linkedin"
		}
		add(key, postPassage(*lp), FromPost)
	}

	for _, s := range p.Found {
		where := s.Where
		if where == "" {
			where = FromModel
		}
		add(s.Key, strings.TrimSpace(s.Passage), where)
	}

	var out []Signal
	for _, d := range Defs {
		if s, ok := found[d.Key]; ok {
			out = append(out, s)
		}
	}
	return out
}

// Score is the number of signals for, less the number against.
func Score(signals []Signal) int {
	n := 0
	for _, s := range signals {
		if s.For {
			n++
		} else {
			n--
		}
	}
	return n
}

// splitRoles splits the roles a profile says someone holds now.
func splitRoles(roles string) []string {
	var out []string
	for _, r := range strings.Split(roles, " · ") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}

// largeForm finds the legal form of a large company, which a family's
// name does not make theirs.
var largeForm = words(`ag|se|kgaa|group|gruppe|holding|konzern`)

// namedAfter tells whether a small company carries the person's family
// name, without the titles and degrees around it.
func namedAfter(org, name string) bool {
	if largeForm.MatchString(org) {
		return false
	}
	last := names.Family(name)
	if len([]rune(last)) < 3 {
		return false
	}
	return hasWord(org, last)
}

// hasWord tells whether s holds w as a word of its own, in any case, the
// same as words(w) would but without making a pattern for every role.
func hasWord(s, w string) bool {
	s, w = strings.ToLower(s), strings.ToLower(w)
	wordy := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(w)
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if (start == 0 || !wordy(before)) && (end == len(s) || !wordy(after)) {
			return true
		}
		i = start + 1
	}
}

// postPassage dates a post and quotes its first line. A line with
// something like a phone number is left out, so the date still counts.
func postPassage(lp Post) string {
	out := "Last post on " + lp.Published.Format("2 January 2006")
	title := strings.TrimSpace(lp.Title)
	if title == "" || contact.MatchString(title) {
		return out
	}
	if r := []rune(title); len(r) > maxPassage-len(out)-4 {
		title = strings.TrimSpace(string(r[:maxPassage-len(out)-5])) + "…"
	}
	return out + ": “" + title + "”"
}

// contact finds an email address or a phone number. A passage with one is
// never kept, because contact details are never stored. A bare "@", like
// "Founder @ Studio Beispiel", is no address.
var contact = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+|\+?\d[\d /().-]{6,}\d`)

// firstPerson finds a page speaking as "ich", like a sole trader's.
var firstPerson = words(`ich|mich|mir|mein\w*|i|my|me`)

// About finds the rubric's signals on a website's about page for one of
// the people its imprint names: in the sentences that name them, and when
// they run it alone, in those that speak as "ich" too, which also says
// they run it themselves. It reads what the page says, not what the rubric
// already knows, and each signal comes once.
func About(text, name string, alone bool) []Signal {
	var parts []string
	for _, w := range strings.Fields(name) {
		if len([]rune(w)) > 2 {
			parts = append(parts, regexp.QuoteMeta(w))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	named := words(strings.Join(parts, "|"))
	var texts []string
	for _, s := range sentences(text) {
		if contact.MatchString(s) {
			continue
		}
		if named.MatchString(s) || alone && firstPerson.MatchString(s) {
			texts = append(texts, s)
		}
	}
	var out []Signal
	have := map[string]bool{}
	for _, d := range Defs {
		if d.pattern == nil {
			continue
		}
		for _, t := range texts {
			if d.unless != nil && d.unless.MatchString(t) {
				continue
			}
			if loc := d.pattern.FindStringIndex(t); loc != nil {
				out = append(out, Signal{Key: d.Key, For: d.For, Passage: passage(t, loc[0], loc[1]), Where: FromAbout})
				have[d.Key] = true
				break
			}
		}
	}
	if alone && !have["owner_operator"] {
		for _, t := range texts {
			// A heading like "Über mich" is not the page speaking.
			if len(strings.Fields(t)) < 4 {
				continue
			}
			if loc := firstPerson.FindStringIndex(t); loc != nil {
				out = append(out, Signal{Key: "owner_operator", For: true, Passage: passage(t, loc[0], loc[1]), Where: FromAbout})
				break
			}
		}
	}
	return out
}

// sentences splits a page's text into sentences and lines.
func sentences(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		start := 0
		for i := 0; i < len(line); i++ {
			if (line[i] == '.' || line[i] == '!' || line[i] == '?') && (i+1 == len(line) || line[i+1] == ' ') {
				if s := strings.TrimSpace(line[start : i+1]); s != "" {
					out = append(out, s)
				}
				start = i + 1
			}
		}
		if s := strings.TrimSpace(line[start:]); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// maxPassage is how long a passage may be, in characters.
const maxPassage = 160

// passage quotes the sentence of s around the match from i to j, and cuts
// a long one around the match. It stays a quote from s, with an ellipsis
// where it was cut.
func passage(s string, i, j int) string {
	start := 0
	for k := i - 1; k > 0; k-- {
		if (s[k-1] == '.' || s[k-1] == '!' || s[k-1] == '?' || s[k-1] == '\n') && unicode.IsSpace(rune(s[k])) {
			start = k
			break
		}
	}
	end := len(s)
	for k := j; k < len(s)-1; k++ {
		if (s[k] == '.' || s[k] == '!' || s[k] == '?' || s[k] == '\n') && unicode.IsSpace(rune(s[k+1])) {
			end = k + 1
			break
		}
	}
	out := strings.TrimSpace(s[start:end])
	if len([]rune(out)) <= maxPassage {
		return out
	}
	// Cut to about 70 characters on either side of the match, at spaces.
	from, to := max(i-70, start), min(j+70, end)
	for from > start && s[from-1] != ' ' {
		from--
	}
	for to < end && s[to] != ' ' {
		to++
	}
	cut := strings.TrimSpace(s[from:to])
	if from > start {
		cut = "…" + cut
	}
	if to < end {
		cut += "…"
	}
	return cut
}

// ruledOut are the signals that leave a person out as a guest, whatever
// else they show.
var ruledOut = []string{"advisor", "corporate", "large_company", "therapist", "inactive"}

// Guest tells whether a person's signals show someone who runs their own
// business and nothing that rules them out. When not, it says why.
func Guest(signals []Signal) (ok bool, why string) {
	owner := false
	for _, s := range signals {
		if s.Key == "owner_operator" {
			owner = true
		}
		for _, k := range ruledOut {
			if s.Key == k {
				return false, byKey[k].Label
			}
		}
	}
	if !owner {
		return false, "Does not run their own business"
	}
	return true, ""
}
