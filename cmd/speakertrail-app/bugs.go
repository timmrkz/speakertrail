package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"
)

// Bugs, at the foot of the sidebar: Report a Problem in a window of its
// own, one at a time, so Tim can talk about a problem while he goes
// through it in the app. What he writes and the pictures he attaches are
// a draft, kept in the app's folder until a report is made from it, so
// closing the window loses nothing, and neither does the app crashing,
// which may be the problem being reported. Ported from FrameFairy's
// bugs.go, with its screen recordings, see recording.go. Its bound calls
// are routes here, see report_api.go, and docs/LOGGING.md.

// How many pictures and recordings a report takes, and how big a file each
// may be. They are meant for screenshots, which a Mac's screen makes at a
// few MB, and short screen recordings, see recording.go.
const (
	picturesMax     = 10
	pictureBytesMax = 10 << 20
	// The most pixels a picture may say it has before it is decoded, a
	// little over two 6K screens, so a file that claims a picture of a
	// thousand times the memory is turned away without being read.
	picturePixelsMax = 50_000_000
	// The same for a picture of sixteen bits a colour, which takes twice
	// the memory a pixel.
	picturePixelsDeepMax = 20_000_000
)

// ReportPicture is one picture attached to a report, known by its id.
type ReportPicture struct {
	ID string `json:"id"`
	// The file it came from, without its folder, for the tile's title.
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// The ending a screen recording is kept under, "" for a picture. A
	// recording is kept as it came, with no picture of its own and no
	// size, see recording.go.
	Recording string `json:"recording,omitempty"`
	// Removed by the person, kept a while so it can be put back. A removed
	// picture goes in no report and counts toward no limit.
	Removed bool `json:"removed,omitempty"`
}

// ReportDraft is a report before it is made: what the person wrote and the
// pictures they attached, in the order they came.
type ReportDraft struct {
	Text string `json:"text"`
	// Pictures are the pictures and recordings, in the order they came,
	// the removed ones too, marked, while they can be put back.
	Pictures []ReportPicture `json:"pictures"`
	// Attached is how many of them are not removed.
	Attached int `json:"attached"`
	// People says the report takes People along, see store.Shared.
	People bool `json:"people"`
	// Why some of the pictures given last were left out. Said once, with
	// the answer to what gave them, and never kept.
	Error string `json:"error,omitempty"`
}

// draftFile is the draft as it is kept, with the removed pictures and the
// number the next picture gets.
type draftFile struct {
	Text     string          `json:"text"`
	Pictures []ReportPicture `json:"pictures"`
	Next     int             `json:"next"`
	People   bool            `json:"people,omitempty"`
}

// reporting is the report window and its draft.
type reporting struct {
	mu sync.Mutex
	// files is where the draft is read and written, the real disk in the
	// app. Read under mu, since a test hands in other files as it runs.
	files afero.Fs
	// Where the draft is kept: draft.json and the pictures beside it.
	dir    string
	draft  draftFile
	loaded bool
	// fromToast is set while the window holds a report a toast's Report
	// started, see ReportAbout. The draft written before it waits in
	// aside.json until the window closes.
	fromToast bool
	// The open window: front brings it forward and shut closes it, both
	// nil while there is none.
	front, shut func()
	// making is set while a window is being made, and made counts the
	// windows made, so the one that closes is known, see open.
	making bool
	made   int
	// Why the window is being closed, when the app closes it, for the log.
	closing string
	// make makes the window, which calls closed once it is gone, and
	// gives what brings it forward and what closes it. Set by main.go.
	make func(closed func()) (front, shut func())
	// told says to the app's window whether the report window is open,
	// and said tells the report window what became of files dropped on
	// it. Both are events in the app.
	told func(open bool)
	said func(ReportDraft)
	// pick asks for pictures and recordings in the system's open box.
	pick func() ([]string, error)
	// stop drops the recording the window had going, once the window is
	// gone, CancelListening. Set by main.go.
	stop func()
	// decoding is told each time a picture handed to the report is about
	// to be decoded. A test hands in its own, to hold a
	// decode and see that nothing waits on it.
	decoding func()
}

