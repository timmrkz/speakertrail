package rubric_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Every step and place here is invented.
func TestBornAbout(t *testing.T) {
	for _, c := range []struct {
		name   string
		steps  []rubric.Step
		year   int
		reason string
	}{
		{"nothing known", nil, 0, ""},
		{"a bachelor's start", []rubric.Step{{Education: true, Title: "Bachelor of Science, Sportwissenschaft", From: 2018, To: 2021}}, 1999, "Bachelor from 2018"},
		{"a master's end without a start", []rubric.Step{{Education: true, Title: "M.Sc. Psychologie", To: 2024}}, 1999, "Master until 2024"},
		{"the Abitur", []rubric.Step{{Education: true, Title: "Abitur", Org: "Beispiel-Gymnasium", From: 2010, To: 2018}}, 1999, "School until 2018"},
		{"a late degree does not make someone younger", []rubric.Step{
			{Education: true, Title: "Bachelor of Arts", From: 2021, To: 2024},
			{Title: "Inhaberin", Org: "Studio Beispiel", From: 2015},
			{Title: "Verkäuferin", Org: "Muster Mode", From: 2008, To: 2015},
		}, 1986, "First job from 2008"},
		{"one job held now is no first job", []rubric.Step{{Title: "Founder", Org: "Probe Labs", From: 2023}}, 0, ""},
		{"a student job counts younger", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2023},
			{Title: "Werkstudent Marketing", Org: "Beispiel AG", From: 2019, To: 2022},
		}, 2000, "Student job from 2019"},
		{"an international job is not an internship", []rubric.Step{
			{Title: "International Sales Manager", Org: "Beispiel AG", From: 2015},
			{Title: "Sales Manager", Org: "Muster GmbH", From: 2012, To: 2015},
		}, 1990, "First job shown from 2012"},
		{"a course says nothing", []rubric.Step{{Education: true, Title: "Ausbildung zur Yogalehrerin", From: 2022, To: 2023}}, 0, ""},
		// A Diplom is a first degree, begun at about 20, as a Magister or
		// a Staatsexamen is, not after one like a master's.
		{"a Diplom-Kauffrau studied", []rubric.Step{{Education: true, Title: "Diplom-Kauffrau", From: 2002, To: 2008}}, 1982, "Diplom from 2002"},
		{"a Magister for teaching", []rubric.Step{{Education: true, Title: "Magister, Lehramt", Org: "Universität Beispiel", From: 2002, To: 2008}}, 1982, "Diplom from 2002"},
		{"a Diplom with its end alone", []rubric.Step{{Education: true, Title: "Dipl.-Ing. Maschinenbau", To: 2009}}, 1984, "Diplom until 2009"},
		{"a Staatsexamen", []rubric.Step{{Education: true, Title: "Erstes Staatsexamen, Rechtswissenschaft", From: 2004, To: 2009}}, 1984, "Diplom from 2004"},
		{"a master's still begins at 23", []rubric.Step{{Education: true, Title: "Master of Arts, Design", From: 2001, To: 2003}}, 1978, "Master from 2001"},
		{"a Kommunikationswirtin trained after school", []rubric.Step{{Education: true, Title: "Kommunikationswirtin Internationales Marketing", Org: "Muster Akademie", From: 1999, To: 2002}}, 1980, "Bachelor from 1999"},
		{"a Meisterin", []rubric.Step{{Education: true, Title: "Friseurmeisterin", From: 2012, To: 2013}}, 1990, "Meister from 2012"},
		{"a merchant's apprenticeship in English", []rubric.Step{{Education: true, Title: "Trade Expert, Professional Merchant", Org: "Muster Kolleg", From: 1991, To: 1994}}, 1974, "Apprenticeship from 1991"},
		// A business of their own as the first job, with no school or
		// degree before it, began at 25 rather than 22: few start one at
		// 20, and whoever did shows a school or a student job beside it.
		{"an own studio first", []rubric.Step{
			{Title: "Inhaberin", Org: "Pilates Studio Beispiel", From: 2013},
			{Title: "Trainerin", Org: "Muster Fitness", From: 2016, To: 2018},
		}, 1988, "Own business shown from 2013"},
		{"an own studio first, with its degree", []rubric.Step{
			{Title: "Inhaberin", Org: "Pilates Studio Beispiel", From: 2013},
			{Title: "Trainerin", Org: "Muster Fitness", From: 2016, To: 2018},
			{Education: true, Title: "Bachelor of Arts, Sport", From: 2010, To: 2013},
		}, 1991, "Bachelor from 2010"},
		{"a student job before the own business", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2023},
			{Title: "Werkstudent", Org: "Muster AG", From: 2021, To: 2023},
		}, 2002, "Student job from 2021"},
		{"a job first, then the own business", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Keramik", From: 2020},
			{Title: "Verkäuferin", Org: "Muster Mode", From: 2015, To: 2020},
		}, 1993, "First job shown from 2015"},
		// Training and studies listed as a job began younger than a first
		// job at 22. Tim's report of 9 December 2026 had a cook guessed
		// at 41 from his "Ausbildung zum Koch".
		{"an apprenticeship listed as a job", []rubric.Step{
			{Title: "Küchenchef", Org: "Probe Bistro", From: 2014},
			{Title: "Ausbildung zum Koch", Org: "Muster Hotel", From: 2006, To: 2009},
		}, 1989, "Apprenticeship from 2006"},
		{"a yoga teacher's training listed as a job stays a job", []rubric.Step{
			{Title: "Inhaberin", Org: "Probe Yoga", From: 2021},
			{Title: "Ausbildung zur Yogalehrerin", Org: "Muster Yoga", From: 2019, To: 2020},
		}, 1997, "First job shown from 2019"},
		{"studies listed as a job", []rubric.Step{
			{Title: "Inhaber", Org: "Probe Design", From: 1999},
			{Title: "Studium", Org: "Universität Beispiel", From: 1990, To: 1997},
		}, 1971, "Student job from 1990"},
		{"a job shortly before a first degree", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Fotografie", From: 2019},
			{Title: "Buchbinderin", Org: "Muster Druck", From: 2009, To: 2012},
			{Education: true, Title: "Bachelor of Arts, Fotografie", From: 2012, To: 2015},
		}, 1992, "Job before studying from 2009"},
		{"a job shortly before a job as a student", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2016},
			{Title: "Werkstudent", Org: "Muster AG", From: 2012, To: 2015},
			{Title: "Verkäufer", Org: "Muster Markt", From: 2009, To: 2012},
		}, 1992, "Job before studying from 2009"},
		{"an internship later in life is no studying", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Keramik", From: 2022},
			{Title: "Praktikum", Org: "Muster Werkstatt", From: 2021, To: 2021},
			{Title: "Bürokauffrau", Org: "Muster GmbH", From: 2018, To: 2021},
		}, 1996, "First job from 2018"},
		{"a PhD student is no student of 19", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2022},
			{Title: "PhD Student", Org: "Universität Beispiel", From: 2017, To: 2022},
			{Title: "Ingenieur", Org: "Muster AG", From: 2014, To: 2017},
		}, 1992, "First job shown from 2014"},
		{"a head of training is no apprentice", []rubric.Step{
			{Title: "Inhaber", Org: "Probe Werkstatt", From: 2020},
			{Title: "Ausbildungsleiter", Org: "Muster AG", From: 2010, To: 2020},
		}, 1988, "First job shown from 2010"},
		{"a Fachabitur at a Berufskolleg is no apprenticeship", []rubric.Step{
			{Education: true, Title: "Fachhochschulreife", Org: "Berufskolleg Beispielstadt", From: 2012, To: 2014},
		}, 1995, "School until 2014"},
		{"an MBA says nothing", []rubric.Step{
			{Education: true, Title: "Master of Business Administration (MBA)", From: 2004, To: 2007},
			{Education: true, Title: "Bachelor of Arts, Produktdesign", From: 2009, To: 2012},
		}, 1990, "Bachelor from 2009"},
		{"an Ausbildung at a vocational school", []rubric.Step{
			{Education: true, Title: "Ausbildung Zahnarzthelferin", Org: "Berufsschule Beispielstadt", From: 1987, To: 1990},
		}, 1970, "Apprenticeship from 1987"},
		{"a degree without years says nothing of the start", []rubric.Step{
			{Title: "Selbstständig", Org: "Probe Design", From: 2010},
			{Title: "Designerin", Org: "Muster Studio", From: 2012, To: 2014},
			{Education: true, Title: "Kurs Modedesign"},
		}, 1985, "Own business shown from 2010"},
		// #232, from Tim's report of 9 December 2026. A pupil's "job" is
		// their school, and theirs beside it are no first jobs.
		{"a pupil's school ended, listed as a job", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Keramik", From: 2024},
			{Title: "Schülerin", Org: "Beispiel-Gymnasium", From: 2015, To: 2023},
		}, 2004, "School until 2023"},
		{"someone still at school, with jobs beside it", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2025},
			{Title: "Aushilfe", Org: "Muster Markt", From: 2024, To: 2025},
			{Title: "Schüler", Org: "Beispiel-Gymnasium", From: 2020},
		}, 0, ""},
		{"a founder still at school", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2024},
			{Title: "Verkäufer", Org: "Muster Markt", From: 2023, To: 2024},
			{Education: true, Title: "Abitur", Org: "Beispiel-Gymnasium", From: 2021, To: 2029},
		}, 2010, "School until 2029"},
		{"an Abitur made up for later in life", []rubric.Step{
			{Title: "Inhaber", Org: "Probe Möbel", From: 2005},
			{Title: "Verkäufer", Org: "Muster Möbel", From: 1998, To: 2005},
			{Education: true, Title: "Abitur", Org: "Abendgymnasium Beispielstadt", To: 2012},
		}, 1976, "First job from 1998"},
		{"service after school", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Tanz", From: 2020},
			{Title: "Freiwilliges Soziales Jahr", Org: "Muster Klinik", From: 2014, To: 2015},
		}, 1995, "Voluntary service from 2014"},
		{"military service as an education", []rubric.Step{
			{Education: true, Title: "Freiwilliger Wehrdienst", From: 2016, To: 2017},
		}, 1997, "Voluntary service from 2016"},
		{"a training in health", []rubric.Step{{Education: true, Title: "Logopädin", From: 1991, To: 1994}}, 1972, "Training from 1991"},
		{"a later training in health", []rubric.Step{{Education: true, Title: "Weiterbildung Physiotherapie", From: 2011, To: 2014}}, 0, ""},
		{"a master of business administration in health", []rubric.Step{{Education: true, Title: "MBA Krankenpflege", From: 2011, To: 2014}}, 0, ""},
		{"a counsellor's training later in life", []rubric.Step{
			{Title: "Inhaberin", Org: "Probe Praxis", From: 2015},
			{Title: "Verkäuferin", Org: "Muster Mode", From: 2008, To: 2015},
			{Education: true, Title: "Ausbildung Systemische Beraterin", Org: "Muster Institut", From: 2012, To: 2014},
		}, 1986, "First job shown from 2008"},
		{"a nutrition counsellor's training later in life", []rubric.Step{
			{Title: "Verkäuferin", Org: "Muster Mode", From: 2012, To: 2016},
			{Title: "Inhaberin", Org: "Probe Praxis", From: 2018},
			{Education: true, Title: "Ausbildung Ernährungsberaterin", Org: "Muster Institut", From: 2015, To: 2017},
		}, 1990, "First job shown from 2012"},
		{"an international school", []rubric.Step{{Education: true, Org: "International School of Beispielstadt", From: 2010, To: 2022}}, 2003, "School until 2022"},
		{"a trade", []rubric.Step{{Education: true, Title: "Elektronikerin", Org: "Muster Werke", From: 2006, To: 2009}}, 1989, "Apprenticeship from 2006"},
		{"a journeywoman", []rubric.Step{{Education: true, Title: "Goldschmiedegesellin", From: 2010, To: 2013}}, 1993, "Apprenticeship from 2010"},
		{"a trade in hotels", []rubric.Step{{Education: true, Title: "Hotelfachfrau", From: 2009, To: 2012}}, 1992, "Apprenticeship from 2009"},
		{"a course with a certificate says nothing", []rubric.Step{{Education: true, Title: "Social Media Manager mit IHK-Zertifikat", Org: "Muster Akademie", From: 2020, To: 2021}}, 0, ""},
		{"a yoga teacher's long training says nothing", []rubric.Step{{Education: true, Title: "Ausbildung zur Yogalehrerin", Org: "Probe Yoga", From: 2015, To: 2018}}, 0, ""},
		{"a university with no degree named", []rubric.Step{{Education: true, Title: "Rechtswissenschaft", Org: "Universität Beispiel", From: 2003, To: 2009}}, 1984, "Studies from 2003"},
		{"psychology is no later training", []rubric.Step{{Education: true, Title: "Psychologie", Org: "Universität Beispiel", From: 2004, To: 2010}}, 1985, "Studies from 2004"},
		{"a later training in psychology", []rubric.Step{{Education: true, Title: "Ausbildung in Positiver Psychologie", Org: "Beispiel Institut", From: 2015, To: 2018}}, 0, ""},
		{"two years at a university are no first studies", []rubric.Step{{Education: true, Title: "Innenarchitektur", Org: "Universität Beispiel", From: 2014, To: 2016}}, 0, ""},
		{"what someone studies to teach is no school", []rubric.Step{{Education: true, Title: "Lehramt Gymnasium", Org: "Universität Beispiel", From: 2009, To: 2014}}, 1990, "Studies from 2009"},
		{"a school with no degree named", []rubric.Step{{Education: true, Org: "Schule am Beispielpark", From: 2004, To: 2013}}, 1994, "School until 2013"},
		{"two years at a school say nothing", []rubric.Step{{Education: true, Org: "Schule am Beispielpark", From: 2011, To: 2013}}, 0, ""},
		{"a business school is no school", []rubric.Step{{Education: true, Org: "Beispiel Business School", From: 2015, To: 2020}}, 0, ""},
		{"a school of design is no school", []rubric.Step{{Education: true, Org: "Beispiel School of Design", From: 2010, To: 2015}}, 0, ""},
		{"a school of architecture is no school", []rubric.Step{{Education: true, Org: "Beispiel School of Architecture", From: 2012, To: 2017}}, 0, ""},
		{"an international school of management is no school", []rubric.Step{{Education: true, Org: "International School of Management", From: 2012, To: 2017}}, 0, ""},
		{"a school for acting is no school", []rubric.Step{{Education: true, Org: "Schule für Schauspiel", From: 2010, To: 2015}}, 0, ""},
		{"a later training by the school's name", []rubric.Step{{Education: true, Org: "Yoga Schule Beispielstadt", From: 2010, To: 2016}}, 0, ""},
		{"a long evening school later in life", []rubric.Step{
			{Title: "Inhaber", Org: "Probe Möbel", From: 2012},
			{Title: "Verkäufer", Org: "Muster Möbel", From: 2003, To: 2012},
			{Education: true, Title: "Abitur", Org: "Abendgymnasium Beispielstadt", From: 2010, To: 2015},
		}, 1981, "First job from 2003"},
		{"a counsellor of customers is an apprentice", []rubric.Step{
			{Title: "Inhaberin", Org: "Probe Studio", From: 2015},
			{Title: "Ausbildung zur Kundenberaterin", Org: "Muster Bank", From: 2008, To: 2011},
		}, 1991, "Apprenticeship from 2008"},
		{"a school for a job is no school", []rubric.Step{{Education: true, Org: "Heilpraktiker-Schule Beispielstadt", From: 2018, To: 2020}}, 0, ""},
		{"a coach of pupils is no pupil", []rubric.Step{
			{Title: "Lerncoach für Schüler", Org: "Probe Lernen", From: 2014},
			{Title: "Verkäuferin", Org: "Muster Mode", From: 2009, To: 2014},
			{Title: "Schüler-Nachhilfe", Org: "Probe Lernen", From: 2012},
		}, 1987, "First job shown from 2009"},
		{"a research assistant with a degree", []rubric.Step{
			{Title: "Gründerin", Org: "Probe Labs", From: 2022},
			{Title: "Wissenschaftliche Hilfskraft", Org: "Universität Beispiel", From: 2019, To: 2022},
		}, 1997, "First job shown from 2019"},
		{"a certificate of a university says nothing", []rubric.Step{{Education: true, Title: "Zertifikat Marketing", Org: "Fernhochschule Beispiel", From: 2018, To: 2022}}, 0, ""},
		{"an evening school is no university", []rubric.Step{{Education: true, Title: "Töpfern", Org: "Volkshochschule Beispielstadt", From: 2010, To: 2015}}, 0, ""},
		{"a bachelor with a slip", []rubric.Step{{Education: true, Title: "Bachlor of Arts", From: 2015, To: 2018}}, 1996, "Bachelor from 2015"},
		{"a Realschule ends at 16", []rubric.Step{{Education: true, Title: "Realschulabschluss", Org: "Realschule Beispielstadt", From: 1998, To: 2004}}, 1988, "School until 2004"},
		// A diploma in English is no German Diplom (#209).
		{"a high school diploma", []rubric.Step{{Education: true, Title: "High School Diploma", Org: "Example High", From: 2005, To: 2009}}, 1990, "School until 2009"},
		{"an IB diploma", []rubric.Step{{Education: true, Title: "International Baccalaureate Diploma", From: 2014, To: 2016}}, 1997, "School until 2016"},
		{"any other diploma", []rubric.Step{{Education: true, Title: "Diploma in Digital Marketing", Org: "Muster Institute", From: 2016, To: 2017}}, 0, ""},
		{"a Diplom", []rubric.Step{{Education: true, Title: "Diplom-Kauffrau", From: 2002, To: 2008}}, 1982, "Diplom from 2002"},
		// Jobs begun after they began to study are no first jobs.
		{"a founder while studying", []rubric.Step{
			{Title: "Gründer", Org: "Probe Labs", From: 2023},
			{Title: "Verkäufer", Org: "Muster Markt", From: 2023, To: 2024},
			{Education: true, Title: "Bachelor of Science", From: 2022, To: 2025},
		}, 2003, "Bachelor from 2022"},
	} {
		t.Run(c.name, func(t *testing.T) {
			year, reason := rubric.BornAbout(c.steps)
			if year != c.year || reason != c.reason {
				t.Errorf("born about %d (%q), want %d (%q)", year, reason, c.year, c.reason)
			}
		})
	}
}

