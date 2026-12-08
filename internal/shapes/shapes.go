// Package shapes writes what the app sends the window as TypeScript, made
// from the Go types that send it, so the window's types are never written
// by hand beside Go's (#109). Each Go type is named once, by the name the
// window knows it by, and every field comes out as encoding/json writes
// it. See docs/decisions/2026-12-08-the-windows-shapes-come-from-go.md.
package shapes

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Shape is one Go type the window knows, by its name there.
type Shape struct {
	Name string
	Type reflect.Type
	// Union, when set, are the only values a string type takes, so the
	// window gets them as a union of literals.
	Union []string
}

// Of names the Go type T for the window.
func Of[T any](name string) Shape {
	return Shape{Name: name, Type: reflect.TypeFor[T]()}
}

// Union names a string type for the window by the only values it takes,
// its constants in Go.
func Union[T ~string](name string, values ...T) Shape {
	s := Shape{Name: name, Type: reflect.TypeFor[T]()}
	for _, v := range values {
		s.Union = append(s.Union, string(v))
	}
	return s
}

// Strings names a union of string literals for the window, the values a
// plain string of Go takes, which a field's ts tag names.
func Strings(name string, values ...string) Shape {
	return Shape{Name: name, Union: slices.Clone(values)}
}

// Named says whether t, what an answer sends, is one of the shapes, or a
// pointer to one or a list of them, so the window has a name for it.
func Named(shapes []Shape, t reflect.Type) bool {
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice) {
		t = t.Elem()
	}
	return slices.ContainsFunc(shapes, func(s Shape) bool { return s.Type != nil && s.Type == t })
}

// Event is something the app tells the window unasked: its key in the
// window's AppEvent, its name, and what it carries.
type Event struct {
	Key, Name string
	Data      reflect.Type
}

// The Go types that are not what they look like to encoding/json.
var (
	timeType      = reflect.TypeFor[time.Time]()
	rawType       = reflect.TypeFor[json.RawMessage]()
	marshaler     = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// TypeScript writes every shape as a TypeScript type, and the events as
// AppEvent, their names, and AppEventData, what each carries. A named
// struct that is not among the shapes is refused, so nothing the app
// sends goes without a name, and so is a type encoding/json writes its
// own way, unless a field says what it is with a ts tag.
func TypeScript(shapes []Shape, events []Event) ([]byte, error) {
	w := writer{names: map[reflect.Type]string{}, unions: map[reflect.Type][]string{}}
	taken := map[string]bool{}
	for _, s := range shapes {
		if taken[s.Name] {
			return nil, fmt.Errorf("two shapes are named %s", s.Name)
		}
		if _, ok := w.names[s.Type]; ok && s.Type != nil {
			return nil, fmt.Errorf("%s is named twice, the second time %s", s.Type, s.Name)
		}
		taken[s.Name] = true
		if s.Type == nil {
			continue
		}
		w.names[s.Type] = s.Name
		if s.Union != nil {
			w.unions[s.Type] = s.Union
		}
	}
	sorted := slices.Clone(shapes)
	slices.SortFunc(sorted, func(a, b Shape) int { return strings.Compare(a.Name, b.Name) })

	var b bytes.Buffer
	b.WriteString("// Made by internal/shapes from the Go types the app sends, never by\n")
	b.WriteString("// hand. TestTheWindowsShapesAreMadeFromGo in cmd/speakertrail-app writes\n")
	b.WriteString("// it anew when Go changed, and fails until it is committed. What a field\n")
	b.WriteString("// means is said on the Go type each names.\n\n")
	b.WriteString("export type Json = null | boolean | number | string | Json[] | { [key: string]: Json }\n")
	for _, s := range sorted {
		if s.Type != nil {
			b.WriteString("\n// " + goName(s.Type) + "\n")
		} else {
			b.WriteString("\n")
		}
		switch {
		case s.Union != nil:
			lits := make([]string, len(s.Union))
			for i, v := range s.Union {
				lits[i] = literal(v)
			}
			fmt.Fprintf(&b, "export type %s = %s\n", s.Name, strings.Join(lits, " | "))
		case s.Type.Kind() == reflect.Struct && !custom(s.Type):
			fields, err := w.fields(s.Type, "  ")
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Name, err)
			}
			fmt.Fprintf(&b, "export interface %s {\n%s}\n", s.Name, fields)
		default:
			ts, err := w.of(s.Type, true)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Name, err)
			}
			fmt.Fprintf(&b, "export type %s = %s\n", s.Name, ts)
		}
	}
	if len(events) > 0 {
		b.WriteString("\n// What the app tells the window unasked, by the names cmd/speakertrail-app/events.go gives them.\n")
		b.WriteString("export const AppEvent = {\n")
		for _, e := range events {
			fmt.Fprintf(&b, "  %s: %s,\n", e.Key, literal(e.Name))
		}
		b.WriteString("} as const\n\n// What each event carries.\nexport interface AppEventData {\n")
		for _, e := range events {
			ts, err := w.of(e.Data, false)
			if err != nil {
				return nil, fmt.Errorf("event %s: %w", e.Name, err)
			}
			fmt.Fprintf(&b, "  %s: %s\n", propName(e.Name), ts)
		}
		b.WriteString("}\n")
	}
	return b.Bytes(), nil
}

