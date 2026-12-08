package main

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The interface calls the Go side by name and by position, and nothing in
// either language checks that the two agree. TypeScript knows the shape of
// api.ts and nothing about the service, Go knows the methods and nothing
// about who calls them, and the runtime finds out at the moment a hand
// reaches for the control. Every call in api.ts has to name a method that
// exists and hand it the arguments it takes. Ported from FrameFairy's
// bindings_test.go.

// boundAs is how Wails names a method of the service in the app: the path
// of the service's package, its type and the method, see getMethods in
// Wails' bindings.go. The path of a program's package main is "main" in
// the program, and in a test it is the package's import path, so it is
// written here.
var boundAs = "main." + reflect.TypeFor[SpeakerTrail]().Name() + "."

// aCall is one call in api.ts: which method, with how many arguments, and
// where to point when it is wrong.
type aCall struct {
	method string
	args   int
	line   int
}

func TestEveryCallReachesItsMethod(t *testing.T) {
	if !strings.Contains(apiText(t), "Call.ByName(`${BOUND}${method}`") || !strings.Contains(apiText(t), "const BOUND = '"+boundAs+"'") {
		t.Errorf("api.ts does not call the service by the name Wails gives its methods in the app, %s<Method>", boundAs)
	}
	service := reflect.TypeFor[*SpeakerTrail]()
	called := map[string]bool{}
	for _, c := range apiCalls(t) {
		called[c.method] = true
		m, ok := service.MethodByName(c.method)
		if !ok {
			t.Errorf("api.ts:%d calls %s, which the service does not have", c.line, c.method)
			continue
		}
		if takes := takes(m.Type); takes != c.args {
			t.Errorf("api.ts:%d calls %s with %d argument(s), the method takes %d",
				c.line, c.method, c.args, takes)
		}
	}
	// Wails binds every exported method, those of the embedded api.API
	// among them, so one the window never calls is a way in nobody
	// meant, and a method for Go's own use belongs unexported.
	for m := range service.Methods() {
		if !called[m.Name] {
			t.Errorf("the window can call %s, which api.ts never calls", m.Name)
		}
	}
}

// takes is how many arguments a caller hands a method of the service, m
// with its receiver first. A leading context is Wails's to fill rather
// than the interface's to send.
func takes(m reflect.Type) int {
	n := m.NumIn() - 1
	if n > 0 && m.In(1) == reflect.TypeFor[context.Context]() {
		n--
	}
	return n
}

// apiText is the interface's api.ts.
//
// On the real disk: what is read is the interface's own source.
func apiText(t *testing.T) string {
	t.Helper()
	const path = "../../web/src/lib/api.ts"
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(body)
}

// Every call in api.ts. They all go through one helper and they are all
// flat, so finding the closing bracket is enough: call<Undone>('Undo').
func apiCalls(t *testing.T) []aCall {
	t.Helper()
	text := apiText(t)
	var out []aCall
	for at := 0; ; {
		i := strings.Index(text[at:], "call<")
		if i < 0 {
			break
		}
		i += at
		open := strings.Index(text[i:], "(")
		if open < 0 {
			t.Fatalf("api.ts: a call with no bracket at byte %d", i)
		}
		open += i
		inside, end := bracketed(text, open)
		at = end
		parts := split(inside)
		if len(parts) == 0 || !strings.HasPrefix(parts[0], "'") {
			t.Fatalf("api.ts: a call whose first argument is not a method name: %q", inside)
		}
		out = append(out, aCall{
			method: strings.Trim(parts[0], "'"),
			args:   len(parts) - 1,
			line:   1 + strings.Count(text[:i], "\n"),
		})
	}
	if len(out) < 3 {
		t.Fatalf("found only %d calls in api.ts, the parsing is wrong", len(out))
	}
	return out
}

// What is between an opening bracket and the one that closes it, and where
// the closing one is.
func bracketed(text string, open int) (string, int) {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return text[open+1 : i], i + 1
			}
		}
	}
	return text[open+1:], len(text)
}

// The arguments of one call, split on the commas that are not inside
// anything.
func split(inside string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(inside); i++ {
		switch inside[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inside[last:i]))
				last = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(inside[last:]); rest != "" {
		out = append(out, rest)
	}
	return out
}