// Likely under 30 is a signal for, with the years that show it. Older is
// not counted against.
func TestYoung(t *testing.T) {
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	s := rubric.Signals(rubric.Person{BornAbout: 1999, AgeReason: "Bachelor from 2018", Now: now})
	if len(s) != 1 || s[0].Key != "young" || !s[0].For || s[0].Passage != "Bachelor from 2018, so about 27" || s[0].Where != "LinkedIn profile" {
		t.Errorf("signals %+v", s)
	}
	if s := rubric.Signals(rubric.Person{BornAbout: 1996, AgeReason: "First job from 2018", Now: now}); len(s) != 0 {
		t.Errorf("about 30: %+v", s)
	}
	// At least 25 may as well be 50 (#208).
	if s := rubric.Signals(rubric.Person{BornAbout: 2001, AgeReason: "First job shown from 2023", Now: now}); len(s) != 0 {
		t.Errorf("at least 25: %+v", s)
	}
}

// A company carries someone's family name whatever stands around it, a
// title before or a degree after.
func TestNamedAfterThemWithTitles(t *testing.T) {
	for _, name := range []string{"Dr. Erika Beispiel", "Erika Beispiel, MBA", "Erika Beispiel M.Sc.", "Dr. Beispiel"} {
		var got []string
		for _, s := range rubric.Signals(rubric.Person{Name: name, CurrentRoles: "Systemischer Coach, Beispiel Coaching"}) {
			got = append(got, s.Key)
		}
		if !slices.Contains(got, "owner_operator") {
			t.Errorf("%q at Beispiel Coaching: %v", name, got)
		}
	}
}

