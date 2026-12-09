package main

// The two sounds of dictation: two short notes going up when the
// microphone is open and what is said is written down, and the same two
// going down when it stops. The user asked for them, so a person who talks
// while looking at the workspace hears that dictation runs without
// looking at the report window. macOS Dictation, Siri and the Google
// Assistant do the same, so the pair is read as on and off without having
// been learnt. They are two soft sine notes a fifth apart, short and
// quiet, made here rather than played from a file, so nothing ships with
// the app for them.
//
// Ported from FrameFairy's chime.go, which the window's lib/chime.ts was
// ported from before. The app plays them, on the speakers the system
// chose, once the microphone has handed over its first sound that is not
// silence, and not the window. Bluetooth
// headphones that record go over to another way of carrying sound as
// their microphone opens, and the window's start sound, played on the way
// they had before, was lost in that change on the user's Mac, while the
// stop sound, played on the way the microphone held, was heard. A sound
// that waits for the microphone's first sound goes out on the way the
// microphone holds open, and the stop sound plays before the microphone
// is let go of, for the same reason. See FrameFairy's
// docs/decisions/2026-12-05-the-app-plays-the-sounds-of-dictation.md.
//
// Unlike FrameFairy's, the speakers are an audio queue of AudioToolbox,
// see systemSpeakers in microphone_darwin.go, not miniaudio, issue #177.
// The stop sound of a dictation that stopped by itself is louder, see
// chimeAlone, issue #95. And a sound is followed by chimeTail of silence
// before its speakers close, since an audio queue still holds the last
// blocks it was given when they are filled.
//
// Tim found Speaker Trail's dictation worse than FrameFairy's through
// Bluetooth headphones (9 December 2026). The window played the start
// sound as soon as the microphone was open, and the headphones hand over
// silence for about a second after that while they change over, so the
// first words said after the sound were never recorded.

import (
	"math"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/timmrkz/speakertrail/internal/speech"
)

// The notes, in Hz, E5 and B5, how long each sounds and how long after
// the first the second starts, in seconds, how loud, as a gain, quiet
// beside a voice and a tone the speech model writes nothing down for if
// the microphone picks it up, how long a note takes to reach that, and
// the gain it falls to by its end, so it rings rather than clicks.
const (
	chimeLow   = 659.26
	chimeHigh  = 987.77
	chimeNote  = 0.11
	chimeNext  = 0.075
	chimeLoud  = 0.12
	chimeRise  = 0.008
	chimeQuiet = 0.0001
	// chimeAlone is how loud the stop sound is when dictation stopped by
	// itself, about 10 dB above chimeLoud. The person did not press Stop
	// and may be talking, and on 21 November 2026 Tim did not hear the
	// quiet one over his voice, issue #95.
	chimeAlone = 0.4
)

// chimeTail is how much silence follows a sound before its speakers
// close, in samples: more than the three blocks of 20 ms an audio queue
// holds, see systemSpeakers.
const chimeTail = speech.SampleRate / 10

var (
	startSound = chimePair(chimeLoud, chimeLow, chimeHigh)
	stopSound  = chimePair(chimeLoud, chimeHigh, chimeLow)
	aloneSound = chimePair(chimeAlone, chimeHigh, chimeLow)
)

// chimePair writes the two notes into one sound, the second chimeNext
// after the first, so the pair plays whole and in order, at most as loud
// as top.
func chimePair(top float64, notes ...float64) []float32 {
	rate := float64(speech.SampleRate)
	out := make([]float32, int(math.Ceil((chimeNext+chimeNote)*rate)))
	for n, f := range notes {
		from := int(math.Round(float64(n) * chimeNext * rate))
		for i := 0; float64(i) < chimeNote*rate && from+i < len(out); i++ {
			t := float64(i) / rate
			loud := top * t / chimeRise
			if t >= chimeRise {
				loud = top * math.Pow(chimeQuiet/top, (t-chimeRise)/(chimeNote-chimeRise))
			}
			out[from+i] += float32(loud * math.Sin(2*math.Pi*f*t))
		}
	}
	return out
}