func newReporting(files afero.Fs, dir string) *reporting {
	return &reporting{files: files, dir: dir}
}

// OpenReport opens the report window, or brings it forward when it is open
// already, with how Tim asked for it.
func (r *reporting) OpenReport(how string) {
	r.open(how)
}

// ReportAbout opens Report a Problem from the Report button of a toast, as
// a report of its own with only the toast's words in it. The draft written
// before waits aside, and comes back when the window closes, while the
// toast's report is let go, sent or not. Tim pressed Report on two toasts,
// closed the window between them, and found both in one report, after
// his own words. There is one report at a time: while the window is open,
// its Report buttons are greyed out, and a click that comes anyway only
// brings the window forward and writes nothing into the report being
// written. Issue #311, and Tim's asks of 13 November 2026.
func (r *reporting) ReportAbout(text string) {
	r.mu.Lock()
	if r.front == nil && !r.making {
		r.load()
		if err := r.setAside(); err != nil {
			theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the draft was not set aside for a toast's report")
		} else {
			r.fromToast = true
			r.draft = draftFile{Text: cut(text, reportWordsMax), Pictures: []ReportPicture{}, Next: r.draft.Next}
			if err := r.keep(); err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the text from a toast was not kept")
			}
		}
	}
	r.mu.Unlock()
	r.open("toast")
}

// setAside writes the draft to aside.json, where it waits while a toast's
// report is written. The file is there for as long as that report is, so
// an app that ends with it open finds its draft again, see load.
func (r *reporting) setAside() error {
	if err := r.files.MkdirAll(r.dir, 0o700); err != nil {
		return err
	}
	if r.draft.Pictures == nil {
		r.draft.Pictures = []ReportPicture{}
	}
	body, _ := json.MarshalIndent(r.draft, "", "  ")
	return writeAtomic(r.files, filepath.Join(r.dir, "aside.json"), body)
}

// takeBack lets go of a toast's report, its pictures with it, and brings
// back the draft that waited in aside.json. Called with r.mu held.
func (r *reporting) takeBack() {
	r.fromToast = false
	path := filepath.Join(r.dir, "aside.json")
	data, err := afero.ReadFile(r.files, path)
	if err != nil {
		return
	}
	var aside draftFile
	if json.Unmarshal(data, &aside) != nil {
		aside = draftFile{}
	}
	kept := map[string]bool{}
	for _, p := range aside.Pictures {
		kept[p.ID] = true
	}
	for _, p := range r.draft.Pictures {
		// An id is a file's name in the draft's folder, so only one that
		// looks like an id is let go, see load.
		if !kept[p.ID] && pictureID.MatchString(p.ID) {
			r.forget(p)
		}
	}
	// The next picture's number goes on from both, so no picture of the
	// draft is ever written over.
	aside.Next = max(aside.Next, r.draft.Next)
	r.draft = aside
	if err := r.keep(); err != nil {
		theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the draft set aside was not brought back")
		return
	}
	_ = r.files.Remove(path)
	theLog.line(zerolog.InfoLevel, "report").Int("characters", utf8.RuneCountInString(aside.Text)).Msg("the toast's report was let go, and the draft before it is back")
}

// ReportWindowOpen says whether the report window is open, for Bugs in the
// sidebar to show.
func (r *reporting) ReportWindowOpen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.front != nil
}