// The roles a profile says someone holds now show whether they run their
// own business. All invented.
func TestCurrentRoles(t *testing.T) {
	for _, c := range []struct {
		name, roles, want string
	}{
		{"an owner", "Inhaberin, Studio Beispiel", "+owner_operator: Inhaberin, Studio Beispiel"},
		{"a founder", "Gründerin, Probe Labs", "+owner_operator: Gründerin, Probe Labs"},
		{"a company named after her", "Systemischer Coach, Erika Beispiel Coaching", "+works_with_people: Systemischer Coach, Erika Beispiel Coaching | +owner_operator: Systemischer Coach, Erika Beispiel Coaching | -coaching: Systemischer Coach, Erika Beispiel Coaching"},
		{"a freelancer", "Freelance Designerin", "+owner_operator: Freelance Designerin"},
		{"a corporate title, at a company that shares her name", "Head of Marketing, Beispiel AG", "-corporate: Head of Marketing, Beispiel AG"},
		{"a product owner", "Product Owner, Muster GmbH", ""},
		{"the second of two roles", "Teamleiterin, Muster GmbH · Mitgründerin, Probe Yoga", "+works_with_people: Mitgründerin, Probe Yoga | +owner_operator: Mitgründerin, Probe Yoga | -employed: Teamleiterin, Muster GmbH"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range rubric.Signals(rubric.Person{Name: "Erika Beispiel", CurrentRoles: c.roles}) {
				sign := "+"
				if !s.For {
					sign = "-"
				}
				if s.Where != "LinkedIn profile" {
					t.Errorf("%s found in %q", s.Key, s.Where)
				}
				got = append(got, sign+s.Key+": "+s.Passage)
			}
			if g := strings.Join(got, " | "); g != c.want {
				t.Errorf("signals %q, want %q", g, c.want)
			}
		})
	}
}

