package programs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The app's own code: its program and every package it is built from.
// cmd/speakertrail-release is left out on purpose. It runs in CI and in
// make, where git, go, gh and docker are wherever the machine has them.
var appCode = []string{"../../cmd/speakertrail-app", "../../internal"}

// byName lists every exec.Command and exec.CommandContext in src whose
// program is a string that is not a full path, like "open", where it
// should be programs.Open.
func byName(fset *token.FileSet, file *ast.File) []string {
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "exec" {
			return true
		}
		at := -1
		switch sel.Sel.Name {
		case "Command":
			at = 0
		case "CommandContext":
			at = 1
		}
		if at < 0 || len(call.Args) <= at {
			return true
		}
		lit, ok := call.Args[at].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		if name, err := strconv.Unquote(lit.Value); err == nil && !strings.HasPrefix(name, "/") {
			found = append(found, fset.Position(lit.Pos()).String()+": "+name)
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

// The check itself finds a program by name, in both calls, and lets a
// full path and a program held in a variable through.
func TestByNameFinds(t *testing.T) {
	src := `package p
import "os/exec"
func f(ctx context.Context, exe string) {
	exec.Command("open", "-R", "x")
	exec.CommandContext(ctx, "ps", "-ax")
	exec.Command("/usr/bin/open", "-n")
	exec.Command(Open)
	exec.Command(exe)
	exec.CommandContext(ctx, exe)
}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := byName(fset, file)
	if len(found) != 2 || !strings.HasSuffix(found[0], ": open") || !strings.HasSuffix(found[1], ": ps") {
		t.Errorf("found %q, want open and ps", found)
	}
}
