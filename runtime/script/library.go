package script

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script/decl"
)

// libraries are the script libraries a runtime has loaded, by import path:
// the library's folder, "global/lib/combat". The importer reads them from
// the asset workers that compile scripts; everything else runs on the
// game's goroutine.
type libraries struct {
	mu     sync.Mutex
	byPath map[string]*scriptLibrary
	// scratch is the list reloadLibraries reuses.
	scratch []*scriptLibrary
}

// scriptLibrary is one library folder. It stays when it fails or its
// package unmounts, so a second mount of the package does not report a
// failure again, and a remount binds the handle that importers compiled
// against.
type scriptLibrary struct {
	path   string
	files  []string
	handle *goscript.Library
	state  libraryState
	prog   *goscript.Program // nil unless loaded
	// shapes are the components the first version declared, by key, with
	// the types they got; nil before the first version was read.
	shapes map[string]reflect.Type
	// watch follows the files for hot reload; shared by the versions.
	watch *libraryWatch
	// deps holds the assets of the constant keys the library passes to
	// exported functions, like Script.deps; nil when it passes none.
	deps *asset.Scope
}

// ready reports whether the assets of the constant keys of the library and
// of the libraries it imports, transitively, have finished loading, so a
// system that starts on it finds them loaded (see Script.DepsDone). A
// library that is not loaded counts as ready: its use fails on its own.
func (rt *Runtime) libraryReady(path string, depth int) bool {
	l := rt.libs.get(path)
	if l == nil || l.state != libraryLoaded {
		return true
	}
	if l.deps != nil && !l.deps.Done() {
		return false
	}
	if depth > 16 { // cycles are errors at load; this only bounds the walk
		return true
	}
	for _, imp := range l.prog.Imports() {
		if !rt.libraryReady(imp, depth+1) {
			return false
		}
	}
	return true
}

// libraryState is where a library is.
type libraryState uint8

const (
	libraryLoaded    libraryState = iota // bound: importers can use it
	libraryFailed                        // reported; loaded again only after its package unmounts
	libraryUnmounted                     // its package is not mounted: loaded again on the next mount
)

// get returns the library at import path p, or nil.
func (ls *libraries) get(p string) *scriptLibrary {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return ls.byPath[p]
}

// put records l.
func (ls *libraries) put(l *scriptLibrary) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.byPath[l.path] = l
}

// installLibraries makes the runtime load script libraries: through the
// asset library's mount hook when the engine has one (packages already
// readable, boot/ and global/, are loaded at once), else by listing the
// asset root now. An on-demand asset library does not know which packages a
// held one uses, but all its files are readable: the libraries of every
// package load now, together, so that they can import each other.
func (rt *Runtime) installLibraries() {
	rt.libs.byPath = map[string]*scriptLibrary{}
	rt.env.SetImporter(rt.importLibrary)
	if lib := rt.engine.Library(); lib != nil {
		fsys := lib.FS()
		if lib.OnDemand() {
			rt.loadLibraries(fsys, rt.packageLibraryFiles(lib, lib.Packages()...))
			return
		}
		lib.OnMount(func(_ *asset.Scope, pkg *library.Package) {
			rt.loadLibraries(fsys, rt.packageLibraryFiles(lib, pkg.Name))
		})
		lib.OnUnmount(rt.unmountLibraries)
		return
	}
	if fsys := rt.engine.FS(); fsys != nil {
		files, err := libraryFiles(fsys)
		if err != nil {
			rt.report(err)
			return
		}
		rt.loadLibraries(fsys, files)
	}
}

// packageLibraryFiles returns the files in the library folders of the
// packages: <package>/lib/, and all of the package lib, which is the asset
// root's own library folder. A folder that cannot be listed is reported.
func (rt *Runtime) packageLibraryFiles(lib *library.Library, packages ...string) []string {
	var out []string
	for _, name := range packages {
		dir := LibraryDir
		if name == LibraryDir {
			dir = "."
		}
		files, err := lib.FilesUnder(name, dir)
		if err != nil {
			rt.report(fmt.Errorf("script: listing the script libraries of package %s: %w", name, err))
		}
		out = append(out, files...)
	}
	return out
}

// libraryFiles lists the script files in the library folders of fsys, the
// asset root of a game without an asset library: lib/<name>/*.gs and
// <package>/lib/<name>/*.gs, plus files directly in a lib/ folder, which
// loadLibraries reports.
func libraryFiles(fsys fs.FS) ([]string, error) {
	if _, err := fs.ReadDir(fsys, "."); err != nil {
		return nil, fmt.Errorf("script: listing the asset root for script libraries: %w (a file system that cannot list folders needs the asset library, which serves a catalog)", err)
	}
	var files []string
	for _, pattern := range []string{"lib/*.gs", "lib/*/*.gs", "*/lib/*.gs", "*/lib/*/*.gs"} {
		m, err := fs.Glob(fsys, pattern)
		if err != nil {
			return nil, err
		}
		files = append(files, m...)
	}
	slices.Sort(files)
	return files, nil
}