func (r *reporting) open(how string) {
	r.mu.Lock()
	if front := r.front; front != nil {
		r.mu.Unlock()
		theLog.line(zerolog.InfoLevel, "report").Str("how", how).Msg("the report window is brought forward")
		front()
		return
	}
	// Wails runs each call on a goroutine of its own, so a double-click on
	// Bugs asks twice at once. The window is marked as being made before
	// the lock is let go, and the second ask leaves it to the first, which
	// brings it forward as it opens.
	if r.making || r.make == nil {
		r.mu.Unlock()
		return
	}
	r.making = true
	r.made++
	which, makeIt := r.made, r.make
	r.mu.Unlock()
	theLog.line(zerolog.InfoLevel, "report").Str("how", how).Msg("the report window opens")
	// Whether this window is gone, kept under r.mu. It can go before make
	// returns, and then it is never taken for open.
	gone := false
	var once sync.Once
	front, shut := makeIt(func() {
		once.Do(func() { r.closed(which, &gone) })
	})
	r.mu.Lock()
	r.making = false
	// Read once, under the lock: closed writes it under the lock too.
	open := !gone
	if open {
		r.front, r.shut = front, shut
	}
	r.mu.Unlock()
	if open && r.told != nil {
		r.told(true)
	}
}

// closed is what happens once the window numbered which is gone, by its
// red button, Cmd+W, a report or the app's window closing.
func (r *reporting) closed(which int, gone *bool) {
	r.mu.Lock()
	*gone = true
	// Only the window that is open lets go of it, never one before it.
	if r.made == which {
		r.front, r.shut = nil, nil
	}
	how := r.closing
	r.closing = ""
	if r.made == which && r.fromToast {
		r.takeBack()
	}
	r.mu.Unlock()
	if how == "" {
		how = "window"
	}
	theLog.line(zerolog.InfoLevel, "report").Str("how", how).Msg("the report window closed")
	// A recording is the window's, and goes with it. Tim closed the window
	// with Cmd+W while he talked, and the recording ran on: the next
	// window took it up again, and every word he had said came back grey
	// into the text the draft had kept, with the cursor somewhere in it.
	// What was written down is in the draft already.
	if r.stop != nil {
		r.stop()
	}
	if r.told != nil {
		r.told(false)
	}
}

// closeWindow closes the report window, with why: "report" once a report
// is made from it, "app" when the app's own window closes, since a report
// window left alone would keep the app running with nothing to work in.
func (r *reporting) closeWindow(how string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	shut := r.shut
	if shut != nil {
		r.closing = how
	}
	r.mu.Unlock()
	if shut != nil {
		shut()
	}
}

// The report window's size, in points, and the least it may be.
const (
	reportWidth, reportHeight       = 560, 640
	reportMinWidth, reportMinHeight = 440, 480
	// The room between the app's window and the report window beside it.
	reportBeside = 16
)

// beside is where the report window opens: to the right of the app's
// window where the screen has room, otherwise over the middle of it, and
// always inside the screen's work area.
func beside(app, work image.Rectangle, w, h int) image.Point {
	at := image.Pt(app.Max.X+reportBeside, app.Min.Y)
	if at.X+w > work.Max.X {
		at = image.Pt(app.Min.X+(app.Dx()-w)/2, app.Min.Y+(app.Dy()-h)/2)
	}
	at.X = max(work.Min.X, min(at.X, work.Max.X-w))
	at.Y = max(work.Min.Y, min(at.Y, work.Max.Y-h))
	return at
}

// ReportDraft gives the draft: what was written and the pictures attached.
func (r *reporting) ReportDraft() ReportDraft {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.shown("")
}

// SaveReportText keeps what is written in the report's field, as it
// changes.
func (r *reporting) SaveReportText(text string) error {
	text = cut(text, reportWordsMax)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	if r.draft.Text == text {
		return nil
	}
	r.draft.Text = text
	return r.keep()
}

// TakePeople says whether the report takes People along. It is off in
// every new draft, so People go only in a report they were switched on
// for.
func (r *reporting) TakePeople(on bool) ReportDraft {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	if r.draft.People == on {
		return r.shown("")
	}
	r.draft.People = on
	theLog.line(zerolog.InfoLevel, "report").Bool("people", on).Msg("whether the report takes People along changed")
	if err := r.keep(); err != nil {
		return r.shown(sentence(err.Error()))
	}
	return r.shown("")
}