// A guest runs their own business, and nothing rules them out. All
// invented.
func TestGuest(t *testing.T) {
	for _, c := range []struct {
		name, headline, roles string
		ok                    bool
		why                   string
	}{
		{"a trainer on her own", "Personal Trainerin", "Personal Trainerin, Selbstständig", true, ""},
		{"a founder, with an @", "Gründerin @ Studio Beispiel", "Founder & Managing Director, Studio Beispiel", true, ""},
		{"the managing partner of his gym", "", "Geschäftsführender Gesellschafter, Probe Gym GmbH", true, ""},
		{"a management consultant who founded his firm", "Management Consultant | Strategy", "Founder, Beispiel Consulting", false, "Consultant, agency or office"},
		{"an Unternehmensberater", "Unternehmensberater und Gründer", "Inhaber, Muster Beratung", false, "Consultant, agency or office"},
		{"a candidate for parliament", "Landtagskandidat Köln", "Gründer, Probe Events", false, "Consultant, agency or office"},
		{"a psychological counsellor is no consultant", "Psychologische Beraterin und Coach", "Inhaberin, Praxis Beispiel", true, ""},
		{"a nutrition coach is no consultant", "Ernährungsberaterin", "Selbstständige Ernährungsberaterin", true, ""},
		{"a trainer employed by a club", "Athletiktrainer", "Athletiktrainer, Probe Sportverein", false, "Does not run their own business"},
		{"a head of marketing", "Head of Marketing", "Gründerin, Nebenprojekt Beispiel", false, "Corporate title"},
		{"a former founder", "Former founder & software engineer", "Software Engineer, Probe Labs", false, "Does not run their own business"},
		{"an ehemaliger Gründer", "Ehemaliger Gründer, jetzt Produktmanager", "", false, "Does not run their own business"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ok, why := rubric.Guest(rubric.Signals(rubric.Person{Name: "Erika Beispiel", Headline: c.headline, CurrentRoles: c.roles}))
			if ok != c.ok || why != c.why {
				t.Errorf("guest %v (%q), want %v (%q)", ok, why, c.ok, c.why)
			}
		})
	}
}

