package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/judge"
)

// told is every event the Go side tells the window, by its name, with the
// Go type of what it carries, nil for a cue. It is the table the tests of
// the channel read, and TestEveryEventIsHeardAndEveryHeardEventIsSent
// holds it to the constants in events.go.
var told = map[string]reflect.Type{
	string(updatesEvent):      carries(updatesEvent),
	string(appLogEvent):       carries(appLogEvent),
	string(chromeAppEvent):    carries(chromeAppEvent),
	string(chromeReportEvent): carries(chromeReportEvent),
	string(speechEvent):       carries(speechEvent),
	string(languageEvent):     carries(languageEvent),
	string(draftEvent):        carries(draftEvent),
	string(judgeEvent):        carries(judgeEvent),
	string(runEvent):          carries(runEvent),
	string(dictationEvent):    carries(dictationEvent),
	string(loudnessEvent):     carries(loudnessEvent),
	string(reportWindowEvent): carries(reportWindowEvent),
	string(reportDraftEvent):  carries(reportDraftEvent),
	string(quitEvent):         carries(quitEvent),
	string(undoEvent):         carries(undoEvent),
}

func carries[T any](event[T]) reflect.Type { return reflect.TypeFor[T]() }

// An event is a name both sides write: Go when it tells the window, the
// interface when it listens. Nothing in either language checks that the
// two agree, so a name spelled one way in Go and another in api.ts is an
// event that goes nowhere, and a window that waits on it waits for good.
// The walks' bridge once wrote every name again on its own, so a name
// wrong in the app passed every walk.
//
// Every event events.go names is heard in api.ts, and every event api.ts
// listens for is one events.go names. Every event is sent somewhere in
// the app, outside the tests, and nothing in the app tells the window
// past events.go, by a name of its own.
//
// On the real disk: what is read is the app's own source and the
// interface's.
func TestEveryEventIsHeardAndEveryHeardEventIsSent(t *testing.T) {
	named := eventConstants(t)
	if want := slices.Sorted(maps.Keys(told)); !slices.Equal(slices.Sorted(maps.Values(named)), want) {
		t.Fatalf("the table of events in this test is %v, events.go names %v", want, slices.Sorted(maps.Values(named)))
	}
	heard := heardEvents(t)
	for name := range told {
		if _, ok := heard[name]; !ok {
			t.Errorf("Go tells the window %q, which api.ts never listens for", name)
		}
	}
	for name, h := range heard {
		if _, ok := told[name]; !ok {
			t.Errorf("api.ts:%d listens for %q, which Go never tells the window", h.line, name)
		}
	}
	sent := sends(t)
	for constant, name := range named {
		if !sent[constant] {
			t.Errorf("%s, the event %q, is never sent by the app", constant, name)
		}
	}
	for _, at := range emitsByName(t) {
		t.Errorf("%s tells the window by a name of its own: tell it through an event in events.go", at)
	}
}

// What wire wires each part to is the event of its name: two events
// that carry the same type could be swapped without a compiler noticing.
// The parts main wires itself, updates, the log and the title bars, are
// held by TestEveryEventIsHeardAndEveryHeardEventIsSent alone.
func TestEveryPartTellsTheWindowOnItsOwnEvent(t *testing.T) {
	b := openBridge(t)
	w := b.wired
	heard := b.bus.listen()
	steps := []struct {
		event string
		tell  func()
	}{
		{string(speechEvent), func() { w.voices.told(SpeechState{}) }},
		{string(languageEvent), func() { w.writers.told(LanguageState{}) }},
		{string(draftEvent), func() { w.Drafter.Told(draft.Job{}) }},
		{string(judgeEvent), func() { w.Judger.Told(judge.Job{}) }},
		{string(runEvent), func() { w.Engine.Moved() }},
		{string(dictationEvent), func() { w.dictate.say(Dictation{}) }},
		{string(loudnessEvent), func() { w.dictate.loud(Loudness{}) }},
		{string(reportWindowEvent), func() { w.report.told(true) }},
		{string(reportDraftEvent), func() { w.report.said(ReportDraft{}) }},
		{string(quitEvent), func() { w.leave.say(quitAsk) }},
	}
	for _, step := range steps {
		heard.drain()
		step.tell()
		// The bus hands an event on as it is told, so it is there once
		// the part returns. Others may come with it from parts that run
		// on their own, a download or the model warming.
		if names := heard.drain(); !slices.Contains(names, step.event) {
			t.Errorf("the part that tells %q told the window %v", step.event, names)
		}
	}
}

// The constants of events.go that are events, by the name of the
// constant, with the name the window hears.
//
// On the real disk: what is read is the app's own source.
func eventConstants(t *testing.T) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "events.go", nil, 0)
	if err != nil {
		t.Fatalf("reading events.go: %v", err)
	}
	out := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			v := spec.(*ast.ValueSpec)
			for i, n := range v.Names {
				lit, ok := v.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				name, _ := strconv.Unquote(lit.Value)
				out[n.Name] = name
			}
		}
	}
	if len(out) < 10 {
		t.Fatalf("found only %d events in events.go, the parsing is wrong", len(out))
	}
	return out
}