// sound logs the sound of dictation named what once it has played, and
// nothing when it was not played.
func (r *recording) sound(what string, played <-chan bool) {
	r.running.Go(func() {
		if <-played {
			r.line(zerolog.DebugLevel).Str("sound", what).
				Dur("after", time.Since(r.started).Round(time.Millisecond)).Msg("a sound of dictation played")
		}
	})
}

// chimeLast is how long a sound may take to play at most, for speakers
// that have gone. The sounds are under a fifth of a second.
const chimeLast = time.Second

// speakers opens the speakers the system chose. fill is called for every
// block they play, one call after the other, with the block to fill,
// until close.
type speakers interface {
	open(fill func(block []float32)) (close func(), err error)
}

// chimes plays the sounds of one microphone. Each waits for the sound
// asked before it and for the microphone's first sound, and plays on
// speakers opened for it alone and closed once it has played. Nothing is
// shared with the speakers while they play but the sound.
type chimes struct {
	speakers speakers
	// live is closed once the microphone hands over its first sound that
	// is not silence, or is halted, whichever comes first.
	live     chan struct{}
	liveOnce sync.Once
	// Behind mu: whether the microphone handed over a sound before it was
	// halted, whether it was halted, and what is closed once the sound
	// asked for last is over.
	mu             sync.Mutex
	picked, halted bool
	last           chan struct{}
	playing        sync.WaitGroup
}

func newChimes(s speakers) *chimes {
	return &chimes{speakers: s, live: make(chan struct{})}
}

// took is what the microphone handed over. A Bluetooth headset hands
// over silence while it changes over to carry the microphone, and a
// sound played then is lost, so only a sound that is not silence says
// the microphone is live.
func (c *chimes) took(samples []float32) {
	if len(samples) == 0 || silent(samples) {
		return
	}
	c.liveOnce.Do(func() {
		c.mu.Lock()
		c.picked = !c.halted
		c.mu.Unlock()
		close(c.live)
	})
}

// chime plays sound once the microphone has picked up its first sound and
// the sound before it is over. It says true once the sound has been
// played whole, false when it was not, because the microphone was halted
// before it picked up anything, or the speakers failed or went.
func (c *chimes) chime(sound []float32) <-chan bool {
	played := make(chan bool, 1)
	c.mu.Lock()
	if c.halted {
		c.mu.Unlock()
		played <- false
		return played
	}
	before, over := c.last, make(chan struct{})
	c.last = over
	c.playing.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.playing.Done()
		defer close(over)
		if before != nil {
			<-before
		}
		<-c.live
		c.mu.Lock()
		picked := c.picked
		c.mu.Unlock()
		played <- picked && c.play(sound)
	}()
	return played
}

// play plays sound on speakers of its own, and chimeTail of silence after
// it, and closes them once it has played, or after chimeLast.
func (c *chimes) play(sound []float32) bool {
	done := make(chan struct{})
	at, end := 0, len(sound)+chimeTail
	shut, err := c.speakers.open(func(block []float32) {
		n := copy(block, sound[min(at, len(sound)):])
		clear(block[n:])
		was := at
		at = min(at+len(block), end)
		if was < end && at == end {
			close(done)
		}
	})
	if err != nil {
		theLog.line(zerolog.WarnLevel, "listen").Err(err).Msg("the speakers could not start, so dictation makes no sound")
		return false
	}
	defer shut()
	select {
	case <-done:
		return true
	case <-time.After(chimeLast):
		return false
	}
}

// halt plays no sound asked for from now on, and none asked for before
// when the microphone never picked up a sound.
func (c *chimes) halt() {
	c.mu.Lock()
	c.halted = true
	c.mu.Unlock()
	c.liveOnce.Do(func() { close(c.live) })
}

// wait returns once every sound asked for is over. Only after halt, so
// no sound is asked for while it waits.
func (c *chimes) wait() {
	c.playing.Wait()
}
