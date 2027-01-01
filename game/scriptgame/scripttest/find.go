package scripttest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/script"
)

// testPackage is a folder with test files.
type testPackage struct {
	path  string
	tests []testFunc
	// broken is set when a file is not valid syntax: compiling it says why.
	broken bool
}

// testFunc is a function TestXxx(t).
type testFunc struct {
	name, key string
	line      int
}

// find lists the tests in assets, and a failed result for each test file in
// a wrong place and each test function with wrong parameters.
func find(assets fs.FS) (pkgs []testPackage, problems []Result, err error) {
	files, err := library.Files(assets, library.WithTests())
	if err != nil {
		return nil, nil, err
	}
	index := map[string]int{}
	for _, key := range files {
		if !library.IsTestScript(key) {
			continue
		}
		pkg, err := script.TestPackageOf(key)
		if err != nil {
			_, msg, _ := strings.Cut(err.Error(), key+": ")
			problems = append(problems, Result{Package: pathDir(key), Status: Failed, Problems: []Problem{{Key: key, Message: msg}}})
			continue
		}
		i, ok := index[pkg]
		if !ok {
			i = len(pkgs)
			index[pkg] = i
			pkgs = append(pkgs, testPackage{path: pkg})
		}
		data, err := fs.ReadFile(assets, key)
		if err != nil {
			return nil, nil, err
		}
		tests, bad, ok := testsIn(key, data)
		pkgs[i].tests = append(pkgs[i].tests, tests...)
		pkgs[i].broken = pkgs[i].broken || !ok
		for _, p := range bad {
			problems = append(problems, Result{Package: pkg, Status: Failed, Problems: []Problem{p}})
		}
	}
	return pkgs, problems, nil
}

// testsIn returns the test functions of a file, and false when it is not
// valid syntax.
func testsIn(key string, src []byte) (tests []testFunc, bad []Problem, ok bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, key, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, false
	}
	for _, d := range f.Decls {
		fn, isFunc := d.(*ast.FuncDecl)
		if !isFunc || fn.Recv != nil || !isTestName(fn.Name.Name) {
			continue
		}
		pos := fset.Position(fn.Name.Pos())
		if fn.Type.Params.NumFields() != 1 {
			bad = append(bad, Problem{Key: key, Line: pos.Line, Col: pos.Column, Message: fmt.Sprintf("a test function has one parameter: func %s(t)", fn.Name.Name)})
			continue
		}
		tests = append(tests, testFunc{name: fn.Name.Name, key: key, line: pos.Line})
	}
	return tests, bad, true
}

// isTestName reports whether name is Test or Test and then anything but a
// lower-case letter, as in Go: Testify is a helper.
func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	r, _ := utf8.DecodeRuneInString(rest)
	return ok && !unicode.IsLower(r)
}

// pathDir is the folder of key, "." at the root.
func pathDir(key string) string {
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		return key[:i]
	}
	return "."
}