// takesPeople says whether the report takes People along.
func (r *reporting) takesPeople() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	return r.draft.People
}

// AttachPictures asks for pictures and recordings in the system's open box and attaches
// them. Cancelled, it attaches nothing and says nothing.
func (r *reporting) AttachPictures() ReportDraft {
	pick := r.pick
	if pick == nil {
		return r.ReportDraft()
	}
	paths, err := pick()
	if err != nil {
		d := r.ReportDraft()
		d.Error = sentence(err.Error())
		return d
	}
	return r.attachFiles("picked", paths)
}

// AttachPasted attaches a picture or a recording pasted into the
// report's field, its bytes in base64, the way the window has them.
func (r *reporting) AttachPasted(name, data string) ReportDraft {
	if base64.StdEncoding.DecodedLen(len(data)) > pictureBytesMax+3 {
		return r.attach("pasted", []handed{{name: name, err: errTooBig}})
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		err = errNotKept
	}
	return r.attach("pasted", []handed{{name: name, data: b, err: err}})
}

// PastedTooBig turns away a paste too big to be read, by its name.
func (r *reporting) PastedTooBig(name string) ReportDraft {
	if name == "" {
		name = "Pasted file"
	}
	return r.attach("pasted", []handed{{name: name, err: errTooBig}})
}

// RemovePicture removes a picture or a recording from the draft. It can
// be put back.
func (r *reporting) RemovePicture(id string) ReportDraft {
	return r.markPicture(id, true)
}

// PutBackPicture puts a removed picture back where it was.
func (r *reporting) PutBackPicture(id string) ReportDraft {
	return r.markPicture(id, false)
}

// ClearReport empties the draft, what was written and every picture and
// recording, once Clear has asked first. The pictures are removed the way
// the bin removes one, so Cmd+Z in the window puts them back with
// PutBackPicture, and the app's copies go at the next start or the next
// report. Never the files they were handed over from. Issue #415.
func (r *reporting) ClearReport() ReportDraft {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	n := r.count()
	for i := range r.draft.Pictures {
		r.draft.Pictures[i].Removed = true
	}
	theLog.line(zerolog.InfoLevel, "report").Int("characters", utf8.RuneCountInString(r.draft.Text)).Int("pictures", n).Msg("the report was cleared")
	r.draft.Text = ""
	if err := r.keep(); err != nil {
		return r.shown(sentence(err.Error()))
	}
	return r.shown("")
}

func (r *reporting) markPicture(id string, removed bool) ReportDraft {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	i := slices.IndexFunc(r.draft.Pictures, func(p ReportPicture) bool { return p.ID == id })
	if i < 0 {
		return r.shown("")
	}
	if !removed && r.count() >= picturesMax {
		return r.shown(fmt.Sprintf("A report takes %d pictures and recordings at most", picturesMax))
	}
	r.draft.Pictures[i].Removed = removed
	what := "a picture"
	if r.draft.Pictures[i].Recording != "" {
		what = "a recording"
	}
	how := what + " was put back"
	if removed {
		how = what + " was removed"
	}
	theLog.line(zerolog.InfoLevel, "report").Str("picture", id).Msg(how)
	if err := r.keep(); err != nil {
		return r.shown(sentence(err.Error()))
	}
	return r.shown("")
}

// dropped attaches files dropped on the report window and tells the window.
func (r *reporting) dropped(files []string) {
	d := r.attachFiles("drop", files)
	if r.said != nil {
		r.said(d)
	}
}

// handed is a picture or a recording handed to the report, with why it
// could not be read.
type handed struct {
	name string
	data []byte
	err  error
}

var errTooBig = fmt.Errorf("is bigger than %d MB", pictureBytesMax>>20)