// A profile's activity counts like a post, and the newer of the two wins.
func TestActiveOnLinkedIn(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	post := &rubric.Post{Title: "Ein Jahr selbstständig", Published: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}
	for _, c := range []struct {
		name   string
		active time.Time
		post   *rubric.Post
		want   string
	}{
		{"active last week", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), nil, "+active_on_linkedin: Last active on 1 November 2026"},
		{"quiet since spring", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), nil, "-quiet_on_linkedin: Last active on 1 March 2026"},
		{"active after an old post", time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), post, "+active_on_linkedin: Last active on 1 October 2026"},
		{"an old post and no activity", time.Time{}, post, "-quiet_on_linkedin: Last post on 1 March 2026: “Ein Jahr selbstständig”"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range rubric.Signals(rubric.Person{LastActive: c.active, LastPost: c.post, Now: now}) {
				sign := "+"
				if !s.For {
					sign = "-"
				}
				got = append(got, sign+s.Key+": "+s.Passage)
			}
			if g := strings.Join(got, " | "); g != c.want {
				t.Errorf("signals %q, want %q", g, c.want)
			}
		})
	}
}

func TestStatedAge(t *testing.T) {
	for headline, want := range map[string]int{
		"19 year old student on his StartUp Journey | Probe | Muster": 19,
		"Gründerin, 23 Jahre alt":                                     23,
		"22yo founder of Beispiel":                                    22,
		"25-year-old founder":                                         25,
		"Founder | 20 years of experience in fitness":                 0,
		"Coach mit 30-jähriger Erfahrung":                             0,
		"Gen Z Unternehmer":                                           0,
		"Inhaber seit 2019, 120 years old company":                    0,
	} {
		if got := rubric.StatedAge(headline); got != want {
			t.Errorf("%q: %d, want %d", headline, got, want)
		}
	}
}

