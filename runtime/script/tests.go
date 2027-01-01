package script

import (
	"errors"
	"fmt"
	"path"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// errTestPlace is the error for a test file that no package can hold.
func errTestPlace(key string) error {
	return fmt.Errorf("%s: a test file (*%s) goes in the folder of the script library it tests, or directly in %s/", key, library.TestSuffix, library.TestPackage)
}

// TestPackageOf returns the import path of the package of the test file key:
// the folder of the script library it is in, or library.TestPackage. Any
// other place is an error.
func TestPackageOf(key string) (string, error) {
	dir := path.Dir(key)
	if name, _ := LibraryOf(key); name != "" || dir == library.TestPackage {
		return dir, nil
	}
	return "", errTestPlace(key)
}

// isOtherTest reports whether f is a test file that this runtime does not
// run: the game does not know its tests, and a package's tests run without
// those of the packages it imports, as in Go.
func (rt *Runtime) isOtherTest(f string) bool {
	return library.IsTestScript(f) && (rt.tests == "" || path.Dir(f) != rt.tests)
}

// LoadTests compiles the package tests, the test files directly in the folder
// library.TestPackage, when Config.Tests names it, so that [Runtime.CallFunc]
// finds its functions. The tests of a library are loaded with the library and
// need no call. Hold the asset package before, so that the packages it imports
// are mounted. It returns every problem of the files.
func (rt *Runtime) LoadTests() error {
	lib := rt.engine.Library()
	if rt.tests != library.TestPackage || lib == nil {
		return nil
	}
	files, err := lib.FilesUnder(library.TestPackage, ".")
	if err != nil {
		return err
	}
	var srcs []goscript.SourceFile
	for _, f := range files {
		if !library.IsTestScript(f) || path.Dir(f) != library.TestPackage {
			continue
		}
		data, err := readFile(lib.FS(), f)
		if err != nil {
			return err
		}
		srcs = append(srcs, goscript.SourceFile{Name: f, Src: data})
	}
	if len(srcs) == 0 {
		return fmt.Errorf("%s/ has no test files", library.TestPackage)
	}
	next, err := rt.buildLibrary(rt.addLibrary(library.TestPackage, srcs), srcs)
	if err != nil {
		return err
	}
	rt.libs.put(next)
	return nil
}

// TestsReady reports whether the package Config.Tests names is loaded, with
// the assets that the constant keys in its code name.
func (rt *Runtime) TestsReady() bool {
	rt.pollLibraries()
	l := rt.libs.get(rt.tests)
	return l != nil && l.state == libraryLoaded && rt.libraryReady(rt.tests, 0)
}

// checkTestDeclarations reports the components and resources that test files
// declare: the editor and the GOD files do not know them.
func checkTestDeclarations(ds declarations) error {
	var errs []error
	for _, list := range [][]fileDeclaration{ds.components, ds.resources} {
		for _, d := range list {
			if library.IsTestScript(d.file) {
				errs = append(errs, fmt.Errorf("%s: a test file cannot declare components or resources: move %s to a library, such as %s/%s/<name>/", d.file, d.TypeName, library.TestPackage, LibraryDir))
			}
		}
	}
	return errors.Join(errs...)
}

// Close releases what the runtime holds in tables of the whole process. A
// program that makes engine after engine, such as a test run, calls it after
// Engine.Close; neither the Engine nor a value of its scripts may be used
// afterwards.
func (rt *Runtime) Close() {
	for _, t := range []*goscript.Type{rt.entityType, rt.worldType, rt.resType, rt.queryType} {
		t.Release()
	}
}