// loadLibraries loads the libraries among files (root-relative keys, as a
// package lists them) that are not loaded yet. Libraries that import each
// other load in import order; a library whose imports form a cycle, or
// import a library that failed, fails. Problems go to OnError.
func (rt *Runtime) loadLibraries(fsys fs.FS, files []string) {
	dirs := map[string][]string{}
	for _, f := range files {
		if !fileformat.HasSuffix(f, Suffix) {
			continue
		}
		name, inLib := LibraryOf(f)
		if !inLib {
			continue
		}
		if name == "" {
			rt.report(checkFileKind(f, ""))
			continue
		}
		dir := path.Dir(f)
		if l := rt.libs.get(dir); l == nil || l.state == libraryUnmounted {
			dirs[dir] = append(dirs[dir], f)
		}
	}
	if len(dirs) == 0 {
		return
	}
	srcs := map[string][]goscript.SourceFile{}
	imports := map[string][]string{}
	for dir, names := range dirs {
		for _, f := range names {
			data, err := readFile(fsys, f)
			if err != nil {
				rt.report(err)
				continue
			}
			srcs[dir] = append(srcs[dir], goscript.SourceFile{Name: f, Src: data})
			paths, _ := goscript.ImportPaths(f, data) // a syntax error is reported by the compile
			imports[dir] = append(imports[dir], paths...)
		}
	}
	for _, dir := range importOrder(dirs, imports, rt.report) {
		rt.loadLibrary(dir, srcs[dir])
	}
}

// readFile reads f from fsys, naming it in the error.
func readFile(fsys fs.FS, f string) ([]byte, error) {
	data, err := fs.ReadFile(fsys, f)
	if err != nil {
		return nil, fmt.Errorf("script: library file %s: %w", f, err)
	}
	return data, nil
}

// importOrder returns the library folders of dirs so that each comes after
// the folders of dirs it imports. A cycle is reported once and its
// libraries are left out.
func importOrder(dirs map[string][]string, imports map[string][]string, report func(error)) []string {
	keys := slices.Sorted(func(yield func(string) bool) {
		for d := range dirs {
			if !yield(d) {
				return
			}
		}
	})
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var order, stack []string
	var visit func(d string) bool
	visit = func(d string) bool {
		switch state[d] {
		case done:
			return true
		case visiting:
			i := slices.Index(stack, d)
			cycle := append(slices.Clone(stack[i:]), d)
			report(fmt.Errorf("script: import cycle between script libraries: %s", strings.Join(cycle, " -> ")))
			return false
		}
		state[d] = visiting
		stack = append(stack, d)
		ok := true
		for _, p := range imports[d] {
			if _, local := dirs[p]; local && !visit(p) {
				ok = false
			}
		}
		stack = stack[:len(stack)-1]
		state[d] = done
		if ok {
			order = append(order, d)
		}
		return ok
	}
	for _, d := range keys {
		visit(d)
	}
	return order
}

// loadLibrary loads the library in folder dir from its files, on the
// first mount of its package or a mount after an unmount: it registers the
// components the files declare (once per runtime), compiles the rest, runs
// its top-level initializers and init functions, and binds it for
// importers. It starts watching the files for hot reload.
func (rt *Runtime) loadLibrary(dir string, files []goscript.SourceFile) {
	l := &scriptLibrary{path: dir, state: libraryFailed} // failed until bound
	if prev := rt.libs.get(dir); prev != nil {
		l.handle, l.shapes = prev.handle, prev.shapes
	} else {
		l.handle = goscript.NewLibrary(dir)
	}
	for _, f := range files {
		l.files = append(l.files, f.Name)
	}
	l.watch = rt.watchLibrary(dir, l.files)
	rt.libs.put(l)
	if len(files) == 0 {
		return
	}
	next, err := rt.buildLibrary(l, files)
	if err != nil {
		rt.report(err)
		return
	}
	rt.libs.put(next)
}

// buildLibrary compiles and loads a version of library l from files and
// binds it. The first version of a library in this runtime registers its
// components; later ones keep the registered types and report a change of
// their shapes (D2). It returns the loaded library, or an error with l
// left as it is (still bound to its last good version, if any).
func (rt *Runtime) buildLibrary(l *scriptLibrary, files []goscript.SourceFile) (*scriptLibrary, error) {
	comps, err := parseComponents(files)
	if err != nil {
		return nil, err
	}
	shapes := componentShapes(comps)
	if l.shapes == nil {
		for _, c := range comps {
			if err := rt.addComponent(c.Schema); err != nil {
				rt.report(fmt.Errorf("%s: component %s: %w (skipped)", c.file, c.Schema.Key(), err))
			}
		}
		l.shapes = shapes // even when the code fails: the types are registered now
	} else if !maps.Equal(shapes, l.shapes) {
		rt.report(fmt.Errorf("%s: components changed: restart the game to apply", l.path))
	}
	stripped := make([]goscript.SourceFile, len(files))
	for i, f := range files {
		stripped[i] = goscript.SourceFile{Name: f.Name, Src: decl.Strip(f.Src, comps.of(f.Name))}
	}
	prog, err := goscript.CompileFiles(l.path, stripped, rt.env)
	if err != nil {
		return nil, err
	}
	if err := checkFileKind(files[0].Name, prog.Package()); err != nil {
		return nil, err
	}
	deps, err := rt.scriptDeps(l.path, prog)
	if err != nil {
		return nil, err
	}
	mod, err := rt.loadModule(prog)
	if err != nil {
		if deps != nil {
			deps.Release()
		}
		return nil, err
	}
	l.handle.Bind(mod)
	rt.noteImports(l.path, prog)
	if l.deps != nil {
		l.deps.Release() // the new version holds its own scope, so shared keys stay loaded
	}
	return &scriptLibrary{path: l.path, files: l.files, handle: l.handle, state: libraryLoaded, prog: prog, shapes: l.shapes, watch: l.watch, deps: deps}, nil
}