// A profile often lists only its latest jobs, so years of work it states
// make a person older than those jobs say (Tim's report of 29 November
// 2026: 23 years at one company before, guessed at 25).
func TestWorkedSinceReadsYearsOfWork(t *testing.T) {
	for _, c := range []struct {
		name, text string
		born       int
		why        string
	}{
		{"in the About", "# Probe\n\n## About\n\nFührung beginnt beim Menschen. 23 Jahre war ich bei Muster Möbel in Führungspositionen…\n\n## Experience\n\n### Coach (Current)", 1983, "About says 23 years of work"},
		{"as experience", "## About\nÜber 15 Jahre Führungserfahrung im Handel.\n## Experience", 1991, "About says 15 years of work"},
		{"in English", "## About\n20 years at a bank, now my own studio.\n## Social", 1986, "About says 20 years of work"},
		{"summed by Exa", "## About\nYoga.\nTotal Experience: 18 years and 5 months\n## Experience", 1988, "18 years of jobs on the profile"},
		{"an age, not years of work", "## About\nMit 20 Jahren bei einem Startup angefangen.\n## Experience", 0, ""},
		{"when, not how long", "## About\nVor 12 Jahren bei Muster gegründet.\n## Experience", 0, ""},
		{"few years say little", "## About\n3 Jahre Erfahrung im Marketing.\nTotal Experience: 3 years and 4 months", 0, ""},
		{"someone else's post", "## About\nGründerin.\n## Social\n- [2026-11-06 · Liked] Nach 30 Jahren bei Muster gehe ich in Rente", 0, ""},
		{"with years of experience", "## About\nMit 20 Jahren Erfahrung im Coaching.\n## Experience", 1986, "About says 20 years of work"},
		// Years that are a firm's, a team's or an age of others, from the
		// review of 29 November 2026.
		{"a family firm", "## About\nSeit 30 Jahren im Handwerk tätig, als Familienbetrieb in dritter Generation.\n## Experience", 0, ""},
		{"a team", "## About\nGemeinsam bringen wir über 40 Jahre Erfahrung mit.\n## Experience", 0, ""},
		{"an agency", "## About\nUnsere Agentur hat 30 Jahre Branchenerfahrung.\n## Experience", 0, ""},
		{"a family business", "## About\nCelebrating 25 years as a family business.\n## Experience", 0, ""},
		{"children from 4 to 12", "## About\nTanz für Kinder von 4 bis 12 Jahren im Studio.\n## Experience", 0, ""},
		{"children from 10", "## About\nKurse ab 10 Jahren bei mir im Studio.\n## Experience", 0, ""},
		{"a firm in the next sentence", "## About\nIch bin Coach. Wir sind seit 25 Jahren am Markt.\n## Experience", 0, ""},
		{"mine beside a firm's", "## About\n18 Jahre war ich bei Muster Möbel. Unser Studio gibt es seit 30 Jahren im Viertel.\n## Experience", 1988, "About says 18 years of work"},
		// Tim's report of 5 December 2026: years said with a verb and
		// ich, or as being on their own.
		{"with a verb and ich", "## About\nSeit über 30 Jahren stehe ich mit Leidenschaft auf der Matte.\n## Experience", 1976, "About says 30 years of work"},
		{"on their own", "## About\nSeit 15 Jahren selbstständig als Goldschmiedin.\n## Experience", 1991, "About says 15 years of work"},
		{"to come, not done", "## About\nIn 15 Jahren möchte ich ein eigenes Café haben.\n## Experience", 0, ""},
		{"a business's years in the third person", "## About\nSeit über 20 Jahren steht Probe Kaffee für guten Espresso.\n## Experience", 0, ""},
		// The years Exa sums, of a profile whose first job is a business
		// of their own, with no school or degree before it, count from 25.
		{"summed, from an own business", "# Probe\n\n## About\n\nTotal Experience: 13 years\n\n## Experience\n\n### Selbständig - Pilates Studio Beispiel (Current)\n\nOct 2013 - Present (12 years and 11 months) in Essen\n\n## Education\n\n### Pilatestrainerin at Muster Akademie\n\n## Social", 1988, "13 years of jobs on the profile, from a business of their own"},
		{"summed, more than the own business shows", "# Probe\n\n## About\n\nTotal Experience: 11 years\n\n## Experience\n\n### Gründerin - Probe Keramik (Current)\n\nMar 2025 - Present\n\n## Social", 1995, "11 years of jobs on the profile"},
		{"summed, from an own business after a degree", "# Probe\n\n## About\n\nTotal Experience: 13 years\n\n## Experience\n\n### Inhaberin - Pilates Studio Beispiel (Current)\n\nOct 2013 - Present\n\n## Education\n\n### Bachelor of Arts at Muster Hochschule\n\n2009 - 2012 (3 years)", 1993, "13 years of jobs on the profile"},
	} {
		born, why := rubric.WorkedSince(c.text, 2026, true)
		if born != c.born || why != c.why {
			t.Errorf("%s: %d %q, want %d %q", c.name, born, why, c.born, c.why)
		}
	}
}