// aListen is one Events.On in api.ts: the line it is on and what the
// handler takes the data as, "" for nothing.
type aListen struct {
	line int
	as   string
}

// Every event api.ts listens for, by name. Each is heard by its name
// written out, so a name made up as the app runs is refused.
//
// On the real disk: what is read is the interface's own source.
func heardEvents(t *testing.T) map[string]aListen {
	t.Helper()
	text := apiText(t)
	out := map[string]aListen{}
	for at := 0; ; {
		i := strings.Index(text[at:], "Events.On(")
		if i < 0 {
			break
		}
		i += at
		inside, end := bracketed(text, i+len("Events.On"))
		at = end
		line := 1 + strings.Count(text[:i], "\n")
		parts := split(inside)
		name, err := unquoted(parts[0])
		if err != nil {
			t.Errorf("api.ts:%d listens for %s, a name not written out", line, parts[0])
			continue
		}
		if _, twice := out[name]; twice {
			t.Errorf("api.ts:%d listens for %q a second time", line, name)
		}
		out[name] = aListen{line: line, as: dataAs(parts[1])}
	}
	if len(out) < 10 {
		t.Fatalf("found only %d events api.ts listens for, the parsing is wrong", len(out))
	}
	return out
}

// dataAs is the type a handler takes the event's data as: what follows
// "ev.data as", or the type Boolean or String makes of it.
func dataAs(handler string) string {
	switch {
	case strings.Contains(handler, "Boolean(ev.data"):
		return "boolean"
	case strings.Contains(handler, "String(ev.data"):
		return "string"
	}
	i := strings.Index(handler, "ev.data as ")
	if i < 0 {
		return ""
	}
	rest := handler[i+len("ev.data as "):]
	inside, _ := bracketed("("+rest, 0)
	return strings.TrimSpace(inside)
}

// sends are the events the app sends: each constant that is told to
// the window, chromeAppEvent.to(...), and each a function returns whose
// answer is told, chromeEvent(name).to(...). Only the files a program of
// the app is built from count, on any system, not the build only the
// checks from outside the app use.
//
// On the real disk: what is read is the app's own source.
func sends(t *testing.T) map[string]bool {
	t.Helper()
	files := sourceFiles(t)
	out := map[string]bool{}
	told := map[string]bool{}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "to" {
				return true
			}
			switch x := sel.X.(type) {
			case *ast.Ident:
				out[x.Name] = true
			case *ast.CallExpr:
				if f, ok := x.Fun.(*ast.Ident); ok {
					told[f.Name] = true
				}
			}
			return true
		})
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !told[fn.Name.Name] {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if ret, ok := n.(*ast.ReturnStmt); ok {
					for _, r := range ret.Results {
						if id, ok := r.(*ast.Ident); ok {
							out[id.Name] = true
						}
					}
				}
				return true
			})
		}
	}
	return out
}

// emitsByName is every call of Emit in the app's own files that names
// its event with a string written there, rather than an event of
// events.go.
//
// On the real disk: what is read is the app's own source.
func emitsByName(t *testing.T) []string {
	t.Helper()
	var out []string
	set := token.NewFileSet()
	for name, file := range appFilesIn(t, set) {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Emit" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				out = append(out, name+":"+strconv.Itoa(set.Position(call.Pos()).Line))
			}
			return true
		})
	}
	return out
}

// sourceFiles is every Go file of the app that is not a test, by its name.
//
// On the real disk: what is read is the app's own source.
func sourceFiles(t *testing.T) map[string]*ast.File {
	t.Helper()
	return appFilesIn(t, token.NewFileSet())
}

// On the real disk: what is read is the app's own source.
func appFilesIn(t *testing.T, set *token.FileSet) map[string]*ast.File {
	t.Helper()
	pkgs, err := parser.ParseDir(set, ".", nil, 0)
	if err != nil {
		t.Fatalf("reading the app: %v", err)
	}
	out := map[string]*ast.File{}
	for _, pkg := range pkgs {
		for path, file := range pkg.Files {
			if !strings.HasSuffix(path, "_test.go") && builtIntoTheApp(t, path) {
				out[path] = file
			}
		}
	}
	return out
}

// builtIntoTheApp says whether a file is in the app as it is built for a
// Mac, Linux or Windows, so not in the build only the checks from outside
// the app use.
//
// On the real disk: what is read is the app's own source.
func builtIntoTheApp(t *testing.T, path string) bool {
	t.Helper()
	for _, goos := range []string{"darwin", "linux", "windows"} {
		ctx := build.Default
		ctx.GOOS = goos
		ctx.CgoEnabled = true
		ok, err := ctx.MatchFile(".", path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		if ok {
			return true
		}
	}
	return false
}

// unquoted is a string api.ts writes out, in the single quotes its
// style has, or in double quotes.
func unquoted(s string) (string, error) {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' && !strings.ContainsAny(s[1:len(s)-1], "'\\") {
		return s[1 : len(s)-1], nil
	}
	if !strings.HasPrefix(s, `"`) {
		return "", strconv.ErrSyntax
	}
	return strconv.Unquote(s)
}
