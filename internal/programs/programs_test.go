package programs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The app's own code: its program and every package it is built from.
// cmd/speakertrail-release is left out on purpose. It runs in CI and in
// make, where git, go, gh and docker are wherever the machine has them.
var appCode = []string{"../../cmd/speakertrail-app", "../../internal"}

// held says why each variable that may name the program of an
// exec.Command is not a program found on the search path.
var held = map[string]string{
	"exe":     "this program itself, os.Executable",
	"program": "this program itself, or a build of it being checked",
	"server":  "the llama-server beside the app, language.FindServer",
	"opener":  "programs.Open or programs.XDGOpen, see openLink",
	"name":    "the program of asked, whose every call is checked here too",
}

// starts are the calls that start a program, and which argument names it:
// exec's own, and asked in cmd/speakertrail-app, which runs one for a
// report.
func starts(call *ast.CallExpr) (ast.Expr, bool) {
	at := -1
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := fun.X.(*ast.Ident); ok && pkg.Name == "exec" {
			switch fun.Sel.Name {
			case "Command":
				at = 0
			case "CommandContext":
				at = 1
			}
		}
	case *ast.Ident:
		if fun.Name == "asked" {
			at = 0
		}
	}
	if at < 0 || len(call.Args) <= at {
		return nil, false
	}
	return call.Args[at], true
}

// byName lists every program the code starts that is not named by its
// full path: a string like "open" where programs.Open belongs, or a
// variable held does not account for. And every use of Wails'
// Browser.OpenURL and OpenFile, which start open by name.
func byName(fset *token.FileSet, file *ast.File) []string {
	var found []string
	at := func(n ast.Node, what string) { found = append(found, fset.Position(n.Pos()).String()+": "+what) }
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "OpenURL" || sel.Sel.Name == "OpenFile") {
			if browser, ok := sel.X.(*ast.SelectorExpr); ok && browser.Sel.Name == "Browser" {
				at(sel, "Browser."+sel.Sel.Name)
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		program, ok := starts(call)
		if !ok {
			return true
		}
		switch p := program.(type) {
		case *ast.BasicLit:
			if name, err := strconv.Unquote(p.Value); err != nil || !strings.HasPrefix(name, "/") {
				at(p, p.Value)
			}
		case *ast.SelectorExpr:
			if pkg, ok := p.X.(*ast.Ident); !ok || pkg.Name != "programs" {
				at(p, "a program from elsewhere than internal/programs")
			}
		case *ast.Ident:
			if _, ok := held[p.Name]; !ok {
				at(p, p.Name)
			}
		default:
			at(program, "a program worked out where it is started")
		}
		return true
	})
	return found
}

func TestNoProgramByName(t *testing.T) {
	fset := token.NewFileSet()
	files := 0
	for _, root := range appCode {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			files++
			for _, f := range byName(fset, file) {
				t.Errorf("%s is started by name, so the search path picks it. Name it by its full path in internal/programs", f)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 50 {
		t.Fatalf("read only %d files of the app's code, so the walk missed most of it", files)
	}
}

// The check itself finds a program by name in every call that starts
// one, and lets a full path, programs and a variable held names through.
func TestByNameFinds(t *testing.T) {
	src := `package p
import "os/exec"
func f(ctx context.Context, exe, other string) {
	exec.Command("open", "-R", "x")
	exec.CommandContext(ctx, "ps", "-ax")
	asked("sw_vers")
	exec.Command(other)
	app.Browser.OpenURL("https://example.com")
	exec.Command("/usr/bin/open", "-n")
	exec.Command(programs.Open)
	asked(programs.SwVers)
	exec.Command(exe)
	exec.CommandContext(ctx, exe)
}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range byName(fset, file) {
		got = append(got, f[strings.LastIndex(f, ": ")+2:])
	}
	want := []string{`"open"`, `"ps"`, `"sw_vers"`, "other", "Browser.OpenURL"}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}