// The jobs and the education are read from a profile text as Exa's index
// writes it, so the age is guessed from the text whenever a newer rubric
// reads it again. Invented.
func TestStepsOf(t *testing.T) {
	text := "# Erika Beispiel\n\nKeramikerin\n\n## About\n\nIch töpfere.\n\n## Experience\n\n" +
		"### Inhaberin - [Probe Keramik](https://www.linkedin.com/company/probe-keramik) (Current)\n\nJan 2019 - Present (7 years and 9 months) in Köln\n\nDepartment: Other • Level: Owner\n\n" +
		"### Assistentin der Geschäftsführung - Muster GmbH\n\nMar 2014 - Dec 2018 (4 years and 9 months)\n\n" +
		"### Bekleidungstechnikerin - Selbstständig (Current)\n\nDepartment: Engineering\n\n" +
		"### [Muster Werkstatt](https://www.linkedin.com/company/muster-werkstatt)\n\n2012 - 2014 (2 years)\n\n" +
		"## Education\n\n### Diplom-Designerin at [Hochschule Beispiel](https://www.linkedin.com/school/beispiel)\n\n2006 - 2011 (5 years) in Köln\n\n" +
		"### [Beispiel-Gymnasium](https://example.org)\n\n1997 - 2006\n\n" +
		"## Social\n\n### Linkedin\n\n- [2026-10-01 · Erika Beispiel posted this] [Neue Tassen](https://example.org)"
	got := rubric.StepsOf(text)
	want := []rubric.Step{
		{Title: "Inhaberin", Org: "Probe Keramik", From: 2019},
		{Title: "Assistentin der Geschäftsführung", Org: "Muster GmbH", From: 2014, To: 2018},
		{Title: "Bekleidungstechnikerin", Org: "Selbstständig"},
		{Org: "Muster Werkstatt", From: 2012, To: 2014},
		{Education: true, Title: "Diplom-Designerin", Org: "Hochschule Beispiel", From: 2006, To: 2011},
		{Education: true, Org: "Beispiel-Gymnasium", From: 1997, To: 2006},
	}
	if !slices.Equal(got, want) {
		t.Errorf("steps\n%+v\nwant\n%+v", got, want)
	}
	if year, why := rubric.BornAbout(got); year != 1987 || why != "School until 2006" {
		t.Errorf("born about %d (%q)", year, why)
	}
	if s := rubric.StepsOf("Erika Beispiel\nKeramikerin in Köln\nAktivität\nBeitrag vor 3 Tagen"); len(s) != 0 {
		t.Errorf("a pasted page with no jobs gave %+v", s)
	}
}

