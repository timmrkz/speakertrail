// Package store keeps everything the app knows in one plain JSON file in
// the user's own folder: the people, the searches, the runs, the settings
// and how much of each search provider's budget is spent. There is no
// database. The whole of it is held in memory, every change is written
// at once, to a new file that then takes the old one's place, so a crash
// in the middle of a write leaves the last good file behind.
//
// Each person's profile text, which is most of the size, lives in a
// second file, TextsName, written only when a text arrives, so the
// changes made all day stay quick to write.
//
// It is safe to use from several goroutines. Read and Update hand out the
// data under one lock, and nothing handed out may be kept after they
// return.
package store

import (
	"bufio"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/rubric"
)

// Version is the shape of the file. A file of a newer version is not
// opened, so an older build never writes over what a newer one kept. A
// new field needs no new version, since every type keeps the fields it
// does not know, see Data.Unknown. A new version is for a change an older
// build cannot carry, like a field whose meaning changes. A field taken
// out of a type would stay in its Unknown for good, so fill deletes it
// there, as it does the profile text.
const Version = 1

// FileName is the file in the app's folder.
const FileName = "speakertrail.json"

// TextsName is the file of the profile texts beside it, by profile link.
// Tim chose it on 20 November 2026 over the texts in the one file, which
// made every save about ten times slower.
const TextsName = "profile-texts.json"

// textsFile is what TextsName holds.
type textsFile struct {
	Version int                    `json:"version"`
	Texts   map[string]profileText `json:"texts"`
}

