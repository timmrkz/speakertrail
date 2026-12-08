package shapes

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type state string

const (
	going   state = "going"
	stopped state = "stopped"
)

type inner struct {
	At   time.Time  `json:"at"`
	When *time.Time `json:"when"`
}

type base struct {
	ID int64 `json:"id"`
}

// shadow has a field the struct it is in names again, which wins.
type shadow struct {
	Name int `json:"name"`
	Deep int `json:"deep"`
}

type outer struct {
	base
	shadow
	Name     string            `json:"name"`
	Hidden   string            `json:"-"`
	quiet    string            // left out, as encoding/json does
	Plain    bool              // no tag, named as in Go
	Maybe    *inner            `json:"maybe"`
	Left     *int64            `json:"left,omitempty"`
	List     []inner           `json:"list"`
	Ptrs     []*int            `json:"ptrs"`
	Counts   map[string]int    `json:"counts"`
	ByID     map[int64]string  `json:"by_id"`
	State    state             `json:"state"`
	Kind     string            `json:"kind" ts:"'a' | 'b'"`
	Value    json.RawMessage   `json:"value"`
	Bytes    []byte            `json:"bytes"`
	Big      int64             `json:"big,string"`
	Inline   struct{ X int }   `json:"inline"`
	Odd      string            `json:"odd-name"`
	Any      any               `json:"any"`
	Seconds  float64           `json:"seconds,omitzero"`
	Optional map[string]string `json:"optional,omitempty"`
}

// Every field comes out as encoding/json writes it: named by its tag,
// left out by - or when unexported, flattened when embedded, optional
// with omitempty, null where a pointer may be nil, and a named type by
// its name in the window.
func TestAShapeIsWhatEncodingJSONWrites(t *testing.T) {
	got, err := TypeScript([]Shape{Of[outer]("Outer"), Of[inner]("Inner"), Union("State", going, stopped)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `
// internal/shapes.inner
export interface Inner {
  at: string
  when: string | null
}

// internal/shapes.outer
export interface Outer {
  id: number
  deep: number
  name: string
  Plain: boolean
  maybe: Inner | null
  left?: number
  list: Inner[]
  ptrs: (number | null)[]
  counts: Record<string, number>
  by_id: Record<number, string>
  state: State
  kind: 'a' | 'b'
  value: Json
  bytes: string
  big: string
  inline: { X: number }
  'odd-name': string
  any: unknown
  seconds?: number
  optional?: Record<string, string>
}

// internal/shapes.state
export type State = 'going' | 'stopped'
`
	if !strings.HasSuffix(string(got), want) {
		t.Errorf("got\n%s\nwant it to end with\n%s", got, want)
	}
}

// The events come out as their names and what each carries.
func TestEventsSayWhatTheyCarry(t *testing.T) {
	got, err := TypeScript([]Shape{Of[inner]("Inner")}, []Event{{Key: "appLog", Name: "applog", Data: Of[inner]("").Type}, {Key: "reportWindow", Name: "report-window", Data: Of[bool]("").Type}})
	if err != nil {
		t.Fatal(err)
	}
	want := `export const AppEvent = {
  appLog: 'applog',
  reportWindow: 'report-window',
} as const

// What each event carries.
export interface AppEventData {
  applog: Inner
  'report-window': boolean
}
`
	if !strings.HasSuffix(string(got), want) {
		t.Errorf("got\n%s\nwant it to end with\n%s", got, want)
	}
}

type custom1 struct{}

func (custom1) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type holder struct {
	C custom1 `json:"c"`
}

type tagged struct {
	C custom1 `json:"c" ts:"Record<string, string[]>"`
}

// Nothing goes out without a name: a struct the shapes do not name, a type
// that writes its own JSON with no ts tag, and a name or type given twice
// are refused.
func TestWhatHasNoNameIsRefused(t *testing.T) {
	for _, c := range []struct {
		why    string
		shapes []Shape
	}{
		{"a struct with no name", []Shape{Of[outer]("Outer")}},
		{"its own JSON", []Shape{Of[holder]("Holder")}},
		{"a name twice", []Shape{Of[inner]("Inner"), Of[base]("Inner")}},
		{"a type twice", []Shape{Of[inner]("Inner"), Of[inner]("Other")}},
	} {
		if _, err := TypeScript(c.shapes, nil); err == nil {
			t.Errorf("%s was taken", c.why)
		}
	}
	if _, err := TypeScript([]Shape{Of[tagged]("Tagged")}, nil); err != nil {
		t.Errorf("a ts tag did not stand for its own JSON: %v", err)
	}
}

type twin struct {
	left
	right
}

type left struct{ X int }

type right struct{ X int }

// Two fields of one name as deep as each other are left out by
// encoding/json, so the shape refuses them rather than guess.
func TestTwoFieldsOfOneNameAreRefused(t *testing.T) {
	if _, err := TypeScript([]Shape{Of[twin]("Twin")}, nil); err == nil {
		t.Error("two fields named X were taken")
	}
}

// An answer is named when it is a shape, a pointer to one or a list of
// them, and not otherwise.
func TestNamed(t *testing.T) {
	known := []Shape{Of[inner]("Inner"), Strings("Kind", "a")}
	for _, c := range []struct {
		v    any
		want bool
	}{{inner{}, true}, {&inner{}, true}, {[]inner{}, true}, {map[string]string{}, false}, {outer{}, false}} {
		if got := Named(known, reflect.TypeOf(c.v)); got != c.want {
			t.Errorf("Named(%T) = %v", c.v, got)
		}
	}
}