// attachFiles reads the files given and attaches them. The picker, a drop
// and a paste all end in attach, so they decide the same things the same
// way.
func (r *reporting) attachFiles(how string, paths []string) ReportDraft {
	var all []handed
	for _, p := range paths {
		g := handed{name: filepath.Base(p)}
		g.data, g.err = readSmall(p)
		all = append(all, g)
	}
	return r.attach(how, all)
}

// readSmall reads a picture the person picked, from the real disk, where
// the system's box and a drop find it, refusing one too big to be a
// screenshot before it reads it.
func readSmall(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not be read")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errNotKept
	}
	if info.Size() > pictureBytesMax {
		return nil, errTooBig
	}
	return io.ReadAll(io.LimitReader(f, pictureBytesMax+1))
}

// attach attaches the pictures it can, in order, and says why it left out
// the others. The pictures are decoded and written again before the
// draft is taken, half a second for a 5K screenshot, so a drop of ten
// keeps nobody waiting: not Bugs, not the window closing, not the text
// being kept as it is typed.
func (r *reporting) attach(how string, all []handed) ReportDraft {
	type read struct {
		name string
		pic  ReportPicture
		body []byte
		err  error
	}
	got := make([]read, len(all))
	for i, g := range all {
		got[i].name = tidyName(g.name)
		got[i].pic, got[i].body, got[i].err = g.attachment(r.decoding)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	var why []string
	added := 0
	for i, g := range got {
		name, pic, err := g.name, g.pic, g.err
		if err == nil && r.count() >= picturesMax {
			err = fmt.Errorf("would be more than the %d pictures and recordings a report takes", picturesMax)
		}
		if err == nil {
			r.draft.Next++
			pic.ID = fmt.Sprintf("p%d", r.draft.Next)
			pic.Name = name
			if err = r.files.MkdirAll(r.dir, 0o700); err == nil {
				err = writeAtomic(r.files, filepath.Join(r.dir, pic.ID+"."+pic.ending()), g.body)
			}
			if err != nil {
				err = errors.New("could not be kept")
			}
		}
		if err != nil {
			why = append(why, name+" cannot be attached because it "+err.Error())
			theLog.line(zerolog.WarnLevel, "report").Str("how", how).Str("name", name).Int("bytes", len(all[i].data)).Err(err).Msg("a file was left out")
			continue
		}
		r.draft.Pictures = append(r.draft.Pictures, pic)
		added++
		what := "a picture was attached"
		if pic.Recording != "" {
			what = "a recording was attached"
		}
		theLog.line(zerolog.InfoLevel, "report").Str("how", how).Str("picture", pic.ID).Str("name", name).
			Int("bytes", len(all[i].data)).Int("width", pic.Width).Int("height", pic.Height).
			Str("recording", pic.Recording).Msg(what)
	}
	if added > 0 {
		if err := r.keep(); err != nil {
			why = append(why, sentence(err.Error()))
		}
	}
	// A reason starts with the name of the file, as it is written.
	return r.shown(strings.Join(why, ". "))
}

// attachment reads what was handed to the report: a picture, see picture,
// which it gives as a PNG, or a screen recording, which it gives as it
// came, see recording.go.
func (g handed) attachment(decoding func()) (ReportPicture, []byte, error) {
	if decoding == nil {
		decoding = func() {}
	}
	if g.err != nil {
		return ReportPicture{}, nil, g.err
	}
	if len(g.data) > pictureBytesMax {
		return ReportPicture{}, nil, errTooBig
	}
	if family := sniffRecording(g.data); family != "" {
		return ReportPicture{Recording: recordingEnding(family, g.name)}, g.data, nil
	}
	return g.picture(decoding)
}

// picture decodes a picture handed to the report and writes it again as a
// PNG of its pixels alone, so nothing else the file held, a photo's place
// or its camera, goes with a report.
func (g handed) picture(decoding func()) (ReportPicture, []byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(g.data))
	if err != nil || (format != "png" && format != "jpeg") {
		return ReportPicture{}, nil, errNotKept
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > picturePixelsMax {
		return ReportPicture{}, nil, errors.New("is too large a picture")
	}
	// Sixteen bits a colour takes twice the memory once decoded, so a flat
	// picture of that kind under 10 MB could swell the app by 400 MB.
	if deep(cfg.ColorModel) && cfg.Width*cfg.Height > picturePixelsDeepMax {
		return ReportPicture{}, nil, errors.New("is too large a picture")
	}
	decoding()
	var img image.Image
	if format == "png" {
		img, err = png.Decode(bytes.NewReader(g.data))
	} else {
		img, err = jpeg.Decode(bytes.NewReader(g.data))
	}
	if err != nil {
		return ReportPicture{}, nil, errors.New("could not be read as a picture")
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img); err != nil {
		return ReportPicture{}, nil, errors.New("could not be kept")
	}
	b := img.Bounds()
	return ReportPicture{Width: b.Dx(), Height: b.Dy()}, out.Bytes(), nil
}

// deep says whether a colour model keeps sixteen bits a colour.
func deep(m color.Model) bool {
	return m == color.RGBA64Model || m == color.NRGBA64Model || m == color.Gray16Model
}

// count is how many pictures the draft holds that are not removed.
func (r *reporting) count() int {
	n := 0
	for _, p := range r.draft.Pictures {
		if !p.Removed {
			n++
		}
	}
	return n
}

// shown is the draft as the window sees it, with why something given was
// left out. Removed pictures are in it, marked, in their place, so the
// window offers one back where it was without working out the order
// itself (#108, #109). Attached counts those not removed.
func (r *reporting) shown(why string) ReportDraft {
	r.load()
	d := ReportDraft{Text: r.draft.Text, Pictures: slices.Clone(r.draft.Pictures), People: r.draft.People, Error: why, Attached: r.count()}
	if d.Pictures == nil {
		d.Pictures = []ReportPicture{}
	}
	return d
}

// load reads the draft once, the first time it is asked for, and lets go
// of the pictures removed in an earlier run, whose time to be put back is
// long past.
func (r *reporting) load() {
	if r.loaded {
		return
	}
	r.loaded = true
	data, err := afero.ReadFile(r.files, filepath.Join(r.dir, "draft.json"))
	if err != nil {
		return
	}
	// The app ended while a toast's report was open: that report goes,
	// and the draft before it comes back.
	if _, err := r.files.Stat(filepath.Join(r.dir, "aside.json")); err == nil {
		var left draftFile
		if json.Unmarshal(data, &left) == nil {
			r.draft = left
		}
		r.takeBack()
		data, err = afero.ReadFile(r.files, filepath.Join(r.dir, "draft.json"))
		if err != nil {
			return
		}
	}
	var d draftFile
	if json.Unmarshal(data, &d) != nil {
		return
	}
	d.Text = cut(d.Text, reportWordsMax)
	var kept []ReportPicture
	for _, p := range d.Pictures {
		if !pictureID.MatchString(p.ID) {
			continue
		}
		if p.Recording != "" && !isRecordingEnding(p.Recording) {
			continue
		}
		if p.Removed {
			r.forget(p)
			continue
		}
		if _, err := r.files.Stat(filepath.Join(r.dir, p.ID+"."+p.ending())); err != nil {
			continue
		}
		p.Name = tidyName(p.Name)
		kept = append(kept, p)
		if len(kept) == picturesMax {
			break
		}
	}
	d.Pictures = kept
	r.draft = d
	if d.Text != "" || len(kept) > 0 {
		theLog.line(zerolog.InfoLevel, "report").Int("characters", utf8.RuneCountInString(d.Text)).Int("pictures", len(kept)).Msg("a draft of a report was kept from before")
	}
}

// keep writes the draft whole.
func (r *reporting) keep() error {
	if err := r.files.MkdirAll(r.dir, 0o700); err != nil {
		return fmt.Errorf("the draft could not be kept: %w", err)
	}
	if r.draft.Pictures == nil {
		r.draft.Pictures = []ReportPicture{}
	}
	body, _ := json.MarshalIndent(r.draft, "", "  ")
	if err := writeAtomic(r.files, filepath.Join(r.dir, "draft.json"), body); err != nil {
		return fmt.Errorf("the draft could not be kept: %w", err)
	}
	return nil
}

// pictureID is what an id of a picture looks like, which is all the
// preview route serves.
var pictureID = regexp.MustCompile(`^p[0-9]{1,9}$`)

// forget lets go of the file a picture or a recording is kept in. It is
// the app's own copy, never the file Tim handed over.
func (r *reporting) forget(p ReportPicture) {
	if p.Recording == "" || isRecordingEnding(p.Recording) {
		_ = r.files.Remove(filepath.Join(r.dir, p.ID+"."+p.ending()))
	}
}

// ending is the ending the file of a picture or a recording is kept
// under: "png" for a picture, which is always written again as one.
func (p ReportPicture) ending() string {
	if p.Recording != "" {
		return p.Recording
	}
	return "png"
}

// sentFile is a picture or a recording as it goes in a report: the
// ending it goes under, "png" for a picture, and its bytes.
type sentFile struct {
	ending string
	data   []byte
}

// reportPictures gives the pictures and recordings that go in a report,
// in order, and their ids, for clear.
func (r *reporting) reportPictures() (ids []string, files []sentFile) {
	if r == nil {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	for _, p := range r.draft.Pictures {
		if p.Removed {
			continue
		}
		if b, err := afero.ReadFile(r.files, filepath.Join(r.dir, p.ID+"."+p.ending())); err == nil {
			ids = append(ids, p.ID)
			files = append(files, sentFile{p.ending(), b})
		}
	}
	return ids, files
}

// clear lets go of the draft once a report is made from it, so the next
// report starts empty: the text, the pictures removed from it and the
// pictures that went into the report, by their ids. A picture dropped or
// pasted while the report was being made went into none, and stays as
// the start of the next.
func (r *reporting) clear(sent []string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	var kept []ReportPicture
	for _, p := range r.draft.Pictures {
		if p.Removed || slices.Contains(sent, p.ID) {
			r.forget(p)
			continue
		}
		kept = append(kept, p)
	}
	r.draft = draftFile{Pictures: kept, Next: r.draft.Next}
	_ = r.keep()
}

// servePicture answers the report window's preview of a picture, by its
// id alone, from the draft's folder and nowhere else, at
// /api/report/picture?id=p3.
func (r *reporting) servePicture(w http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	if r == nil || !pictureID.MatchString(id) {
		http.NotFound(w, req)
		return
	}
	r.mu.Lock()
	r.load()
	known := slices.ContainsFunc(r.draft.Pictures, func(p ReportPicture) bool { return p.ID == id })
	files := r.files
	r.mu.Unlock()
	if !known {
		http.NotFound(w, req)
		return
	}
	data, err := afero.ReadFile(files, filepath.Join(r.dir, id+".png"))
	if err != nil {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// writeAtomic replaces the file at path with body in one step as far as
// any reader is concerned: it is written beside it, flushed, and moved
// onto it. From FrameFairy's engine/fileio/write.go.
func writeAtomic(fsys afero.Fs, path string, body []byte) error {
	dir := filepath.Dir(path)
	tmp, err := afero.TempFile(fsys, dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(body)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = fsys.Rename(name, path)
	}
	if err != nil {
		_ = fsys.Remove(name)
		return err
	}
	if d, err := fsys.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// errNotKept is a file left out because it is neither a picture nor a
// recording the app can read.
var errNotKept = errors.New("is not a picture or a screen recording")
