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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/find"
	"github.com/timmrkz/speakertrail/internal/linkedin"
	"github.com/timmrkz/speakertrail/internal/rubric"
	"github.com/timmrkz/speakertrail/internal/unknown"
)

// Version is the shape of the file. A file of a newer version is not
// opened, so an older build never writes over what it would misread. A
// new field needs no new version: a build that does not know it keeps it
// as it is, see internal/unknown.
const Version = 1

// FileName is the file in the app's folder.
const FileName = "speakertrail.json"

// TextsName is the file of the profile texts beside it, by profile link.
// Tim chose it on 20 November 2026 over the texts in the one file, which
// made every save about ten times slower.
const TextsName = "profile-texts.json"

// JudgementsName is the file beside it that keeps a copy of every
// judgement of the language model, by profile link, and how long the
// last judgements took. A build that knows no judgements, main or
// another pull request Tim tries, saves the one file without them, and
// whom the model rejected or Tim took back from it would be judged again.
// Such a build never touches this file, so opening the app's file brings
// back what it dropped, see readJudgements. A build with
// internal/unknown drops nothing, so this is for those without. Tim
// chose it on 4 December 2026, after one evening of trying builds lost 34
// rejections and 10 verdicts.
const JudgementsName = "judgements.json"

// judgementsFile is what JudgementsName holds.
type judgementsFile struct {
	Version    int                   `json:"version"`
	Judgements map[string]*Judgement `json:"judgements"`
	JudgeTimes []int64               `json:"judge_times,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// Restored is what opening the file brought back from JudgementsName,
// which a build without judgements had dropped: the people by id, and
// whether the times of the last judgements came back too. Unreadable is
// where a copy that could not be read was set aside, so the app opens
// without it.
type Restored struct {
	People     []int64
	Times      bool
	Unreadable string
}

// textsFile is what TextsName holds.
type textsFile struct {
	Version int                    `json:"version"`
	Texts   map[string]profileText `json:"texts"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

type profileText struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// vocabulary is the text's LinkedIn.vocabulary, kept while a change
	// may be taken back, so its undo does not read every profile's words
	// again. Never written, so empty when the file is opened.
	vocabulary string
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// Regreeted says the first messages that greeted a family name were
	// mended once, see Regreet, so a greeting Tim writes later is never
	// changed. A build before 19 December 2026 drops it, so after a
	// switch to one and back they are mended once more.
	Regreeted bool `json:"regreeted,omitempty"`
	// DraftTimes are how long the last drafts took, newest last, so the
	// next one says about how long is left from earlier work rather than
	// from a guess. See internal/draft.
	DraftTimes []DraftTime `json:"draft_times,omitempty"`
	// JudgeTimes are how long the last judgements took, in
	// milliseconds, newest last, so judging says how long is left,
	// measured rather than guessed. See KeptDraftTimes.
	JudgeTimes []int64 `json:"judge_times,omitempty"`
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

	// rebuilt are the people fill gave back to the round that rejected
	// them, see Store.Rebuilt.
	rebuilt []int64
	// textsChanged says a profile text arrived since the texts were
	// written, see SetProfileText.
	textsChanged bool
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// DraftTime is how long one draft of a first message took: loading the
// model, when it was not loaded, and writing the message.
type DraftTime struct {
	LoadMS  int64 `json:"load_ms,omitempty"`
	WriteMS int64 `json:"write_ms"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// SettingValue is a setting Tim changed, and when.
type SettingValue struct {
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// SnoozedUntil is when someone Tim snoozed comes back to New, zero
	// when he never did. He snoozes a person who is out of his reach for
	// now, to reach out once he has come further himself, see Snooze.
	// SnoozedAt is when he did, so Snoozed shows the last snoozed first.
	SnoozedUntil time.Time `json:"snoozed_until,omitzero"`
	SnoozedAt    time.Time `json:"snoozed_at,omitzero"`
	// RejectedAt is when the person went under Rejected, by Tim's hand,
	// a round, the language model or the app, so Rejected shows the last
	// rejected first. It is kept by every Store.Update, see
	// Data.stampRejected, and zero while they are not rejected.
	RejectedAt time.Time `json:"rejected_at,omitzero"`
	// BackAt is when the app or the language model opened them again
	// after rejecting them, as a newer age or a looser brief does, so New
	// shows them as if just found, see Seen. Tim, 9 December 2026, of
	// whom judging opened again: "I thought, well, yeah, they land right
	// at the top. as if they were just discovered today [...] Where are
	// those people now?"
	BackAt time.Time `json:"back_at,omitzero"`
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
	// Judgement is what the language model made of them, whether Tim
	// should ask them onto the podcast, nil until it judged them. See
	// internal/judge.
	Judgement *Judgement `json:"judgement,omitempty"`
	// AutoRejected says the app rejected them for an age over OverAge or
	// a fit of FitCut or less, see Data.CutLongTail, nil until it did.
	AutoRejected *AutoRejection `json:"auto_rejected,omitempty"`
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
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// LastWrote is the newest post of their own Text lists, see
	// rubric.Posted, and Wrote says
	// whether Text lists any activity at all, so its kinds are known. Both
	// are read from Text whenever it is set, never kept, see readText.
	LastWrote time.Time `json:"-"`
	Wrote     bool      `json:"-"`
	// Posts are the dates of every post of their own Text lists, the
	// newest first, read with LastWrote, never kept.
	Posts []time.Time `json:"-"`
	// ActiveSince and ActiveUntil are the oldest and the newest entry of
	// activity Text lists, how far back and up to when Posts can tell,
	// read with Posts, never kept.
	ActiveSince time.Time `json:"-"`
	ActiveUntil time.Time `json:"-"`
	// vocabulary is the words of Text, folded and each once, where the
	// words on People look, see find.Vocabulary. Read from Text with
	// LastWrote, never kept.
	vocabulary string
	// textUnknown is profileText.Unknown of Text, gone with it once
	// another text comes.
	textUnknown *unknown.Fields
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// readPosts sets Posts, LastWrote and Wrote from a profile text.
func (l *LinkedIn) readPosts(text string) {
	l.Posts, l.ActiveSince, l.ActiveUntil, l.Wrote = rubric.Posts(text)
	l.LastWrote = time.Time{}
	if len(l.Posts) > 0 {
		l.LastWrote = l.Posts[0]
	}
}

// readText sets what is read from Text whenever it is set.
func (l *LinkedIn) readText() {
	l.readPosts(l.Text)
	l.vocabulary = find.Vocabulary(l.Text)
}

// Signal is one reason for or against a fit, with the passage that shows
// it.
type Signal struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	For     bool   `json:"for"`
	Passage string `json:"passage"`
	FoundIn string `json:"found_in"`
}

// Sighting is a search that found a person, and when it last did.
type Sighting struct {
	SearchID int64     `json:"search_id"`
	At       time.Time `json:"at"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// PausedWhy says why the app paused the search itself, empty when
	// it runs or Tim paused it, see PauseWeak. Kept is true once Tim
	// resumed a search the app paused, so the app leaves it to him.
	PausedWhy string `json:"paused_why,omitempty"`
	Kept      bool   `json:"kept,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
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
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// Read is one profile read from Exa's index in a run.
type Read struct {
	PersonID   int64     `json:"person_id"`
	At         time.Time `json:"at"`
	DurationMS int64     `json:"duration_ms"`
	Error      string    `json:"error,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// Check is one search's part in a run.
type Check struct {
	SearchID    int64     `json:"search_id"`
	At          time.Time `json:"at"`
	DurationMS  int64     `json:"duration_ms"`
	PeopleFound int       `json:"people_found"`
	PeopleNew   int       `json:"people_new"`
	Error       string    `json:"error,omitempty"`
	// Unknown is what a newer build saved here, see internal/unknown.
	Unknown *unknown.Fields `json:",embed"`
}

// Store is the open file.
type Store struct {
	path, texts, judgements string
	// judged is what JudgementsName holds as last written or read, so a
	// save writes it only when a judgement changed.
	judged []byte
	// kept is how many judgements JudgementsName held when the file was
	// opened, and restored what it brought back, see Kept and Restored.
	kept     int
	restored Restored
	// textsUnknown and judgementsUnknown are the fields of those two
	// files this build does not know.
	textsUnknown, judgementsUnknown *unknown.Fields
	// rebuilt is what Rebuilt says.
	rebuilt []int64
	mu      sync.Mutex
	data    *Data
	now     func() time.Time
	// hist is the undo and redo of Tim's changes, see history.go.
	hist history
	// joined is what Joined says.
	joined int
	// restoredBackup says opening put a backup in place, and
	// restoreAside where a waiting one that could not be read was set
	// aside, see RestoredBackup.
	restoredBackup bool
	restoreAside   string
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
	// A backup Tim chose to restore waits to be put in place, see
	// backup.go.
	taken, aside, err := takeRestore(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, FileName), texts: filepath.Join(dir, TextsName), judgements: filepath.Join(dir, JudgementsName), now: now}
	s.restoredBackup, s.restoreAside = taken, aside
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
	s.rebuilt, s.data.rebuilt = s.data.rebuilt, nil
	// The copy of the judgements first, since reading the texts may save,
	// and a save writes the copy as memory has it.
	restored, err := s.readJudgements()
	if err != nil {
		return nil, err
	}
	if err := s.readTexts(raw); err != nil {
		return nil, err
	}
	// The calls a restored backup counts are never fewer than those made,
	// see keepCalls.
	kept := taken && s.data.keepCalls(filepath.Join(dir, BeforeRestoreDir, FileName))
	if restored || kept || len(s.rebuilt) > 0 {
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	if s.joined = s.data.joinCopies(); s.joined > 0 {
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	s.data.readCutAgain()
	s.data.dateOld(s.now())
	return s, nil
}

// RestoredBackup says whether opening the file put a backup in place
// first, and where a waiting backup that could not be read was set aside,
// empty when none was.
func (s *Store) RestoredBackup() (bool, string) { return s.restoredBackup, s.restoreAside }

// Rebuilt are the people opening the file gave back to the round that
// rejected them, after a build without Round.Rejected dropped it.
func (s *Store) Rebuilt() []int64 { return s.rebuilt }

// Kept is how many judgements JudgementsName held when the file was
// opened.
func (s *Store) Kept() int { return s.kept }

// Restored is what opening the file brought back from JudgementsName.
func (s *Store) Restored() Restored { return s.restored }

// readJudgements gives back each person the judgement a build without
// judgements dropped, and the times of the last judgements, from
// JudgementsName. A judgement the one file holds wins, since only a build
// that knows judgements wrote it. Restored says what came back, and
// whether anything did, so Open saves. A copy that cannot be read is set
// aside rather than keep Tim from his file.
func (s *Store) readJudgements() (bool, error) {
	got, err := os.ReadFile(s.judgements)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}
	var f judgementsFile
	if err := json.Unmarshal(got, &f); err != nil {
		aside := s.judgements + ".unreadable"
		if err := os.Rename(s.judgements, aside); err != nil {
			return false, err
		}
		s.restored.Unreadable = aside
		return false, nil
	}
	s.kept, s.judgementsUnknown = len(f.Judgements), f.Unknown
	for _, p := range s.data.People {
		if j := f.Judgements[p.LinkedIn.URL]; j != nil && p.Judgement == nil && p.LinkedIn.URL != "" {
			p.Judgement = j
			keepOwnRejection(p)
			s.restored.People = append(s.restored.People, p.ID)
		}
	}
	if len(s.data.JudgeTimes) == 0 && len(f.JudgeTimes) > 0 {
		s.data.JudgeTimes, s.restored.Times = f.JudgeTimes, true
	}
	if len(s.restored.People) == 0 && !s.restored.Times {
		s.judged = bytes.TrimSpace(got)
		return false, nil
	}
	return true, nil
}

// judgementsOf is what JudgementsName holds of the data now.
func (d *Data) judgementsOf() judgementsFile {
	f := judgementsFile{Version: Version, Judgements: map[string]*Judgement{}, JudgeTimes: d.JudgeTimes}
	for _, p := range d.People {
		if p.Judgement != nil && p.LinkedIn.URL != "" {
			f.Judgements[p.LinkedIn.URL] = p.Judgement
		}
	}
	return f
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
	s.textsUnknown = texts.Unknown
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
	for _, p := range s.data.People {
		p.LinkedIn.Unknown = p.LinkedIn.Unknown.Without("text", "text_at")
	}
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
			p.LinkedIn.Text, p.LinkedIn.TextAt, p.LinkedIn.textUnknown = t.Text, t.At, t.Unknown
			if t.vocabulary != "" {
				p.LinkedIn.readPosts(t.Text)
				p.LinkedIn.vocabulary = t.vocabulary
			} else {
				p.LinkedIn.readText()
			}
		}
	}
}

