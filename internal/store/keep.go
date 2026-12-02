package store

import "github.com/timmrkz/speakertrail/internal/keep"

// Every type in the app's file keeps the fields it does not know in its
// Unknown, and writes them back as they came, so a build made before a
// field existed never drops it. The build of #145 dropped three snoozes
// that way on 30 November 2026. See package keep, and
// TestEveryTypeKeepsWhatItDoesNotKnow, which fails for a type that
// forgets.

// retiredLinkedIn are the fields of a profile no build writes any more:
// its text, which moved to TextsName on 20 November 2026, see readTexts.
var retiredLinkedIn = []string{"text", "text_at"}

// UnmarshalJSON reads a Data and keeps what it does not know.
func (d *Data) UnmarshalJSON(raw []byte) (err error) {
	type plain Data
	d.Unknown, err = keep.Decode(raw, (*plain)(d))
	return err
}

// MarshalJSON writes a Data with what it did not know.
func (d Data) MarshalJSON() ([]byte, error) {
	type plain Data
	return keep.Encode((*plain)(&d), d.Unknown)
}

// UnmarshalJSON reads a Person and keeps what it does not know.
func (p *Person) UnmarshalJSON(raw []byte) (err error) {
	type plain Person
	p.Unknown, err = keep.Decode(raw, (*plain)(p))
	return err
}

// MarshalJSON writes a Person with what it did not know.
func (p Person) MarshalJSON() ([]byte, error) {
	type plain Person
	return keep.Encode((*plain)(&p), p.Unknown)
}

// UnmarshalJSON reads a LinkedIn and keeps what it does not know.
func (l *LinkedIn) UnmarshalJSON(raw []byte) (err error) {
	type plain LinkedIn
	l.Unknown, err = keep.Decode(raw, (*plain)(l), retiredLinkedIn...)
	return err
}

// MarshalJSON writes a LinkedIn with what it did not know.
func (l LinkedIn) MarshalJSON() ([]byte, error) {
	type plain LinkedIn
	return keep.Encode((*plain)(&l), l.Unknown)
}

// UnmarshalJSON reads a Signal and keeps what it does not know.
func (s *Signal) UnmarshalJSON(raw []byte) (err error) {
	type plain Signal
	s.Unknown, err = keep.Decode(raw, (*plain)(s))
	return err
}

// MarshalJSON writes a Signal with what it did not know.
func (s Signal) MarshalJSON() ([]byte, error) {
	type plain Signal
	return keep.Encode((*plain)(&s), s.Unknown)
}

// UnmarshalJSON reads a Sighting and keeps what it does not know.
func (s *Sighting) UnmarshalJSON(raw []byte) (err error) {
	type plain Sighting
	s.Unknown, err = keep.Decode(raw, (*plain)(s))
	return err
}

// MarshalJSON writes a Sighting with what it did not know.
func (s Sighting) MarshalJSON() ([]byte, error) {
	type plain Sighting
	return keep.Encode((*plain)(&s), s.Unknown)
}

// UnmarshalJSON reads a Search and keeps what it does not know.
func (s *Search) UnmarshalJSON(raw []byte) (err error) {
	type plain Search
	s.Unknown, err = keep.Decode(raw, (*plain)(s))
	return err
}

// MarshalJSON writes a Search with what it did not know.
func (s Search) MarshalJSON() ([]byte, error) {
	type plain Search
	return keep.Encode((*plain)(&s), s.Unknown)
}

// UnmarshalJSON reads a Run and keeps what it does not know.
func (r *Run) UnmarshalJSON(raw []byte) (err error) {
	type plain Run
	r.Unknown, err = keep.Decode(raw, (*plain)(r))
	return err
}

// MarshalJSON writes a Run with what it did not know.
func (r Run) MarshalJSON() ([]byte, error) {
	type plain Run
	return keep.Encode((*plain)(&r), r.Unknown)
}

// UnmarshalJSON reads a Read and keeps what it does not know.
func (r *Read) UnmarshalJSON(raw []byte) (err error) {
	type plain Read
	r.Unknown, err = keep.Decode(raw, (*plain)(r))
	return err
}

// MarshalJSON writes a Read with what it did not know.
func (r Read) MarshalJSON() ([]byte, error) {
	type plain Read
	return keep.Encode((*plain)(&r), r.Unknown)
}

// UnmarshalJSON reads a Check and keeps what it does not know.
func (c *Check) UnmarshalJSON(raw []byte) (err error) {
	type plain Check
	c.Unknown, err = keep.Decode(raw, (*plain)(c))
	return err
}

// MarshalJSON writes a Check with what it did not know.
func (c Check) MarshalJSON() ([]byte, error) {
	type plain Check
	return keep.Encode((*plain)(&c), c.Unknown)
}

// UnmarshalJSON reads a Exclusion and keeps what it does not know.
func (e *Exclusion) UnmarshalJSON(raw []byte) (err error) {
	type plain Exclusion
	e.Unknown, err = keep.Decode(raw, (*plain)(e))
	return err
}

// MarshalJSON writes a Exclusion with what it did not know.
func (e Exclusion) MarshalJSON() ([]byte, error) {
	type plain Exclusion
	return keep.Encode((*plain)(&e), e.Unknown)
}

// UnmarshalJSON reads a Round and keeps what it does not know.
func (r *Round) UnmarshalJSON(raw []byte) (err error) {
	type plain Round
	r.Unknown, err = keep.Decode(raw, (*plain)(r))
	return err
}

// MarshalJSON writes a Round with what it did not know.
func (r Round) MarshalJSON() ([]byte, error) {
	type plain Round
	return keep.Encode((*plain)(&r), r.Unknown)
}

// UnmarshalJSON reads a PointsLine and keeps what it does not know.
func (l *PointsLine) UnmarshalJSON(raw []byte) (err error) {
	type plain PointsLine
	l.Unknown, err = keep.Decode(raw, (*plain)(l))
	return err
}

// MarshalJSON writes a PointsLine with what it did not know.
func (l PointsLine) MarshalJSON() ([]byte, error) {
	type plain PointsLine
	return keep.Encode((*plain)(&l), l.Unknown)
}

// UnmarshalJSON reads a DraftTime and keeps what it does not know.
func (t *DraftTime) UnmarshalJSON(raw []byte) (err error) {
	type plain DraftTime
	t.Unknown, err = keep.Decode(raw, (*plain)(t))
	return err
}

// MarshalJSON writes a DraftTime with what it did not know.
func (t DraftTime) MarshalJSON() ([]byte, error) {
	type plain DraftTime
	return keep.Encode((*plain)(&t), t.Unknown)
}

// UnmarshalJSON reads a Where and keeps what it does not know.
func (w *Where) UnmarshalJSON(raw []byte) (err error) {
	type plain Where
	w.Unknown, err = keep.Decode(raw, (*plain)(w))
	return err
}

// MarshalJSON writes a Where with what it did not know.
func (w Where) MarshalJSON() ([]byte, error) {
	type plain Where
	return keep.Encode((*plain)(&w), w.Unknown)
}

// UnmarshalJSON reads a SettingValue and keeps what it does not know.
func (v *SettingValue) UnmarshalJSON(raw []byte) (err error) {
	type plain SettingValue
	v.Unknown, err = keep.Decode(raw, (*plain)(v))
	return err
}

// MarshalJSON writes a SettingValue with what it did not know.
func (v SettingValue) MarshalJSON() ([]byte, error) {
	type plain SettingValue
	return keep.Encode((*plain)(&v), v.Unknown)
}