type profileText struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Data is everything the app keeps.
type Data struct {
	Version int `json:"version"`
	// LastID is the last id given to a person, a search or a run. Ids are
	// never given twice.
	LastID   int64     `json:"last_id"`
	People   []*Person `json:"people"`
	Searches []*Search `json:"searches"`
	// Exclusions are Tim's words and phrases that leave a person out, see
	// exclusions.go. Missing from a file before they existed, and then
	// the starting ones are added.
	Exclusions []*Exclusion `json:"exclusions"`
	Runs       []*Run       `json:"runs"`
	// Settings holds the settings changed from their defaults, see
	// settings.go.
	Settings map[string]SettingValue `json:"settings"`
	// LinkedInOpens is the browser profile LinkedIn opens in, chosen in
	// Settings, see internal/browser. Empty until Tim chooses one.
	LinkedInOpens Where `json:"linkedin_opens"`
	// Calls counts the calls made to each search provider, by month, like
	// "exa" -> "2026-11" -> 12. Every call counts, a failed one too,
	// because it may be billed.
	Calls map[string]map[string]int `json:"calls"`
	// Started says the starting searches were added once, so a search
	// removed later does not come back.
	Started bool `json:"started"`
	// DraftTimes are how long the last drafts took, newest last, so the
	// next one says about how long is left from earlier work rather than
	// from a guess. See internal/draft.
	DraftTimes []DraftTime `json:"draft_times,omitempty"`
	// LanguageModel is the file name of the language model picked in
	// Settings to draft with, downloaded or not. Empty until Tim picks one,
	// and then the largest on the Mac drafts.
	LanguageModel string `json:"language_model,omitempty"`
	// CutRead says the people whose profile text Exa cut were marked once
	// to be read again, see readCutAgain.
	CutRead bool `json:"cut_read,omitempty"`
	// Template is the template a first message is put together from, as
	// Tim changed it in Settings, nil while it is his first one. See
	// template.go.
	Template *Template `json:"first_message_template,omitempty"`
	// Rounds are the rounds of tuning Tim pasted into Rounds in Settings,
	// in the order they came, see rounds.go.
	Rounds []*Round `json:"rounds,omitempty"`
	// Points are what the parts of the fit and the signals of Who they
	// are give, as rounds set them, nil while they are where they start,
	// rubric.StartPoints.
	Points *rubric.Points `json:"points,omitempty"`

	// textsChanged says a profile text arrived since the texts were
	// written, see SetProfileText.
	textsChanged bool
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came. Tim tries the build of any pull
	// request, and many were made before fields that came later. Such a
	// build dropped what it did not know when it wrote the file: the
	// build of #145 dropped three snoozes on 30 November 2026. Every type
	// in the file has an Unknown, see TestEveryTypeKeepsWhatItDoesNotKnow.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// DraftTime is how long one draft of a first message took: loading the
// model, when it was not loaded, and writing the message.
type DraftTime struct {
	LoadMS  int64 `json:"load_ms,omitempty"`
	WriteMS int64 `json:"write_ms"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// KeptDraftTimes is how many of the last drafts are kept to tell the time
// of the next.
const KeptDraftTimes = 10

// Drafted keeps how long a draft took, and lets the oldest go.
func (d *Data) Drafted(t DraftTime) {
	d.DraftTimes = append(d.DraftTimes, t)
	if n := len(d.DraftTimes); n > KeptDraftTimes {
		d.DraftTimes = append([]DraftTime(nil), d.DraftTimes[n-KeptDraftTimes:]...)
	}
}

// Where is a browser and the folder of one of its profiles, like
// "Google Chrome" and "Profile 1".
type Where struct {
	App    string `json:"app"`
	Folder string `json:"folder"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// IsZero says no browser profile is chosen.
func (w Where) IsZero() bool { return w.App == "" && w.Folder == "" && len(w.Unknown) == 0 }

// SettingValue is a setting Tim changed, and when.
type SettingValue struct {
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Person is someone a profile search found, or Tim connected with.
type Person struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Headline string `json:"headline"`
	City     string `json:"city"`
	// Connected says Tim connected with the person on LinkedIn, and
	// since when. Whoever he did not connect with is simply open.
	Connected   bool      `json:"connected"`
	ConnectedAt time.Time `json:"connected_at,omitzero"`
	// ConnectedFit and ConnectedPlace are the fit Tim saw and the place
	// in the order of open people, best fit first, at the moment he
	// connected, see Data.Connect. ConnectedPlace is 0 when they were in
	// no such list, like someone added from a link, and for whom he
	// connected with before 29 November 2026. They tell how well the fit
	// orders, see How we know it works in docs/fit-score.md.
	ConnectedFit   int `json:"connected_fit,omitempty"`
	ConnectedPlace int `json:"connected_place,omitempty"`
	// SnoozedUntil is when someone Tim snoozed comes back to All and New,
	// zero when he never did. He snoozes a person who is out of his reach
	// for now, to reach out once he has come further himself, see Snooze.
	SnoozedUntil time.Time `json:"snoozed_until,omitzero"`
	// Decision and DecidedAt are what a file from before connections
	// says: kept became connected, skipped open again. They are read
	// once, then dropped.
	Decision  string    `json:"decision,omitempty"`
	DecidedAt time.Time `json:"decided_at,omitzero"`
	Notes     string    `json:"notes"`
	// Evidence says how the person was found, like "Found by the profile
	// search Yogalehrerin Köln".
	Evidence   string    `json:"evidence"`
	FirstSeen  time.Time `json:"first_seen"`
	UpdatedAt  time.Time `json:"updated_at"`
	FirstRunID int64     `json:"first_run_id,omitempty"`
	// LinkedIn is the profile that found them. The engine never opens it,
	// it is what the search provider's own index says.
	LinkedIn LinkedIn `json:"linkedin"`
	// Draft is the first message to them, as the language model wrote it
	// at DraftedAt and as Tim changed it since. Tim copies it into
	// LinkedIn and sends it himself. See internal/draft.
	Draft     string    `json:"draft,omitempty"`
	DraftedAt time.Time `json:"drafted_at,omitzero"`
	// Signals are the fit rubric's reasons for and against, and Score
	// what they add up to.
	Signals []Signal `json:"signals"`
	Score   int      `json:"score"`
	// Rubric is the version of the rubric that scored them.
	Rubric int `json:"rubric"`
	// FoundBy are the searches that found them, each with the last time.
	FoundBy []Sighting `json:"found_by"`
	// ToRead says the next run reads their profile from Exa: Tim added
	// them from a link and no run has read it yet, and until one does they
	// are named by the handle in the link, or their text was cut, see
	// readCutAgain.
	ToRead bool `json:"to_read,omitempty"`
	// ReadError says why the last read of their profile failed, like a
	// profile Exa's index does not hold yet.
	ReadError string `json:"read_error,omitempty"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// LinkedIn is what a LinkedIn profile says, as the search provider's
// index has it.
type LinkedIn struct {
	URL    string `json:"url"`
	Handle string `json:"handle"`
	// Also are the other links of the person's profile the app met since,
	// like one from before a change of name, so a run that finds them
	// under one knows them, see Person.knownAs.
	Also     []string `json:"also,omitempty"`
	Headline string   `json:"headline"`
	// Review is confirmed, or rejected when Tim said it is not theirs.
	Review string `json:"review"`
	// BornAbout is the likely year of birth, zero when unknown, and
	// AgeReason the step on the profile that shows it.
	BornAbout int    `json:"born_about,omitempty"`
	AgeReason string `json:"age_reason,omitempty"`
	// Roles are the roles held now, like "Inhaberin, Studio Beispiel".
	Roles string `json:"roles,omitempty"`
	// LastActive is the newest post, comment or reaction.
	LastActive time.Time `json:"last_active,omitzero"`
	// Text is the whole profile as Exa's index had it at TextAt, or as Tim
	// pasted it from his browser, see Data.Paste: the headline, the About,
	// the jobs, the education and the latest activity, at most 8000
	// characters. A first message is written from it. Exa's index is not
	// LinkedIn now, so its copy can be weeks old. It is
	// kept in the file TextsName, never in the one file, and changed only
	// with Data.SetProfileText.
	Text   string    `json:"-"`
	TextAt time.Time `json:"-"`
	// LastWrote is the newest post or comment Text lists, and Wrote says
	// whether Text lists any activity at all, so its kinds are known. Both
	// are read from Text whenever it is set, never kept.
	LastWrote time.Time `json:"-"`
	Wrote     bool      `json:"-"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Signal is one reason for or against a fit, with the passage that shows
// it.
type Signal struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	For     bool   `json:"for"`
	Passage string `json:"passage"`
	FoundIn string `json:"found_in"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Sighting is a search that found a person, and when it last did.
type Sighting struct {
	SearchID int64     `json:"search_id"`
	At       time.Time `json:"at"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Search is a profile search: a kind of person and a place, like
// "Yogalehrerin Köln".
type Search struct {
	ID    int64  `json:"id"`
	Query string `json:"query"`
	// Status is candidate before its first run, then active while it
	// finds people, probation when it found nobody yet, and retired when
	// it stopped finding anyone or Tim paused it.
	Status        string    `json:"status"`
	StatusChanged time.Time `json:"status_changed"`
	// Points put a search first among those due at the same time.
	Points    float64   `json:"points"`
	CreatedAt time.Time `json:"created_at"`
	Notes     string    `json:"notes,omitempty"`
	// From is the search a run made this one from, in another city, see
	// Spread. Empty for a search Tim added or one the app began with.
	From string `json:"from,omitempty"`
	// Round is the round that added the search, zero for any other. Such
	// a search counts as one Tim added, so it keeps its kind going in
	// Spread.
	Round int `json:"round,omitempty"`
	// LastRun and NextRun are when the search ran last and is due next.
	LastRun    time.Time `json:"last_run,omitzero"`
	NextRun    time.Time `json:"next_run,omitzero"`
	Runs       int       `json:"runs"`
	EmptyInRow int       `json:"empty_in_row"`
	// Last is what its last run brought.
	Last *Check `json:"last,omitempty"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Run is one pass over the due searches, started by hand.
type Run struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
	// Ended is empty for a run that went to its end, stopped when Tim
	// stopped it, and interrupted when the app closed under it.
	Ended string `json:"ended,omitempty"`
	// Searches are the ids the run takes, in order.
	Searches []int64 `json:"searches"`
	Checks   []Check `json:"checks"`
	// Links are the people whose profiles the run reads, by id, those Tim
	// added from links. Reads is what came of each read so far.
	Links []int64 `json:"links,omitempty"`
	Reads []Read  `json:"reads,omitempty"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Read is one profile read from Exa's index in a run.
type Read struct {
	PersonID   int64     `json:"person_id"`
	At         time.Time `json:"at"`
	DurationMS int64     `json:"duration_ms"`
	Error      string    `json:"error,omitempty"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Check is one search's part in a run.
type Check struct {
	SearchID    int64     `json:"search_id"`
	At          time.Time `json:"at"`
	DurationMS  int64     `json:"duration_ms"`
	PeopleFound int       `json:"people_found"`
	PeopleNew   int       `json:"people_new"`
	Error       string    `json:"error,omitempty"`
	// Unknown are the fields a newer build wrote that this one does not
	// know, written back as they came, see Data.Unknown.
	Unknown map[string]jsontext.Value `json:",embed"`
}

// Store is the open file.
type Store struct {
	path, texts string
	mu          sync.Mutex
	data        *Data
	now         func() time.Time
	// hist is the undo and redo of Tim's changes, see history.go.
	hist history
	// joined is what Joined says.
	joined int
}

// Open reads the file in dir, or starts a new one there. now is the clock,
// nil for the real one.
func Open(dir string, now func() time.Time) (*Store, error) {
	if now == nil {
		now = time.Now
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, FileName), texts: filepath.Join(dir, TextsName), now: now}
	raw, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.data = &Data{Version: Version}
	case err != nil:
		return nil, err
	default:
		d := &Data{}
		if err := json.Unmarshal(raw, d); err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", s.path, err)
		}
		if d.Version > Version {
			return nil, fmt.Errorf("%s was written by a newer Speaker Trail, version %d. Update the app", s.path, d.Version)
		}
		s.data = d
	}
	s.data.fill()
	if err := s.readTexts(raw); err != nil {
		return nil, err
	}
	if s.joined = s.data.joinCopies(); s.joined > 0 {
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	s.data.readCutAgain()
	return s, nil
}

// Joined is how many people opening the file took out, since they were
// someone kept already under another link of theirs, see
// Data.joinCopies.
func (s *Store) Joined() int { return s.joined }

// readTexts gives each person their profile text from TextsName. Builds
// of pull request 38 before 20 November 2026 kept the texts in the one
// file, raw. Those move over, and both files are written at once.
func (s *Store) readTexts(raw []byte) error {
	texts := textsFile{}
	got, err := os.ReadFile(s.texts)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(got, &texts); err != nil {
			return fmt.Errorf("%s cannot be read: %w", s.texts, err)
		}
	}
	var old struct {
		People []struct {
			LinkedIn struct {
				URL    string    `json:"url"`
				Text   string    `json:"text"`
				TextAt time.Time `json:"text_at"`
			} `json:"linkedin"`
		} `json:"people"`
	}
	if raw != nil {
		_ = json.Unmarshal(raw, &old)
	}
	moved := false
	for _, p := range old.People {
		l := p.LinkedIn
		if l.Text == "" {
			continue
		}
		if t, ok := texts.Texts[l.URL]; !ok || t.At.Before(l.TextAt) {
			if texts.Texts == nil {
				texts.Texts = map[string]profileText{}
			}
			texts.Texts[l.URL] = profileText{Text: l.Text, At: l.TextAt}
		}
		moved = true
	}
	s.data.attach(texts.Texts)
	if !moved {
		return nil
	}
	s.data.textsChanged = true
	return s.save()
}

// attach puts the texts on the people they are of.
func (d *Data) attach(texts map[string]profileText) {
	for _, p := range d.People {
		if t, ok := texts[p.LinkedIn.URL]; ok && p.LinkedIn.URL != "" {
			p.LinkedIn.Text, p.LinkedIn.TextAt = t.Text, t.At
			p.LinkedIn.LastWrote, p.LinkedIn.Wrote = rubric.Writing(t.Text)
		}
	}
}

// profileTexts are the texts of the people here now, by profile link.
func (d *Data) profileTexts() map[string]profileText {
	out := map[string]profileText{}
	for _, p := range d.People {
		if l := p.LinkedIn; l.Text != "" && l.URL != "" {
			out[l.URL] = profileText{Text: l.Text, At: l.TextAt}
		}
	}
	return out
}

// SetProfileText keeps the text of a person's profile as Exa's index had
// it at at, to be written to TextsName with the change it is part of. The
// same text again changes nothing, so a check that finds people already
// here does not write the texts, and at stays when the text was first
// read as it is.
func (d *Data) SetProfileText(p *Person, text string, at time.Time) {
	if p.LinkedIn.Text == text {
		return
	}
	p.LinkedIn.Text, p.LinkedIn.TextAt = text, at
	p.LinkedIn.LastWrote, p.LinkedIn.Wrote = rubric.Writing(text)
	d.textsChanged = true
}

// fill makes the maps and lists that are missing, so the rest of the code
// never meets a nil map.
func (d *Data) fill() {
	d.Version = Version
	if d.Settings == nil {
		d.Settings = map[string]SettingValue{}
	}
	// Builds of pull request 12 before 14 November 2026 kept where
	// LinkedIn opens as two settings. Their choice moves over once.
	if v, ok := d.Settings["linkedin_profile"]; ok {
		var w Where
		_ = json.Unmarshal(v.Value, &w.Folder)
		w.App = "Google Chrome"
		if b, ok := d.Settings["linkedin_browser"]; ok {
			_ = json.Unmarshal(b.Value, &w.App)
		}
		if d.LinkedInOpens.Folder == "" && w.Folder != "" {
			d.LinkedInOpens = w
		}
	}
	delete(d.Settings, "linkedin_browser")
	delete(d.Settings, "linkedin_profile")
	// Builds of pull request 38 asked the model for a whole message with
	// first_message_prompt. Since 21 November 2026 it writes the hook
	// only, from hook_prompt, so a prompt kept under the old name goes.
	delete(d.Settings, "first_message_prompt")
	d.dropReaction()
	if d.Calls == nil {
		d.Calls = map[string]map[string]int{}
	}
	if d.People == nil {
		d.People = []*Person{}
	}
	if d.Searches == nil {
		d.Searches = []*Search{}
	}
	if d.Runs == nil {
		d.Runs = []*Run{}
	}
	if d.Exclusions == nil {
		d.Exclusions = []*Exclusion{}
		for _, phrase := range startingExclusions {
			d.Exclusions = append(d.Exclusions, &Exclusion{ID: d.NewID(), Phrase: phrase})
		}
	}
	for _, p := range d.People {
		// The text is not one the file keeps any more, see readTexts.
		delete(p.LinkedIn.Unknown, "text")
		delete(p.LinkedIn.Unknown, "text_at")
		if p.Decision == "kept" {
			p.Connected, p.ConnectedAt = true, p.DecidedAt
		}
		p.Decision, p.DecidedAt = "", time.Time{}
	}
}

// Path is where the file is.
func (s *Store) Path() string { return s.path }

// Now is the store's clock.
func (s *Store) Now() time.Time { return s.now() }

// Read hands the data to fn under the lock. fn must not change it.
func (s *Store) Read(fn func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.data)
}

// Update hands the data to fn under the lock and writes it when fn
// returns nil. When fn fails, or the write does, the data in memory is put
// back as it was, so memory and the files never disagree for long. The
// texts, written first, are written again at the next save.
func (s *Store) Update(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.update(fn)
}

// update is Update with the lock held.
func (s *Store) update(fn func(d *Data) error) error {
	before, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	// The texts are not in before. Strings are never changed in place,
	// so holding them is cheap.
	texts := s.data.profileTexts()
	undo := func() {
		d := &Data{}
		if json.Unmarshal(before, d) == nil {
			d.fill()
			d.attach(texts)
			s.data = d
		}
	}
	if err := fn(s.data); err != nil {
		undo()
		return err
	}
	if err := s.save(); err != nil {
		wrote := s.data.textsChanged
		undo()
		// The texts may have been written before the one file failed.
		// The next save writes them again as memory has them, so the two
		// files agree again.
		s.data.textsChanged = wrote
		return err
	}
	return nil
}

// save writes the texts when one arrived, then the one file. The texts
// go by profile link, so texts written before a failed write of the one
// file never land on the wrong person.
func (s *Store) save() error {
	if s.data.textsChanged {
		// Not indented: nobody reads it by hand, and it is most of the
		// bytes.
		if err := write(s.texts, textsFile{Version: Version, Texts: s.data.profileTexts()}, ""); err != nil {
			return err
		}
	}
	if err := write(s.path, s.data, "\t"); err != nil {
		return err
	}
	s.data.textsChanged = false
	return nil
}

// write puts v in a new file beside the one at path, indented by indent,
// then moves it into place, which on one disk is all or nothing.
func write(path string, v any, indent string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".speakertrail-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// Encoded straight into the file, so megabytes of profile texts are
	// never held twice.
	buf := bufio.NewWriterSize(tmp, 1<<16)
	enc := json.NewEncoder(buf)
	enc.SetIndent("", indent)
	if err := enc.Encode(v); err != nil {
		tmp.Close()
		return err
	}
	if err := buf.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// NewID gives the next id.
func (d *Data) NewID() int64 {
	d.LastID++
	return d.LastID
}

// Person finds a person by id.
func (d *Data) Person(id int64) *Person {
	for _, p := range d.People {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// PersonByProfile finds a person by their LinkedIn profile, under any
// spelling of its link, see linkedin.Key, or under another link of theirs
// the app met, see LinkedIn.Also.
func (d *Data) PersonByProfile(url string) *Person {
	key := linkedin.Key(url)
	for _, p := range d.People {
		if p.hasLink(url, key) {
			return p
		}
	}
	return nil
}

// Search finds a search by id.
func (d *Data) Search(id int64) *Search {
	for _, s := range d.Searches {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// Run finds a run by id.
func (d *Data) Run(id int64) *Run {
	for _, r := range d.Runs {
		if r.ID == id {
			return r
		}
	}
	return nil
}