// Several jobs at one company stand under its heading, a year can stand
// alone, and an end may be missing. 265 of the 1034 people in Tim's
// report of 9 December 2026 lost years to the first, 29 to the others
// (#232).
func TestStepsOfEveryYear(t *testing.T) {
	text := "# Erika Beispiel\n\n## Experience\n\n" +
		"### [Probe Werke](https://example.org/probe)\n\n" +
		"#### Leiterin Einkauf (Current)\n\nJan 2015 - Present (11 years) in Köln\n\n" +
		"#### Einkäuferin\n\nMar 2008 – Dec 2014 (6 years)\n\nVon 2001 - 2003 baute das Team um.\n\n" +
		"### Aushilfe - Muster Markt\n\n2006\n\n" +
		"### Beraterin - Muster GmbH\n\n2024 - end year not listed (may be ongoing or not reported)\n\n" +
		"## Education\n\n### Gesellenprüfung at [Handwerkskammer Beispiel](https://example.org)\n\n1999\n\n" +
		"### Universität Beispiel\n\n#### Master of Arts\n\n2005 - 2007\n\n#### Bachelor of Arts\n\n2002 - 2005\n\n## Social"
	want := []rubric.Step{
		{Title: "Leiterin Einkauf", Org: "Probe Werke", From: 2015},
		{Title: "Einkäuferin", Org: "Probe Werke", From: 2008, To: 2014},
		{Title: "Aushilfe", Org: "Muster Markt", From: 2006},
		{Title: "Beraterin", Org: "Muster GmbH", From: 2024},
		{Education: true, Title: "Gesellenprüfung", Org: "Handwerkskammer Beispiel", To: 1999},
		{Education: true, Title: "Master of Arts", Org: "Universität Beispiel", From: 2005, To: 2007},
		{Education: true, Title: "Bachelor of Arts", Org: "Universität Beispiel", From: 2002, To: 2005},
	}
	if got := rubric.StepsOf(text); !slices.Equal(got, want) {
		t.Errorf("steps\n%+v\nwant\n%+v", got, want)
	}
}

// A page Tim pasted has its jobs and its education as plain lines, in
// German or English. Its posts are not read for them.
func TestStepsOfAPastedPage(t *testing.T) {
	text := "Erika Beispiel\nKeramikerin\n\nAbout\nIch töpfere seit 2010 - 2012 war ich in Japan.\n\n" +
		"Experience\nInhaberin\nProbe Keramik · Selbstständig\nJan. 2021–Heute · 5 J. 11 Mon.\nKöln\nVerkäuferin\nMuster Mode · Full-time\nMar 2014 - Dec 2020 · 6 yrs 10 mos\n\n" +
		"Education\nHochschule Beispiel\nBachelor of Arts, Design\n2010 – 2014\n\nActivity\nEin Beitrag\n1990 - 1995"
	want := []rubric.Step{
		{Title: "Inhaberin, Probe Keramik · Selbstständig", From: 2021},
		{Title: "Verkäuferin, Muster Mode · Full-time", From: 2014, To: 2020},
		{Education: true, Title: "Bachelor of Arts, Design", Org: "Hochschule Beispiel", From: 2010, To: 2014},
	}
	got := rubric.StepsOf(text)
	if !slices.Equal(got, want) {
		t.Errorf("steps\n%+v\nwant\n%+v", got, want)
	}
	if year, why := rubric.BornAbout(got); year != 1991 || why != "Bachelor from 2010" {
		t.Errorf("born about %d (%q)", year, why)
	}
}

// A reason names a step the text shows, a job or an education of its
// year, so the text decides the age again. All invented.
func TestShown(t *testing.T) {
	steps := []rubric.Step{
		{Title: "Küchenchef", Org: "Probe Bistro", From: 2014},
		{Title: "Ausbildung zum Koch", Org: "Muster Hotel", From: 2006, To: 2009},
		{Education: true, Title: "Master of Arts", From: 2003, To: 2005},
	}
	for _, c := range []struct {
		reason string
		want   bool
	}{
		{"First job from 2006", true},
		{"First job from 2008", false},
		{"Master from 2003", true},
		{"Master until 2005", true},
		{"Master from 2006", false},
		{"First job from 2003", false},
		{"Training from 2003", true},
		{"Studies from 2003", true},
		{"School until 2009", true},
		{"Voluntary service from 2014", true},
		{"Apprenticeship from 2006", true},
		{"17 years of jobs on the profile", false},
		{"Headline says 29 in 2026", false},
		{"", false},
	} {
		if got := rubric.Shown(c.reason, steps); got != c.want {
			t.Errorf("%q: %v, want %v", c.reason, got, c.want)
		}
	}
}