// fileComponent is a component declaration and the file it is in.
type fileComponent struct {
	decl.Component
	file string
}

// fileComponents are the component declarations of a library.
type fileComponents []fileComponent

// of returns the declarations in file.
func (cs fileComponents) of(file string) []decl.Component {
	var out []decl.Component
	for _, c := range cs {
		if c.file == file {
			out = append(out, c.Component)
		}
	}
	return out
}

// parseComponents reads the component declarations of a library's files.
func parseComponents(files []goscript.SourceFile) (fileComponents, error) {
	var out fileComponents
	var errs []error
	for _, f := range files {
		df, err := decl.Parse(f.Name, f.Src)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, c := range df.Components {
			out = append(out, fileComponent{Component: c, file: f.Name})
		}
	}
	return out, errors.Join(errs...)
}

// componentShapes returns the Go type each component would get, by key:
// two versions of a library declare the same components when these are
// equal (doc comments and editor hints may differ). A component whose type
// cannot be built is left out; registering it reports why.
func componentShapes(comps fileComponents) map[string]reflect.Type {
	shapes := map[string]reflect.Type{}
	for _, c := range comps {
		if t, err := god.SchemaComponentType(c.Schema.Key(), c.Schema.Schema); err == nil {
			shapes[c.Schema.Key()] = t
		}
	}
	return shapes
}

// addComponent registers the component of a library with god and the ECS,
// and adds it to the script environment: the type comp.<key> and the
// Entity field <key>. A component already in the environment (declared the
// same way by another library or an earlier load, or by the GOD file an
// editor read) is only checked.
func (rt *Runtime) addComponent(s god.ComponentSchema) error {
	if err := god.RegisterSchemaComponent(s); err != nil {
		return err
	}
	c, _ := god.LookupComponent(s.Group, s.Name)
	key := c.Key()
	if _, ok := rt.entityType.Fields[key]; ok {
		return nil // only this goroutine adds fields, so reading here is safe
	}
	st := componentType(c)
	if st == nil {
		return fmt.Errorf("its type has no script form")
	}
	rt.byScriptType[st.t] = st
	rt.env.Type(st.t)
	rt.env.AddField(rt.entityType, key, rt.componentField(st))
	return nil
}

// loadModule instantiates a library's program on the runtime's VM. Its
// initializers run outside a script call: they can compute values but not
// change the world.
func (rt *Runtime) loadModule(prog *goscript.Program) (*goscript.Module, error) {
	if rt.begin(nil) {
		defer rt.end()
	}
	return rt.vm.Load(prog)
}

// importLibrary is the runtime's goscript importer: it resolves an import
// path to a loaded library. Imports name a library folder from the asset
// root, "global/lib/combat".
func (rt *Runtime) importLibrary(p string) (*goscript.Library, error) {
	if name, inLib := LibraryOf(p + "/x" + Suffix); !inLib || name == "" {
		return nil, fmt.Errorf("not a script library: an import names a library folder, <package>/%s/<name>", LibraryDir)
	}
	l := rt.libs.get(p)
	switch {
	case l == nil:
		return nil, errors.New("no such script library is loaded (is its package mounted?)")
	case l.state == libraryFailed:
		return nil, errors.New("the library failed to load")
	case l.state == libraryUnmounted:
		return nil, errors.New("its package is not mounted")
	}
	return l.handle, nil
}

// unmountLibraries unbinds the libraries of package pkg, whose files are
// no longer readable: a script that reaches one fails at the call with
// "library "<path>" is not loaded". The components stay registered, so
// entities that hold them keep working. The libraries load again, with
// fresh vars, when the package mounts again.
func (rt *Runtime) unmountLibraries(pkg string) {
	prefix := pkg + "/" + LibraryDir + "/"
	rt.libs.mu.Lock()
	defer rt.libs.mu.Unlock()
	for p, l := range rt.libs.byPath {
		if strings.HasPrefix(p, prefix) {
			l.handle.Bind(nil)
			l.watch.release()
			if l.deps != nil {
				l.deps.Release()
			}
			rt.libs.byPath[p] = &scriptLibrary{path: p, files: l.files, handle: l.handle, state: libraryUnmounted, shapes: l.shapes}
		}
	}
}
