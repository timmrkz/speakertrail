package keep

import (
	"encoding/json"
	"testing"
)

type thing struct {
	ID      int64  `json:"id"`
	Name    string `json:"name,omitempty"`
	Secret  string `json:"-"`
	Plain   bool
	Unknown Fields `json:"-"`
}

func (t *thing) UnmarshalJSON(raw []byte) (err error) {
	type plain thing
	t.Unknown, err = Decode(raw, (*plain)(t), "gone")
	return err
}

func (t thing) MarshalJSON() ([]byte, error) {
	type plain thing
	return Encode((*plain)(&t), t.Unknown)
}

// A field this build does not know goes back out as it came, beside the
// fields it knows, and only once. One retired on purpose does not.
func TestWhatIsNotKnownGoesBackOut(t *testing.T) {
	in := `{"id":7,"NAME":"Eva","plain":true,"snoozed_until":"2027-03-01T00:00:00Z","nested":{"a":[1,2]},"gone":"x"}`
	var got thing
	if err := json.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != 7 || got.Name != "Eva" || !got.Plain {
		t.Errorf("known fields %+v", got)
	}
	if len(got.Unknown) != 2 {
		t.Errorf("kept %v, want snoozed_until and nested", got.Unknown)
	}
	got.Name = "Lea"
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":7,"name":"Lea","Plain":true,"nested":{"a":[1,2]},"snoozed_until":"2027-03-01T00:00:00Z"}`
	if string(out) != want {
		t.Errorf("wrote %s\nwant  %s", out, want)
	}
}

// Nothing to keep writes just what encoding/json writes, and an object
// with no fields of its own still takes the kept ones.
func TestNothingKeptAndNothingElse(t *testing.T) {
	for in, want := range map[string]string{
		`{"id":1}`:                `{"id":1,"Plain":false}`,
		`{}`:                      `{"id":0,"Plain":false}`,
		`{"secret":"s","new":[]}`: `{"id":0,"Plain":false,"new":[],"secret":"s"}`,
	} {
		var got thing
		if err := json.Unmarshal([]byte(in), &got); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != want {
			t.Errorf("%s wrote %s, want %s", in, out, want)
		}
	}
	if _, err := Encode(&[]int{1}, Fields{"a": json.RawMessage("1")}); err == nil {
		t.Error("a list took a kept field")
	}
	var got thing
	if err := json.Unmarshal([]byte(`[1]`), &got); err == nil {
		t.Error("a list was read as an object")
	}
}

// A field in a list goes through too, each on its own object.
func TestEachInAListKeepsItsOwn(t *testing.T) {
	in := `[{"id":1,"a":1},{"id":2},{"id":3,"b":"x"}]`
	var got []thing
	if err := json.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"id":1,"Plain":false,"a":1},{"id":2,"Plain":false},{"id":3,"Plain":false,"b":"x"}]`
	if string(out) != want {
		t.Errorf("wrote %s\nwant  %s", out, want)
	}
}