type writer struct {
	names  map[reflect.Type]string
	unions map[reflect.Type][]string
}

// fields writes the fields of a struct as encoding/json writes them, one
// to a line. A field of an embedded struct with no name of its own comes
// out as the struct's own, unless one nearer the top has its name, which
// wins, as in encoding/json.
func (w writer) fields(t reflect.Type, indent string) (string, error) {
	type field struct {
		name, ts string
		optional bool
		depth    int
	}
	var all []field
	var walk func(t reflect.Type, depth int) error
	walk = func(t reflect.Type, depth int) error {
		for f := range t.Fields() {
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			ft := f.Type
			if f.Anonymous && name == "" {
				et := ft
				if et.Kind() == reflect.Pointer {
					et = et.Elem()
				}
				if et.Kind() == reflect.Struct && !custom(et) {
					if err := walk(et, depth+1); err != nil {
						return err
					}
					continue
				}
			}
			if !f.IsExported() {
				continue
			}
			if name == "" {
				name = f.Name
			}
			optional := hasOpt(opts, "omitempty") || hasOpt(opts, "omitzero")
			ts := f.Tag.Get("ts")
			if ts == "" {
				var err error
				switch {
				case hasOpt(opts, "string"):
					ts = "string"
				case optional && ft.Kind() == reflect.Pointer:
					ts, err = w.of(ft.Elem(), false)
				default:
					ts, err = w.of(ft, false)
				}
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			all = append(all, field{name: name, ts: ts, optional: optional, depth: depth})
		}
		return nil
	}
	if err := walk(t, 0); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range all {
		nearer, same := false, 0
		for _, g := range all {
			if g.name == f.name {
				nearer = nearer || g.depth < f.depth
				if g.depth == f.depth {
					same++
				}
			}
		}
		if nearer {
			continue
		}
		if same > 1 {
			return "", fmt.Errorf("the field %s comes twice, so encoding/json leaves it out", f.name)
		}
		mark := ""
		if f.optional {
			mark = "?"
		}
		fmt.Fprintf(&b, "%s%s%s: %s\n", indent, propName(f.name), mark, f.ts)
	}
	return b.String(), nil
}

// of writes the TypeScript of a Go type as a field's type. top is the
// type a shape names itself, which is written out rather than by name.
func (w writer) of(t reflect.Type, top bool) (string, error) {
	if name, ok := w.names[t]; ok && !top {
		return name, nil
	}
	switch {
	case t.Kind() == reflect.Pointer:
		in, err := w.of(t.Elem(), false)
		return in + " | null", err
	case t == timeType:
		return "string", nil
	case t == rawType:
		return "Json", nil
	case custom(t):
		return "", fmt.Errorf("%s writes its own JSON, so give the field a ts tag or name the type", goName(t))
	}
	switch t.Kind() {
	case reflect.String:
		return "string", nil
	case reflect.Bool:
		return "boolean", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return "number", nil
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 && t.Kind() == reflect.Slice {
			// encoding/json writes bytes as base64.
			return "string", nil
		}
		in, err := w.of(t.Elem(), false)
		if strings.ContainsAny(in, " |") {
			in = "(" + in + ")"
		}
		return in + "[]", err
	case reflect.Map:
		key := "string"
		switch t.Key().Kind() {
		case reflect.String:
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			key = "number"
		default:
			return "", fmt.Errorf("a map keyed by %s", t.Key())
		}
		in, err := w.of(t.Elem(), false)
		return "Record<" + key + ", " + in + ">", err
	case reflect.Interface:
		return "unknown", nil
	case reflect.Struct:
		if t.Name() != "" && !top {
			return "", fmt.Errorf("%s has no name for the window: add it to the shapes", goName(t))
		}
		fields, err := w.fields(t, "")
		if err != nil {
			return "", err
		}
		return "{ " + strings.ReplaceAll(strings.TrimSuffix(fields, "\n"), "\n", "; ") + " }", nil
	}
	return "", fmt.Errorf("%s cannot be sent", t)
}

// custom says whether encoding/json writes t by a method of its own.
func custom(t reflect.Type) bool {
	if t == timeType || t == rawType {
		return false
	}
	return t.Implements(marshaler) || reflect.PointerTo(t).Implements(marshaler) ||
		t.Implements(textMarshaler) || reflect.PointerTo(t).Implements(textMarshaler)
}

func hasOpt(opts, want string) bool {
	return slices.Contains(strings.Split(opts, ","), want)
}

// propName is a field's name as TypeScript takes it, quoted when it is not
// a plain word.
func propName(name string) string {
	for i, r := range name {
		if r != '_' && r != '$' && !('a' <= r && r <= 'z') && !('A' <= r && r <= 'Z') && (i == 0 || !('0' <= r && r <= '9')) {
			return literal(name)
		}
	}
	return name
}

// literal is a string as a TypeScript literal, in single quotes as the
// window writes them.
func literal(s string) string {
	q := strconv.Quote(s)
	q = strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`)
	return "'" + strings.ReplaceAll(q, "'", `\'`) + "'"
}

// goName is where a type comes from, as Go names it, for the line above
// its shape.
func goName(t reflect.Type) string {
	if t.Name() == "" {
		return t.String()
	}
	return strings.TrimPrefix(t.PkgPath(), "github.com/timmrkz/speakertrail/") + "." + t.Name()
}
