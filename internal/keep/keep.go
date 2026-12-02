// Package keep keeps the fields of a JSON object that this build of the
// app does not know, so that writing the object back loses none of them.
//
// Tim tries the build of any pull request on the Updates page, and many
// were made from a commit before fields that came later. Such a build read
// the app's file, dropped every field it did not know, and wrote the file
// back. The build of #145 lost three snoozes that way on 30 November
// 2026. Now each type in the app's file keeps what it does not know in a
// field of type Fields, and reads and writes itself through Decode and
// Encode, so a field of a newer build goes through an older one as it
// came.
package keep

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Fields are the fields of an object that no field of its type takes, by
// name, as they were written.
type Fields map[string]json.RawMessage

// Decode reads raw into v, a pointer to a struct type without methods of
// its own, and gives back the fields of raw that no field of v takes,
// nil when there are none. retired are names dropped on purpose, fields a
// build no longer writes, which are not kept either.
func Decode(raw []byte, v any, retired ...string) (Fields, error) {
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	known := names(reflect.TypeOf(v).Elem())
	var out Fields
	for k, x := range all {
		// encoding/json gives a field the key of its name in any case,
		// so a key is known in any case too.
		if known[strings.ToLower(k)] || slices.Contains(retired, k) {
			continue
		}
		if out == nil {
			out = Fields{}
		}
		out[k] = x
	}
	return out, nil
}

// Encode writes v, a pointer to a struct type without methods of its
// own, and the fields kept after its own, by name.
func Encode(v any, kept Fields) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(kept) == 0 {
		return b, err
	}
	if len(b) < 2 || b[len(b)-1] != '}' {
		return nil, errors.New("keep: only an object keeps fields")
	}
	out := b[:len(b)-1]
	for _, k := range slices.Sorted(maps.Keys(kept)) {
		if len(kept[k]) == 0 {
			continue
		}
		name, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		if len(out) > 1 {
			out = append(out, ',')
		}
		out = append(out, name...)
		out = append(out, ':')
		out = append(out, kept[k]...)
	}
	return append(out, '}'), nil
}

// known are the names of each type's fields, in lower case.
var known sync.Map

// names are the keys encoding/json reads into the fields of t, in lower
// case.
func names(t reflect.Type) map[string]bool {
	if n, ok := known.Load(t); ok {
		return n.(map[string]bool)
	}
	out := map[string]bool{}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous && f.Type.Kind() == reflect.Struct && f.Tag.Get("json") == "" {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case f.Tag.Get("json") == "-":
			continue
		case name == "":
			name = f.Name
		}
		out[strings.ToLower(name)] = true
	}
	known.Store(t, out)
	return out
}
