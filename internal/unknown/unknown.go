// Package unknown holds the fields of a saved JSON object this build does
// not know, so it writes them back rather than drop them.
//
// Tim tries pull requests, and a build of one may lack a field main
// already saves. Without this, its first save dropped that field for
// everyone, and it was gone once he was back on main. Verdicts were lost
// that way in December 2026.
package unknown

import (
	"encoding/json"
	"maps"
)

// Fields are the fields of one object that no field of its struct names.
// A struct that is saved holds them as its last field:
//
//	Unknown *unknown.Fields `json:",embed"`
//
// encoding/json fills them when it reads the object and writes them among
// the others. They are nil when there are none, and never changed in
// place, so copies of a struct may share them.
//
// A field a newer build took away on purpose stays in them for good, so
// whoever takes a saved field away drops it with Without where the file is
// read. So does one a pull request saved that never came to main, which is
// why a saved field never changes its type or its meaning under the same
// name: a file that holds the other one could not be read. It gets a new
// name.
type Fields map[string]json.RawMessage

// Without gives f without the named fields.
func (f *Fields) Without(names ...string) *Fields {
	if f == nil {
		return nil
	}
	out := maps.Clone(*f)
	for _, n := range names {
		delete(out, n)
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

// With gives f and whatever of o it has not.
func (f *Fields) With(o *Fields) *Fields {
	if f == nil {
		return o
	}
	if o == nil {
		return f
	}
	out := maps.Clone(*o)
	maps.Copy(out, *f)
	return &out
}
