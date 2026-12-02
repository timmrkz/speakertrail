// Fixture data for the dev-only mock API. Modelled on a real crawl of
// 24 Sep 2026, but every person, company and most event titles are invented.
// Days are offsets from today, so the calendar always has something on.

import type {
  AppearanceRole, Check, EventFormat, EventType, Fit, FetchMode, Health, PersonFit, ProfilePlatform,
  Review, Run, Setting, SourceKind, SourceStatus,
} from '../src/lib/api.ts'

// Berlin wall time to a UTC RFC 3339 string.
const berlinParts = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Europe/Berlin', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
})
function offsetMinutes(utc: number): number {
  const p = Object.fromEntries(berlinParts.formatToParts(new Date(utc)).map((x) => [x.type, x.value]))
  const asUtc = Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute, +p.second)
  return (asUtc - utc) / 60000
}
export function berlin(day: string, time: string): string {
  const [y, m, d] = day.split('-').map(Number)
  const [hh, mm] = time.split(':').map(Number)
  const guess = Date.UTC(y, m - 1, d, hh, mm)
  const utc = guess - offsetMinutes(guess) * 60000
  return new Date(utc).toISOString().replace('.000Z', 'Z')
}
export function todayBerlin(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Berlin', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
}
export function addDays(day: string, n: number): string {
  const d = new Date(`${day}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}
function hoursAgo(h: number): string {
  return new Date(Date.now() - h * 3600_000).toISOString().replace(/\.\d{3}Z$/, 'Z')
}

// People

type P = [name: string, role: AppearanceRole, affiliation: string]

interface EventSeed {
  day: number
  time: string
  end?: [day: number, time: string]
  city: string
  title: string
  venue: string
  address: string
  type: EventType
  organisers: string[]
  url: string
  price?: string
  format?: EventFormat
  fit?: Fit
  reason?: string
  sources: number[]
  people?: P[]
  seen?: number
}

export const EVENT_SEEDS: EventSeed[] = [
  // Past events, so some people have no upcoming appearance.
  { day: -21, time: '18:30', city: 'Münster', title: 'Start-up Night Münster: Fireside chat', venue: 'REACH Münster', address: 'Johann-Krane-Weg 21, 48149 Münster', type: 'talk', organisers: ['REACH Münster'], url: 'https://example.org/events/startup-night-muenster', sources: [9], reason: 'keep word: founder',
    people: [['Levin Straatmann', 'speaker', 'Co-founder, Sattelfest Bikes'], ['Hannah Ruppertz', 'moderator', 'REACH Münster']] },
  { day: -17, time: '10:00', city: 'Düsseldorf', title: 'Female Founders Summit', venue: 'Startplatz', address: 'Speditionstraße 15A, 40221 Düsseldorf', type: 'conference', organisers: ['Startplatz'], url: 'https://example.org/events/female-founders-summit', sources: [1], reason: 'keep word: founder',
    people: [['Wiebke Achterberg', 'speaker', 'Founder, Nachtruhe Sleep'], ['Selin Aksoy-Winter', 'panelist', 'Kiezkraft Labs']] },
  { day: -2, time: '09:00', city: 'Münster', title: 'Schüler Startup Gipfel', venue: 'Halle Münsterland', address: 'Albersloher Weg 32, 48155 Münster', type: 'conference', organisers: ['Startup Initiative NRW'], url: 'https://example.org/events/schueler-startup-gipfel', sources: [12], reason: 'keep word: gründer',
    people: [['Karim Belhadj-Moser', 'speaker', 'Co-founder, Hilfechat'], ['Theo Brandscheid', 'speaker', 'Founder, Ingwerwerk']] },

  // This week
  { day: 1, time: '08:30', end: [1, '10:00'], city: 'Düsseldorf', title: 'CreativeMornings: Play', venue: 'HSD Peter Behrens School of Arts', address: 'Münsterstraße 156, 40476 Düsseldorf', type: 'talk', organisers: ['CreativeMornings Düsseldorf'], url: 'https://example.org/events/creativemornings-play', price: 'Free', sources: [5], reason: 'keep word: maker',
    people: [['Jonas Feldhaus', 'speaker', 'Designer and founder, Kranwerk Studio'], ['Nele Kramps', 'host', 'CreativeMornings Düsseldorf']] },
  { day: 1, time: '09:00', end: [3, '16:00'], city: 'Hürth', title: 'Legal Hackathon Cologne', venue: 'Rheinland Legal Campus', address: 'Luxemburger Straße 449, 50354 Hürth', type: 'other', organisers: ['Legal Tech Lab Cologne'], url: 'https://example.org/events/legal-hackathon', price: 'Fully booked', sources: [14], reason: 'keep word: founder',
    people: [['Fabian Oettgen', 'speaker', 'Co-founder and CEO, Paragraphio'], ['Rana Haddadi', 'panelist', 'Legal Tech Lab Cologne'], ['Moritz Hellenbroich', 'panelist', 'Rheinmetrik'], ['Johanna Pütz-Albers', 'panelist', 'Ministry of Justice NRW'], ['Luca Mertens-Iwu', 'panelist', 'Hafenkapital']] },
  { day: 1, time: '17:00', city: 'Siegburg', title: 'Frauen-Zukunftstag', venue: 'KSI Siegburg', address: 'Bergstraße 26, 53721 Siegburg', type: 'conference', organisers: ['IHK Bonn/Rhein-Sieg'], url: 'https://example.org/events/frauen-zukunftstag', sources: [15], reason: 'keep word: gründer',
    people: [['Greta Ohlendorf', 'speaker', 'Moderator and keynote speaker'], ['Selin Aksoy-Winter', 'panelist', 'Kiezkraft Labs'], ['Anouk Terhorst', 'panelist', ''], ['Esra Kühlwetter', 'panelist', '']] },
  { day: 1, time: '10:00', end: [2, '18:00'], city: 'Münster', title: 'Münsterhack 2026', venue: 'Digital Hub münsterLAND', address: 'Hafenweg 16, 48155 Münster', type: 'other', organisers: ['Digital Hub münsterLAND'], url: 'https://example.org/events/muensterhack', sources: [9], reason: 'keep word: maker' },
  { day: 2, time: '12:45', city: 'Köln', title: 'Open day at the sports museum', venue: 'Deutsches Sport & Olympia Museum', address: 'Im Zollhafen 1, 50678 Köln', type: 'sport', organisers: ['Deutsches Sport & Olympia Museum'], url: 'https://example.org/events/open-day-sportmuseum', price: 'Free', sources: [18], reason: 'keep word: sport' },
  { day: 2, time: '10:00', city: 'Dortmund', title: 'Phoenix Run Club', venue: 'Phoenix-See', address: 'Hörder Hafenstraße, 44263 Dortmund', type: 'sport', organisers: ['Phoenix Run Club'], url: 'https://example.org/events/phoenix-run-club', price: 'Free', sources: [20], reason: 'keep word: sport',
    people: [['Tariq Behrendsen', 'host', 'Phoenix Run Club']] },
  { day: 2, time: '14:00', city: 'Online', title: 'Webinar: Funding programmes explained', venue: '', address: '', type: 'talk', format: 'online', organisers: ['Gründungsnetz NRW'], url: 'https://example.org/events/webinar-funding', fit: 'dropped', reason: 'drop word: webinar', sources: [11] },

  // Next week
  { day: 4, time: '18:00', end: [4, '21:30'], city: 'Köln', title: 'Rheinland Pitch #129', venue: 'Startplatz', address: 'Im Mediapark 5, 50670 Köln', type: 'pitch', organisers: ['Rheinland Pitch', 'Startplatz'], url: 'https://example.org/events/rheinland-pitch-129', price: 'Free', sources: [1, 2], reason: 'keep word: pitch',
    people: [['Lea Beispiel', 'pitch', 'Beispiel GmbH'], ['Malte Sieverding', 'pitch', 'Hafenbit'], ['Clara Nettekoven', 'pitch', 'Deichgrün Foods'], ['Levin Straatmann', 'host', 'Rheinland Pitch']] },
  { day: 4, time: '19:00', city: 'Köln', title: 'ProductTank Cologne: Switching careers', venue: 'Mediapark 8', address: 'Im Mediapark 8, 50670 Köln', type: 'panel', organisers: ['ProductTank Cologne'], url: 'https://example.org/events/producttank-careers', sources: [3], reason: 'keep word: meetup',
    people: [['Anouk Terhorst', 'panelist', 'Apothekenwerk'], ['Karim Belhadj-Moser', 'panelist', 'Beroweit'], ['Esra Kühlwetter', 'moderator', 'ProductTank Cologne']] },
  { day: 4, time: '18:00', city: 'Aachen', title: "Founders' Roundtable #15", venue: 'Collective Incubator', address: 'Jülicher Straße 72a, 52070 Aachen', type: 'pitch', organisers: ['Collective Incubator'], url: 'https://example.org/events/founders-roundtable-15', sources: [7], reason: 'keep word: founder',
    people: [['Theo Brandscheid', 'host', 'digitalHUB Aachen']] },
  { day: 4, time: '19:00', city: 'Köln', title: 'Reading night: Another class', venue: 'Literaturhaus', address: 'Großer Griechenmarkt 39, 50676 Köln', type: 'talk', organisers: ['Literaturhaus Köln'], url: 'https://example.org/events/reading-another-class', price: '12 €', sources: [16], fit: 'dropped', reason: 'no keep word',
    people: [['Vincent Laupichler', 'speaker', 'Author'], ['Marlene Oppitz', 'moderator', '']] },
  { day: 5, time: '12:30', city: 'Düsseldorf', title: 'VC-Stammtisch', venue: 'Medienhafen Lounge', address: 'Kaistraße 16, 40221 Düsseldorf', type: 'talk', organisers: ['VC-Stammtisch Düsseldorf'], url: 'https://example.org/events/vc-stammtisch', sources: [6], reason: 'keep word: founder' },
  { day: 5, time: '19:00', city: 'Köln', title: 'Female Business Meetup', venue: 'Stadtgarten', address: 'Venloer Straße 40, 50672 Köln', type: 'meetup', organisers: ['Golden Founders Köln'], url: 'https://example.org/events/female-business-meetup', price: '15 €', sources: [4], reason: 'keep word: meetup',
    people: [['Hannah Ruppertz', 'host', 'Golden Founders Köln']] },
  { day: 5, time: '10:00', city: 'Duisburg', title: 'Deep Dive: Smart and connected logistics', venue: 'startport', address: 'Philosophenweg 29, 47051 Duisburg', type: 'workshop', organisers: ['startport'], url: 'https://example.org/events/deep-dive-logistics', sources: [10], reason: 'keep word: founder' },
  { day: 5, time: '09:00', city: 'Essen', title: 'Sales training for founders', venue: 'Haus der Technik', address: 'Hollestraße 1, 45127 Essen', type: 'workshop', organisers: ['Haus der Technik'], url: 'https://example.org/events/sales-training', price: '390 €', fit: 'dropped', reason: 'drop word: sales', sources: [11] },
  { day: 6, time: '18:30', city: 'Köln', title: 'Gateway Sundowner', venue: 'InnoDom', address: 'Josef-Lammerting-Allee 25, 50933 Köln', type: 'talk', organisers: ['Gateway Uni Köln'], url: 'https://example.org/events/gateway-sundowner', price: 'Free', sources: [8], reason: 'keep word: gründer',
    people: [['Frieda Kallenbach', 'speaker', 'Co-founder, Lumenkraft']] },
  { day: 6, time: '18:30', city: 'Köln', title: 'AI Tinkerers Cologne: Live demos', venue: 'Südstadt Tech Campus', address: 'Domstraße 20, 50668 Köln', type: 'meetup', format: 'hybrid', organisers: ['AI Tinkerers Cologne'], url: 'https://example.org/events/ai-tinkerers-demos', price: 'By application', sources: [3, 13], reason: 'keep word: meetup',
    people: [['Konstantin Brühlmann', 'pitch', 'Co-founder, Schwarmfunk'], ['Aylin Sarıkaya-Brandt', 'pitch', 'Access e.V.'], ['Emre Toprakçı', 'pitch', 'Grünschnitt Analytics'], ['Ole Wiesendahl', 'pitch', 'Turmwerk'], ['Yusuf Dördelmann', 'pitch', 'Brückenbau Ventures'], ['Pia Schmelzer-Adu', 'pitch', '']] },
  { day: 6, time: '09:00', end: [8, '15:00'], city: 'Köln', title: 'Sports Games Symposium', venue: 'Deutsche Sporthochschule', address: 'Am Sportpark Müngersdorf 6, 50933 Köln', type: 'conference', organisers: ['DSHS Köln'], url: 'https://example.org/events/sports-games-symposium', sources: [18], reason: 'keep word: sport',
    people: [['Tariq Behrendsen', 'speaker', 'Sport psychologist'], ['Marlene Oppitz', 'speaker', ''], ['Niklas Scholven', 'speaker', ''], ['Ben Rautenstrauch', 'panelist', ''], ['Ida Voßkamp', 'panelist', ''], ['Luca Mertens-Iwu', 'panelist', ''], ['Svenja Hollweg', 'panelist', ''], ['Vincent Laupichler', 'panelist', ''], ['Johanna Pütz-Albers', 'panelist', '']] },
  { day: 7, time: '17:00', city: 'Köln', title: 'EdTech Meetup Cologne #7', venue: 'Holzmarkt Forum', address: 'Holzmarkt 2, 50676 Köln', type: 'meetup', organisers: ['KölnBusiness'], url: 'https://example.org/events/edtech-meetup-7', price: 'Free', sources: [17], reason: 'keep word: meetup',
    people: [['Moritz Hellenbroich', 'speaker', 'VR Lernwerk'], ['Paula Reifenrath', 'speaker', '']] },
  { day: 7, time: '16:00', city: 'Köln', title: 'Machwerktag', venue: 'machwerkhaus', address: 'Kalker Hauptstraße 55, 51103 Köln', type: 'other', organisers: ['machwerkhaus köln'], url: 'https://example.org/events/machwerktag', price: 'Free', sources: [19], reason: 'keep word: maker',
    people: [['Mira Obenauf', 'speaker', 'Ceramicist, Tassenwerk'], ['Svenja Hollweg', 'speaker', 'Ceramicist']] },
  { day: 7, time: '10:30', city: 'Neuss', title: 'Ideenfutter Expo', venue: 'Gare du Neuss', address: 'Hellersbergstraße 2, 41460 Neuss', type: 'conference', organisers: ['Foodhub NRW'], url: 'https://example.org/events/ideenfutter-expo', sources: [21], reason: 'keep word: founder',
    people: [['Deniz Karakurt-Lohmann', 'speaker', 'Zuckerwerk Rheinland'], ['Clara Nettekoven', 'speaker', 'Deichgrün Foods']] },
  { day: 7, time: '19:00', city: 'Köln', title: 'Game Creators Meetup #07', venue: 'Lost Level', address: 'Ehrenfeldgürtel 88, 50823 Köln', type: 'meetup', organisers: ['Game Creators Cologne'], url: 'https://example.org/events/game-creators-7', sources: [3], reason: 'keep word: meetup',
    people: [['Ida Voßkamp', 'host', 'Game Creators Cologne']] },
  { day: 7, time: '09:30', city: 'Düsseldorf', title: 'Start-up Breakfast', venue: 'Startplatz', address: 'Speditionstraße 15A, 40221 Düsseldorf', type: 'meetup', organisers: ['Startplatz'], url: 'https://example.org/events/startup-breakfast', price: 'Free', sources: [1], reason: 'keep word: founder' },
  { day: 8, time: '18:00', city: 'Bochum', title: 'Maker Evening Ruhr', venue: 'Unperfekthaus Bochum', address: 'Viktoriastraße 10, 44787 Bochum', type: 'workshop', organisers: ['Makerspace Ruhr'], url: 'https://example.org/events/maker-evening-ruhr', sources: [22], reason: 'keep word: maker',
    people: [['Niklas Scholven', 'host', 'Makerspace Ruhr']] },
  { day: 8, time: '09:00', city: 'Düsseldorf', title: 'Excel training for teams', venue: 'Bildungswerk Düsseldorf', address: 'Bismarckstraße 90, 40210 Düsseldorf', type: 'workshop', organisers: ['Bildungswerk Düsseldorf'], url: 'https://example.org/events/excel-training', fit: 'dropped', reason: 'drop word: training', sources: [11] },

  // Later this month
  { day: 9, time: '10:00', city: 'Essen', title: 'Ruhr Founders Run', venue: 'Grugapark', address: 'Virchowstraße 167a, 45147 Essen', type: 'sport', organisers: ['Ruhr Founders Club'], url: 'https://example.org/events/ruhr-founders-run', price: 'Free', sources: [20], reason: 'keep word: sport',
    people: [['Timo Hasselbach', 'host', 'Ruhr Founders Club']] },
  { day: 11, time: '18:30', city: 'Bonn', title: 'Bonn Pitch Night #41', venue: 'Digital Hub Bonn', address: 'Rheinwerkallee 6, 53227 Bonn', type: 'pitch', organisers: ['Digital Hub Bonn'], url: 'https://example.org/events/bonn-pitch-night-41', price: 'Free', sources: [23], reason: 'keep word: pitch',
    people: [['Mira Obenauf', 'pitch', 'Tassenwerk'], ['Emre Toprakçı', 'pitch', 'Grünschnitt Analytics'], ['Greta Ohlendorf', 'moderator', '']] },
  { day: 12, time: '19:00', city: 'Dortmund', title: 'Hardware Meetup Ruhr', venue: 'Dortmunder U', address: 'Leonie-Reygers-Terrasse, 44137 Dortmund', type: 'meetup', organisers: ['Hardware Ruhr'], url: 'https://example.org/events/hardware-meetup-ruhr', sources: [22], reason: 'keep word: meetup',
    people: [['Ben Rautenstrauch', 'speaker', 'Nordlicht Robotics']] },
  { day: 13, time: '18:00', city: 'Münster', title: 'Start-up Night Münster', venue: 'REACH Münster', address: 'Johann-Krane-Weg 21, 48149 Münster', type: 'pitch', organisers: ['REACH Münster'], url: 'https://example.org/events/startup-night-muenster-oct', sources: [9], reason: 'keep word: pitch',
    people: [['Levin Straatmann', 'speaker', 'Co-founder, Sattelfest Bikes'], ['Timo Hasselbach', 'moderator', 'Ruhr Founders Club']] },
  { day: 14, time: '08:30', city: 'Düsseldorf', title: 'Female Founders Breakfast', venue: 'Startplatz', address: 'Speditionstraße 15A, 40221 Düsseldorf', type: 'meetup', organisers: ['Startplatz'], url: 'https://example.org/events/female-founders-breakfast', sources: [1], reason: 'keep word: founder',
    people: [['Wiebke Achterberg', 'host', 'Founder, Nachtruhe Sleep']] },
  { day: 15, time: '14:00', city: 'Köln', title: 'Prototyping Lab', venue: 'Cologne Game Lab', address: 'Schanzenstraße 28, 51063 Köln', type: 'workshop', organisers: ['Cologne Game Lab'], url: 'https://example.org/events/prototyping-lab', price: '25 €', sources: [3], reason: 'keep word: maker' },
  { day: 18, time: '18:00', city: 'Köln', title: 'Rheinland Pitch #130', venue: 'Startplatz', address: 'Im Mediapark 5, 50670 Köln', type: 'pitch', organisers: ['Rheinland Pitch', 'Startplatz'], url: 'https://example.org/events/rheinland-pitch-130', price: 'Free', sources: [1, 2], reason: 'keep word: pitch' },
  { day: 20, time: '18:00', city: 'Aachen', title: 'Aachen Tech Talks: Batteries', venue: 'SuperC', address: 'Templergraben 57, 52062 Aachen', type: 'talk', organisers: ['Aachen Tech Talks'], url: 'https://example.org/events/aachen-tech-talks-batteries', sources: [7], reason: 'keep word: founder',
    people: [['Rana Haddadi', 'speaker', 'Zellwerk Energy'], ['Fabian Oettgen', 'moderator', 'Paragraphio']] },
  { day: 22, time: '11:00', end: [23, '18:00'], city: 'Essen', title: 'Zollverein Maker Market', venue: 'Zeche Zollverein', address: 'Gelsenkirchener Straße 181, 45309 Essen', type: 'other', organisers: ['Zollverein Makers'], url: 'https://example.org/events/zollverein-maker-market', price: '5 €', sources: [22], reason: 'keep word: maker' },
  { day: 25, time: '18:30', city: 'Düsseldorf', title: 'Panel: Scaling from NRW', venue: 'Kö-Bogen Forum', address: 'Königsallee 2, 40212 Düsseldorf', type: 'panel', organisers: ['Gründerszene Düsseldorf'], url: 'https://example.org/events/panel-scaling-nrw', sources: [6], reason: 'keep word: founder',
    people: [['Frieda Kallenbach', 'panelist', 'Lumenkraft'], ['Yusuf Dördelmann', 'panelist', 'Brückenbau Ventures'], ['Konstantin Brühlmann', 'moderator', 'Schwarmfunk']] },
  { day: 27, time: '09:30', city: 'Köln', title: 'Sport Innovation Summit', venue: 'RheinEnergieStadion', address: 'Aachener Straße 999, 50933 Köln', type: 'conference', organisers: ['SportsInnovation Köln'], url: 'https://example.org/events/sport-innovation-summit', price: '149 €', sources: [18], reason: 'keep word: sport',
    people: [['Tariq Behrendsen', 'speaker', 'Sport psychologist'], ['Pia Schmelzer-Adu', 'speaker', 'Athlete and founder, Sprintlabor']] },
  { day: 29, time: '19:00', city: 'Bielefeld', title: 'Founders Bar OWL', venue: 'Founders Foundation', address: 'Obernstraße 50, 33602 Bielefeld', type: 'meetup', organisers: ['Founders Foundation'], url: 'https://example.org/events/founders-bar-owl', sources: [24], reason: 'keep word: founder' },
]

interface PersonInfo {
  headline: string
  city: string
  fit: PersonFit
  profiles?: [ProfilePlatform, string, Review][]
  affiliations?: [string, string, boolean][]
  notes?: string
}

export const PERSON_INFO: Record<string, PersonInfo> = {
  'Lea Beispiel': { headline: 'Founder, Beispiel GmbH', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-lea', 'confirmed'], ['instagram', 'https://www.instagram.com/example.lea/', 'open']], affiliations: [['Beispiel GmbH', 'founder', true]] },
  'Jonas Feldhaus': { headline: 'Designer and founder, Kranwerk Studio', city: 'Düsseldorf', fit: 'maker', profiles: [['linkedin', 'https://www.linkedin.com/in/example-jonas', 'open'], ['instagram', 'https://www.instagram.com/example.kranwerk/', 'open']], affiliations: [['Kranwerk Studio', 'founder', true]] },
  'Fabian Oettgen': { headline: 'Co-founder and CEO, Paragraphio', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-fabian', 'confirmed'], ['instagram', 'https://www.instagram.com/example.fabian/', 'rejected']], affiliations: [['Paragraphio', 'founder', true]], notes: 'Good talker. Asked about legal tech in the Mittelstand.' },
  'Greta Ohlendorf': { headline: 'Moderator and keynote speaker', city: 'Bonn', fit: 'creator', profiles: [['linkedin', 'https://www.linkedin.com/in/example-greta', 'open'], ['instagram', 'https://www.instagram.com/example.greta/', 'open']] },
  'Konstantin Brühlmann': { headline: 'Co-founder, Schwarmfunk. Chapter lead AI Tinkerers Cologne', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-konstantin', 'confirmed']], affiliations: [['Schwarmfunk', 'founder', true], ['AI Tinkerers Cologne', 'organiser', true]] },
  'Frieda Kallenbach': { headline: 'Co-founder, Lumenkraft', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-frieda', 'open'], ['instagram', 'https://www.instagram.com/example.frieda/', 'open']], affiliations: [['Lumenkraft', 'founder', true]] },
  'Levin Straatmann': { headline: 'Co-founder, Sattelfest Bikes', city: 'Münster', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-levin', 'open']], affiliations: [['Sattelfest Bikes', 'founder', true], ['Rheinland Pitch', 'organiser', false]] },
  'Wiebke Achterberg': { headline: 'Founder, Nachtruhe Sleep', city: 'Düsseldorf', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-wiebke', 'open'], ['instagram', 'https://www.instagram.com/example.nachtruhe/', 'open']], affiliations: [['Nachtruhe Sleep', 'founder', true]] },
  'Karim Belhadj-Moser': { headline: 'Co-founder, Hilfechat', city: 'Münster', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-karim', 'open']], affiliations: [['Hilfechat', 'founder', true]] },
  'Theo Brandscheid': { headline: 'Founder, Ingwerwerk. Host at digitalHUB Aachen', city: 'Aachen', fit: 'founder', profiles: [['instagram', 'https://www.instagram.com/example.ingwerwerk/', 'open']], affiliations: [['Ingwerwerk', 'founder', true], ['digitalHUB Aachen', 'employee', true]] },
  'Mira Obenauf': { headline: 'Ceramicist, Tassenwerk', city: 'Köln', fit: 'maker', profiles: [['instagram', 'https://www.instagram.com/example.tassenwerk/', 'confirmed']], affiliations: [['Tassenwerk', 'founder', true]] },
  'Tariq Behrendsen': { headline: 'Sport psychologist. Runs the Phoenix Run Club', city: 'Dortmund', fit: 'athlete', affiliations: [['Phoenix Run Club', 'organiser', true]] },
  'Pia Schmelzer-Adu': { headline: 'Athlete and founder, Sprintlabor', city: 'Köln', fit: 'athlete', profiles: [['instagram', 'https://www.instagram.com/example.sprintlabor/', 'open']] },
  'Clara Nettekoven': { headline: 'Founder, Deichgrün Foods', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-clara', 'open']], affiliations: [['Deichgrün Foods', 'founder', true]] },
  'Malte Sieverding': { headline: 'CTO, Hafenbit', city: 'Köln', fit: 'founder', affiliations: [['Hafenbit', 'founder', true]] },
  'Hannah Ruppertz': { headline: 'Community lead, Golden Founders Köln', city: 'Köln', fit: 'creator', profiles: [['linkedin', 'https://www.linkedin.com/in/example-hannah', 'open']], affiliations: [['Golden Founders Köln', 'organiser', true]] },
  'Timo Hasselbach': { headline: 'Organiser, Ruhr Founders Club', city: 'Essen', fit: 'founder', affiliations: [['Ruhr Founders Club', 'organiser', true]] },
  'Moritz Hellenbroich': { headline: 'Founder, VR Lernwerk', city: 'Köln', fit: 'founder', profiles: [['linkedin', 'https://www.linkedin.com/in/example-moritz', 'open']] },
  'Emre Toprakçı': { headline: 'Data lead, Grünschnitt Analytics', city: 'Bonn', fit: 'founder' },
  'Rana Haddadi': { headline: 'Battery researcher, Zellwerk Energy', city: 'Aachen', fit: 'other' },
}

export interface MockSource {
  id: number
  name: string
  kind: SourceKind
  url: string | null
  query: string | null
  category: string
  city: string
  status: SourceStatus
  fetch_mode: FetchMode
  notes: string
  checks: number
  empty_checks_in_row: number
  points: number
  health: Health
  health_note: string
  discovered_from: string
  // The search a run made this one from, in another city.
  made_from?: string
  // The round from Claude that added it.
  round?: number
  last_found: number | null
  last_mode: string
  last_error: string
  last_http: number
  checked_hours_ago: number | null
}

type S = [id: number, name: string, kind: SourceKind, url: string, city: string, status: SourceStatus, points: number, found: number | null, health: Health, note: string, from: string]

const SOURCE_ROWS: S[] = [
  [1, 'Startplatz events', 'listing', 'https://example.org/startplatz/events', 'Köln', 'active', 38, 7, 'ok', '', 'Imported from the brief'],
  [2, 'Rheinland Pitch', 'organiser_page', 'https://example.org/rheinland-pitch', 'Köln', 'active', 21, 2, 'ok', '', 'Imported from the brief'],
  [3, 'Meetup Köln tech groups', 'calendar_meetup', 'https://example.org/meetup/koeln-tech', 'Köln', 'active', 44, 12, 'ok', '', 'Imported from the brief'],
  [4, 'Eventbrite Köln business', 'calendar_eventbrite', 'https://example.org/eventbrite/koeln-business', 'Köln', 'active', 9, 3, 'warning', 'Found fewer events than usual', 'Imported from the brief'],
  [5, 'CreativeMornings Düsseldorf', 'organiser_page', 'https://example.org/creativemornings/duesseldorf', 'Düsseldorf', 'active', 12, 1, 'ok', '', 'From the starting list: CreativeMornings'],
  [6, 'Gründerszene Düsseldorf calendar', 'listing', 'https://example.org/gruenderszene-dus', 'Düsseldorf', 'probation', 6, 2, 'ok', '', 'Web search: startup events Düsseldorf'],
  [7, 'aachen.digital events', 'listing', 'https://example.org/aachen-digital/events', 'Aachen', 'active', 17, 4, 'ok', '', 'Imported from the brief'],
  [8, 'Gateway Uni Köln', 'organiser_page', 'https://example.org/gateway-unikoeln/events', 'Köln', 'active', 8, 1, 'ok', '', 'Found on Startplatz events'],
  [9, 'REACH Münster', 'organiser_page', 'https://example.org/reach-muenster', 'Münster', 'probation', 5, 2, 'ok', '', 'Web search: Gründung Münster Events'],
  [10, 'startport Duisburg', 'listing', 'https://example.org/startport/events', 'Duisburg', 'probation', 3, 1, 'warning', 'Page needs JavaScript. Switched to the browser', 'Web search: logistics startup Duisburg'],
  [11, 'Gründungsnetz NRW', 'newsletter', 'https://example.org/gruendungsnetz/newsletter', '', 'active', 2, 5, 'ok', '', 'Imported from the brief'],
  [12, 'Startup Initiative NRW', 'listing', 'https://example.org/startup-initiative-nrw', 'Münster', 'candidate', 0, null, 'never', '', 'From the starting list: Schüler Startup Gipfel'],
  [13, 'AI Tinkerers Cologne', 'calendar_luma', 'https://example.org/luma/ai-tinkerers-cologne', 'Köln', 'active', 15, 1, 'ok', '', 'Found on Meetup Köln tech groups'],
  [14, 'Legal Tech Lab Cologne', 'organiser_page', 'https://example.org/legal-tech-lab', 'Köln', 'probation', 4, 1, 'ok', '', 'From the starting list: Legal Hackathon'],
  [15, 'IHK Bonn/Rhein-Sieg events', 'listing', 'https://example.org/ihk-bonn/events', 'Bonn', 'probation', 2, 1, 'error', 'Timed out after 30 s', 'Web search: IHK Bonn Veranstaltungen'],
  [16, 'Literaturhaus Köln', 'listing', 'https://example.org/literaturhaus-koeln/programm', 'Köln', 'retired', 0, 0, 'warning', '4 empty checks in a row', 'Web search: Lesungen Köln'],
  [17, 'KölnBusiness events', 'listing', 'https://example.org/koelnbusiness/events', 'Köln', 'active', 7, 2, 'ok', '', 'Imported from the brief'],
  [18, 'Sport in Köln', 'calendar_ical', 'https://example.org/sport-koeln/calendar.ics', 'Köln', 'manual', 10, 3, 'ok', '', 'Added by hand'],
  [19, 'machwerkhaus köln', 'organiser_page', 'https://example.org/machwerkhaus/programm', 'Köln', 'candidate', 0, null, 'never', '', 'Found on KölnBusiness events'],
  [20, 'Run clubs NRW', 'listing', 'https://example.org/runclubs-nrw', 'Dortmund', 'candidate', 0, 2, 'ok', '', 'Web search: Lauftreff Gründer NRW'],
  [21, 'Foodhub NRW news', 'organiser_page', 'https://example.org/foodhub-nrw/news', 'Neuss', 'candidate', 0, 1, 'ok', '', 'Web search: Food Startup NRW'],
  [22, 'Makerspace Ruhr', 'calendar_ical', 'https://example.org/makerspace-ruhr/cal.ics', 'Bochum', 'probation', 3, 3, 'ok', '', 'From the starting list: maker events Ruhr'],
  [23, 'Digital Hub Bonn', 'listing', 'https://example.org/digitalhub-bonn/events', 'Bonn', 'active', 11, 2, 'ok', '', 'Imported from the brief'],
  [24, 'Founders Foundation', 'listing', 'https://example.org/founders-foundation/events', 'Bielefeld', 'candidate', 0, null, 'error', 'HTTP 403. The site blocks the crawler', 'Web search: Gründer Events OWL'],
  [25, 'Old Köln startup blog', 'listing', 'https://example.org/old-blog/events', 'Köln', 'retired', 0, 0, 'error', 'HTTP 404. The page is gone', 'Imported from the brief'],
  [27, 'Beispiel Hub startups', 'portfolio', 'https://example.org/beispiel-hub/startups', 'Köln', 'active', 6, 34, 'ok', '', 'Added by Tim'],
]

// Hours since the nightly run at 05:00 Berlin, `nights` runs back.
export function nightHoursAgo(nights = 0): number {
  const today = todayBerlin()
  const last = Date.parse(berlin(today, '05:00')) < Date.now() ? today : addDays(today, -1)
  return (Date.now() - Date.parse(berlin(addDays(last, -nights), '05:00'))) / 3600_000
}

export function buildSources(): MockSource[] {
  const lastRun = nightHoursAgo(0)
  const out: MockSource[] = SOURCE_ROWS.map(([id, name, kind, url, city, status, points, found, health, note, from]) => ({
    id, name, kind, url, query: null, category: kind === 'organiser_page' ? 'Venue and organiser' : kind === 'portfolio' ? 'Startup portfolio' : 'Event listing', city, status,
    fetch_mode: id === 10 ? 'browser' : 'auto', notes: '', checks: found === null ? 0 : Math.max(1, (id * 7) % 23),
    empty_checks_in_row: status === 'retired' ? 4 : found === 0 ? 1 : 0, points, health, health_note: note, discovered_from: from,
    last_found: found, last_mode: id === 10 ? 'browser' : 'http',
    last_error: health === 'error' ? note : '', last_http: health === 'error' ? (note.includes('403') ? 403 : note.includes('404') ? 404 : 0) : 200,
    checked_hours_ago: found === null && health === 'never' ? null : lastRun - 0.05 - (id % 9) * 0.03 + (status === 'retired' ? 24 * 12 : 0),
  }))
  out.push({
    id: 26, name: 'Yoga Studio Köln', kind: 'search_query', url: null, query: 'Yoga Studio Köln', category: 'Search', city: 'Köln',
    status: 'candidate', fetch_mode: 'auto', notes: '', checks: 1, empty_checks_in_row: 0, points: 1, health: 'ok', health_note: '',
    discovered_from: 'Imported from the starting searches', last_found: 14, last_mode: 'search', last_error: '', last_http: 200, checked_hours_ago: lastRun - 0.3,
  })
  out.push({
    id: 27, name: 'Ein Jahr selbstständig, was ich gelernt habe #köln', kind: 'post_search', url: null, query: 'Ein Jahr selbstständig, was ich gelernt habe #köln',
    category: 'Post search', city: 'Köln', status: 'active', fetch_mode: 'auto', notes: '', checks: 1, empty_checks_in_row: 0, points: 1, health: 'ok', health_note: '',
    discovered_from: 'Imported from the starting post searches', last_found: 4, last_mode: 'search', last_error: '', last_http: 200, checked_hours_ago: lastRun - 0.3,
  })
  // Profile searches, the one kind runs take now. The paused one shows how
  // a paused search looks, the last one has not run yet.
  const profile: [number, string, number | null, SourceStatus, number, Health, string][] = [
    [101, 'Personal Trainer Köln', 4, 'active', 0, 'ok', ''],
    [102, 'Fitnessstudio Inhaber Düsseldorf', 2, 'active', 0, 'ok', ''],
    [103, 'Yoga Studio Inhaberin Bonn', 3, 'active', 0, 'ok', ''],
    [104, 'Gen Z Unternehmer Essen', 5, 'active', 1, 'ok', ''],
    [105, 'Ernährungsberaterin Dortmund', 0, 'probation', 0, 'warning', 'The last check found no people who fit'],
    [106, 'Kampfsportschule Köln', 2, 'active', 0, 'ok', ''],
    [107, 'Gründerin direkt nach dem Studium Düsseldorf', 3, 'active', 1, 'ok', ''],
    [108, 'Tanzschule Inhaberin Essen', 1, 'retired', 0, 'ok', ''],
    [109, 'Gründer unter 30 Dortmund', null, 'candidate', 1, 'never', ''],
  ]
  for (const [id, query, found, status, points, health, note] of profile) {
    const city = ['Köln', 'Düsseldorf', 'Bonn', 'Essen', 'Dortmund'].find((c) => query.endsWith(c)) ?? ''
    out.push({
      id, name: query, kind: 'profile_search', url: null, query, category: 'Profile search', city, status, fetch_mode: 'auto', notes: '',
      checks: found === null ? 0 : 1, empty_checks_in_row: found === 0 ? 1 : 0, points, health, health_note: note,
      discovered_from: 'Imported from the starting profile searches', last_found: found, last_mode: 'search', last_error: '', last_http: 200,
      checked_hours_ago: found === null ? null : lastRun - 0.2 - (id % 5) * 0.01,
    })
  }
  // One a run made from another, in a city near Köln, as store.Spread does.
  out.push({
    id: 110, name: 'Gründerin direkt nach dem Studium Leverkusen', kind: 'profile_search', url: null, query: 'Gründerin direkt nach dem Studium Leverkusen',
    category: 'Profile search', city: 'Leverkusen', status: 'active', fetch_mode: 'auto', notes: '', checks: 1, empty_checks_in_row: 0, points: 0,
    health: 'ok', health_note: '', discovered_from: '', made_from: 'Gründerin direkt nach dem Studium Düsseldorf',
    last_found: 2, last_mode: 'search', last_error: '', last_http: 200, checked_hours_ago: lastRun - 0.25,
  })
  return out
}

export function buildRuns(sources: MockSource[]): { runs: Run[]; checks: Map<number, Check[]> } {
  const runs: Run[] = []
  const checks = new Map<number, Check[]>()
  let checkId = 900
  let fetchId = 3100
  for (let i = 0; i < 14; i++) {
    const id = 40 - i
    const startH = nightHoursAgo(i)
    const started = hoursAgo(startH)
    const running = false
    const list: Check[] = []
    const pool = sources.filter((s) => s.status !== 'retired' || i % 7 === 0).filter((s) => s.health !== 'never' || i > 0)
    for (const s of pool) {
      const fail = s.health === 'error' && (i < 3 || s.id === 25)
      const found = fail ? 0 : Math.max(0, (s.last_found ?? 2) + ((i * s.id) % 3) - 1)
      list.push({
        id: checkId++, source: { id: s.id, name: s.name, url: s.url ?? '' }, mode: s.last_mode, http_status: fail ? s.last_http : 200,
        events_found: found, events_kept: Math.max(0, found - ((s.id + i) % 2)), people_found: found * ((s.id % 3) + 1) - (found ? 1 : 0),
        error: fail ? s.health_note : '', duration_ms: fail && s.last_http === 0 ? 30000 : 600 + ((s.id * 379 + i * 211) % 4200) + (s.last_mode === 'browser' ? 6000 : 0),
        checked_at: hoursAgo(startH - 0.02 * list.length), fetch_id: fail && s.last_http === 0 ? null : fetchId++,
      })
    }
    checks.set(id, list)
    runs.push({
      id, kind: 'nightly', started_at: started, finished_at: running ? null : hoursAgo(startH - 0.02 * list.length - 0.05),
      sources_checked: list.length, events_found: list.reduce((a, c) => a + c.events_found, 0), pages_read: 12 + ((i * 7) % 18), startups_looked_up: (i * 3) % 11,
      events_new: Math.max(0, 9 - i + ((i * 5) % 7)), people_new: Math.max(0, 14 - i + ((i * 3) % 9)),
      reads_failed: i % 4 === 1 ? 2 : 0, lookups_failed: i % 5 === 0 ? 1 : 0,
      // One run stopped by hand and one the app stopped under, like real ones.
      state: i === 2 ? 'stopped' : i === 5 ? 'interrupted' : 'finished',
      errors: list.filter((c) => c.error).length, progress: null,
    })
  }
  return { runs, checks }
}

// The prompt the model writes the portrait and the reason of a first
// message from, as the app has it, see
// DefaultFirstMessagePrompt in internal/store/settings.go.
// The brief the language model judges a person by, shorter than the app's
// in internal/store/judgement.go, which a walk needs not read whole.
const JUDGE_BRIEF = `You help Tim find guests for his podcast "My First Memory". You read one LinkedIn profile and judge whether Tim should invite this person.

Tim looks for people who build real products, people who bring people together, and people with a story and a business of their own that carries them.

Answer with JSON: verdict, ask, maybe or no, and why, one short sentence.`

const HOOK_PROMPT = `You write one short German line for a LinkedIn message, that  Tim sends to new LinkedIn contacts. It finishes this sentence: "Du bist mir in meinem LinkedIn Feed aufgefallen, weil …"

Tim makes the podcast "My First Memory". He likes real products, sport, people who just start things and people who bring others together.

Return JSON with two fields:
- reason: the part after "weil". End with "." or "!".
- portrait: what they are, in one or two German words, the way they show themselves in their profile, like "Coach", "Lehrerin", "Macher" or "Unternehmerin". It finishes "um deine Geschichte als … zu erzählen".
Keep the reason under 100 characters.

Rules:
- If Tim wrote a note, use his words.
- Use their main work only. Say what it means, not what it is.
- Never repeat their headline, numbers, product description or mission.
- Only claim what the profile shows.
- Keep it plain, warm and casual. No wordplay. No jokes about the person.
- Never mention family, health, private life or their employer.
- No semicolons. No dashes. Never use the word "Erinnerung". Use du.
- Add an emoji only after a light line ending in "!".

Examples:

Profile: Neurologin, war Chefärztin, jetzt selbstständig
Tim's note: none
Output: {"reason":"du als Neurologin den Schritt in die Selbstständigkeit gewagt hast.","portrait":"Neurologin"}

Profile: CEO eines Herstellers von Babytragen
Tim's note: hardware is tough, we need more of that
Output: {"reason":"du ein Unternehmen mit echten Produkten zum Anfassen führst.","portrait":"Unternehmerin"}

Profile: Eisbaden-Coach, vorher 24 Jahre TV-Produktion
Tim's note: none
Output: {"reason":"du mehr kaltes Wasser unter die Menschen bringst! 😄","portrait":"Coach"}

Profile: Geschäftsführer einer Sportstiftung
Tim's note: none
Output: {"reason":"du dich für Sport und Menschen einsetzt.","portrait":"Macher"}

Profile: Mitgründerin eines Klimarechners für die Landwirtschaft
Tim's note: none
Output: {"reason":"ich digitale Landwirtschaft richtig mega finde!","portrait":"Gründerin"}

Profile: Gründerin eines jungen Startups, postet über den Aufbau
Tim's note: none
Output: {"reason":"du etwas in der Welt bewegen möchtest, und einfach anpackst.","portrait":"Gründerin"}

Profile: Gründer einer Plattform, die Software automatisch in Produktion bringt
Tim's note: I like the first principles thinking. He builds something and automates things
Output: {"reason":"du Dinge von Grund auf durchdenkst und sie dann einfach automatisierst.","portrait":"Gründer"}

Profile: Mitgründer eines Unternehmens, das für Firmen Wälder in Deutschland pflanzt
Tim's note: none
Output: {"reason":"Bäume ja doch schon voll gut sind! 😄","portrait":"Gründer"}

Profile: Gründer einer Agentur, die Marken in Google und ChatGPT sichtbar macht
Tim's note: none
Output: {"reason":"du dich damit beschäftigst, wie wir Dinge finden.","portrait":"Unternehmer"}

Profile: Führt mit ihren Geschwistern ein Süßwaren-Familienunternehmen in vierter Generation
Tim's note: none
Output: {"reason":"ihr ein Familienunternehmen pflegt, und weil damit ganz viel Verantwortung verbunden ist.","portrait":"Unternehmerin"}

Profile: Mitgründerin eines Labels, das Kleidung aus Stoffresten macht
Tim's note: none
Output: {"reason":"ihr versucht ein total schwieriges Recycling Problem zu lösen.","portrait":"Gründerin"}

Profile: Geschäftsführerin eines Feinkostladens mit eigener Schokoladenmarke, seit 2019
Tim's note: none
Output: {"reason":"du seit Jahren einen echten Laden führst.","portrait":"Ladeninhaberin"}

Profile: Mitgründer einer Agentur für Videoproduktion und Social Media Content
Tim's note: none
Output: {"reason":"ich selbst Videos produziere.","portrait":"Macher"}

Profile: Gründerin einer Software, die Behördenprozesse vereinfacht
Tim's note: none
Output: {"reason":"du eine der wenigen bist, die etwas gegen diversen bürokratischen Wahnsinn macht. 🫠","portrait":"Gründerin"}

Profile: Immobilienmaklerin, nach über 20 Jahren als Angestellte seit 2017 selbstständig
Tim's note: none
Output: {"reason":"du nach vielen Jahren im Angestelltenverhältnis den Schritt in die Selbstständigkeit gewagt hast.","portrait":"Maklerin"}

Profile:
{{profile}}

Tim's note: {{notes}}
Output:`

export function buildSettings(): Setting[] {
  const t = hoursAgo(24 * 9)
  // The app's settings, as internal/store/settings.go lists them.
  const rows: [string, Setting['value'], string][] = [
    ['profile_searches_per_run', 10, 'Due profile searches a run takes. Each is one call to Exa'],
    ['profile_search_results', 25, 'Profiles one profile search asks for'],
    ['profile_search_check_days', 30, 'Days between two runs of the same profile search'],
    ['profile_active_days', 183, 'Days within which a person must have been active on LinkedIn to be kept'],
    ['exa_monthly_searches', 1000, 'Exa searches per month. Its free $10 a month covers about 1,400'],
    ['probation_weeks', 3, 'Weeks a new search may find nobody before runs leave it out'],
    ['retire_after_empty_checks', 4, 'Runs in a row without anyone new before a search is left out'],
    ['home_city', '', 'Where you are, a city in NRW like Köln. People nearer to it come first'],
    ['new_days', 7, 'Days someone a search found stays under New, until you connect with them or reject the profile'],
    ['hook_prompt', HOOK_PROMPT, 'What the language model is asked, to write the portrait and the reason of a first message. The rest comes from the template. {{profile}} is where the profile goes, {{notes}} your notes on them'],
    ['judge_brief', JUDGE_BRIEF, 'What the language model is told about whom you look for, when it judges a person. Your own decisions so far are added to it as examples'],
  ]
  // Like the app, a number says the least it takes.
  return rows.map(([key, value, description]) => ({
    key, value, description, updated_at: t,
    ...(typeof value === 'number' ? { min: key === 'new_days' ? 1 : 0 } : {}),
  }))
}

export { hoursAgo }
