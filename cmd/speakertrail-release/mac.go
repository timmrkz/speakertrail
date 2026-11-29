package main

// macPackages says which Go packages the macos job of ci.yml tests on a
// pull request: those whose own files build or test differently on a
// Mac. A Mac runner is scarce, so it runs only what is different there,
// the ci skill and #81. A push to main tests every package on the Mac,
// so what no file marks is still tried there after every merge.
//
// A package is different on a Mac when
//   - a file is in its build on a Mac and not on Linux, or the other way
//     round, by its name, like keys_darwin.go, or by a //go:build line,
//     cgo included, test files too, or
//   - one of its files, a test too, reads runtime.GOOS or runtime.GOARCH.
//
// The Mac is darwin/arm64, GitHub's macos-15 runners and Tim's M2 Max.
// Linux is linux/amd64, the go job's runner.

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// macPackagesCommand is speakertrail-release mac-packages -event E: the
// packages for go test on the Mac, one a line. Every package, ./..., for
// any event but a pull request.
func macPackagesCommand(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("mac-packages", flag.ContinueOnError)
	event := flags.String("event", "", "what started the run, github.event_name")
	root := flags.String("root", ".", "the folder of the module")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *event != "pull_request" {
		_, err := fmt.Fprintln(out, "./...")
		return err
	}
	pkgs, err := macPackages(*root)
	if err != nil {
		return err
	}
	if len(pkgs) == 0 {
		return errors.New("mac-packages: no package differs on a Mac, which cannot be right: keys_darwin.go alone makes one")
	}
	_, err = fmt.Fprintln(out, strings.Join(pkgs, "\n"))
	return err
}

// macPackages walks the module at root and gives every package that is
// different on a Mac, as ./internal/keys, in the order of their paths.
func macPackages(root string) ([]string, error) {
	mac, linux := build.Default, build.Default
	mac.GOOS, mac.GOARCH, mac.CgoEnabled = "darwin", "arm64", true
	linux.GOOS, linux.GOARCH, linux.CgoEnabled = "linux", "amd64", true
	var pkgs []string
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if dir != root && (name == "node_modules" || name == "testdata" || name == "vendor" ||
			strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
			return filepath.SkipDir
		}
		differs, err := differsOnMac(&mac, &linux, dir)
		if err != nil || !differs {
			return err
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		pkgs = append(pkgs, "./"+filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(pkgs)
	return pkgs, nil
}

// differsOnMac says whether the package in dir builds or tests
// differently on a Mac than on Linux, or reads what it runs on. A folder
// without Go files is no package.
func differsOnMac(mac, linux *build.Context, dir string) (bool, error) {
	onMac, err := goFiles(mac, dir)
	if err != nil {
		return false, err
	}
	onLinux, err := goFiles(linux, dir)
	if err != nil {
		return false, err
	}
	if !slices.Equal(onMac, onLinux) {
		return true, nil
	}
	for _, f := range onMac {
		reads, err := readsPlatform(filepath.Join(dir, f))
		if err != nil || reads {
			return reads, err
		}
	}
	return false, nil
}

// goFiles gives the names of every Go file of the package in dir that a
// build or a test for ctx takes in, sorted. None for a folder without any.
func goFiles(ctx *build.Context, dir string) ([]string, error) {
	p, err := ctx.ImportDir(dir, 0)
	var none *build.NoGoError
	if errors.As(err, &none) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s for %s: %w", dir, ctx.GOOS, err)
	}
	files := slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles)
	slices.Sort(files)
	return files, nil
}

// readsPlatform says whether a Go file reads runtime.GOOS or
// runtime.GOARCH, under whatever name it imports runtime.
func readsPlatform(path string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	name := ""
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "runtime" {
			name = "runtime"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "" || name == "_" {
		return false, nil
	}
	reads := false
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return !reads
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == name && (sel.Sel.Name == "GOOS" || sel.Sel.Name == "GOARCH") {
			reads = true
		}
		return !reads
	})
	return reads, nil
}