// profileTexts are the texts of the people here now, by profile link.
func (d *Data) profileTexts() map[string]profileText {
	out := map[string]profileText{}
	for _, p := range d.People {
		if l := p.LinkedIn; l.Text != "" && l.URL != "" {
			out[l.URL] = profileText{Text: l.Text, At: l.TextAt, vocabulary: l.vocabulary, Unknown: l.textUnknown}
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
	p.LinkedIn.Text, p.LinkedIn.TextAt, p.LinkedIn.textUnknown = text, at, nil
	p.LinkedIn.readText()
	d.textsChanged = true
}

// fill makes the maps and lists that are missing, so the rest of the code
// never meets a nil map.
func (d *Data) fill() {
	d.Version = Version
	if d.Settings == nil {
		d.Settings = map[string]SettingValue{}
	}
	// A brief Tim saved on 2 December 2026 still asks for a verdict,
	// which judge.Format now asks for as answers to questions, so that part goes
	// and what he wrote about whom he looks for stays.
	if v, ok := d.Settings[JudgeBrief]; ok {
		var brief string
		if json.Unmarshal(v.Value, &brief) == nil {
			if i := strings.Index(brief, oldBriefAnswer); i > 0 {
				v.Value = json.RawMessage(mustJSON(strings.TrimSpace(brief[:i])))
				d.Settings[JudgeBrief] = v
			}
		}
	}
	// A build without Round.Rejected saves the file without it, as
	// pull request 150 did with the round of 2 December 2026 five
	// minutes after Tim pasted it. Then whom the round rejected would
	// count as rejected by Tim himself, in Compare and as the model's
	// examples, and Take back would no longer open them. Its reject
	// lines still name them: whom they name that is rejected now, not
	// connected and not rejected by another round, the round rejected.
	// Once, for a round without Recorded, which such a build drops too,
	// so a round that rejected nobody never claims whom Tim rejects
	// later. Rebuilt says whom, for the log.
	for _, r := range d.Rounds {
		if r.Recorded {
			continue
		}
		r.Recorded = true
		if len(r.Rejected) > 0 || !r.TakenBack.IsZero() {
			continue
		}
		rt, err := ReadRound(r.Text)
		if err != nil {
			continue
		}
		for _, id := range rt.Reject {
			if p := d.Person(id); p != nil && !p.Connected && p.LinkedIn.Review == "rejected" && !d.RoundRejected(id) {
				r.Rejected = append(r.Rejected, id)
				d.rebuilt = append(d.rebuilt, id)
			}
		}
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
	// new_days was how many days New showed someone. Since 6 December
	// 2026 New shows everyone open, so a value kept for it goes.
	delete(d.Settings, "new_days")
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
		if p.Decision == "kept" {
			p.Connected, p.ConnectedAt = true, p.DecidedAt
		}
		p.Decision, p.DecidedAt = "", time.Time{}
		// A rejection in the review is Tim's own, or a round's, and wins
		// over the model's no. Until 8 December 2026 this opened the
		// review again, for builds of pull request 151 before 2 December
		// 2026, 15:10, which kept the model's rejection there too. Every
		// open since did that, and it opened Tim's own rejection of
		// someone the model had turned down too.
		keepOwnRejection(p)
		// Builds of pull request 182 before 5 December 2026, 19:00,
		// rejected a judgement whose verdict was not no, for an age over
		// 40 or a low fit. The app's own rejection lives on the person
		// now, see AutoRejection, and CutLongTail cuts again whom it
		// still holds for, with why.
		if j := p.Judgement; j != nil && j.Rejected && !j.TakenBack && j.Verdict != No {
			j.Rejected = false
		}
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
	s.data.stampRejected(s.now())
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
		if err := write(s.texts, textsFile{Version: Version, Texts: s.data.profileTexts(), Unknown: s.textsUnknown}, ""); err != nil {
			return err
		}
	}
	// The copy of the judgements, written before the one file like the
	// texts, and only when it changed.
	of := s.data.judgementsOf()
	of.Unknown = s.judgementsUnknown
	judged, err := json.Marshal(of)
	if err != nil {
		return err
	}
	if !bytes.Equal(judged, s.judged) {
		if err := write(s.judgements, json.RawMessage(judged), ""); err != nil {
			return err
		}
		s.judged = judged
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
