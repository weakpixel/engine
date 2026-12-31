package script

import (
	"slices"
	"strings"
	"sync"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/goscript"
)

// librarySource is the text of a library file, loaded as an asset only so
// that the asset server's hot reload reports its changes: the mount hook
// reads the files directly, because a library must be loaded before the
// scripts of its package compile.
type librarySource struct{ src []byte }

type librarySourceLoader struct{}

func (librarySourceLoader) Decode(_ *asset.DecodeContext, data []byte) ([]byte, error) {
	return data, nil
}

func (librarySourceLoader) Finish(_ *asset.FinishContext, data []byte) (librarySource, error) {
	return librarySource{src: data}, nil
}

func (librarySourceLoader) Unload(*librarySource) {}

// libraryWatch follows the files of one library. Used on the game's
// goroutine only.
type libraryWatch struct {
	scope   *asset.Scope
	files   []asset.Handle[librarySource]
	names   []string
	version []uint32 // the version last loaded, 0 until the file is Ready
}

// watchLibrary starts loading the files of library dir as sources.
func (rt *Runtime) watchLibrary(dir string, names []string) *libraryWatch {
	w := &libraryWatch{scope: rt.engine.Assets().NewScope("script library " + dir), names: names, version: make([]uint32, len(names))}
	for _, n := range names {
		w.files = append(w.files, asset.Load[librarySource](w.scope, n))
	}
	return w
}

// release stops watching. A nil watch does nothing.
func (w *libraryWatch) release() {
	if w != nil && w.scope != nil {
		w.scope.Release()
		w.scope = nil
	}
}

// changed reports whether a file changed since the version last loaded
// and returns the files' sources. It returns false while a file is still
// loading or reloading, and records the first Ready versions as loaded.
func (w *libraryWatch) changed(store *asset.Store[librarySource]) ([]goscript.SourceFile, bool) {
	if w == nil || w.scope == nil {
		return nil, false
	}
	changed := false
	for i, h := range w.files {
		if _, st := store.Lookup(h); st != asset.Ready {
			return nil, false
		}
		v := store.Version(h)
		if w.version[i] == 0 {
			w.version[i] = v
		} else if v != w.version[i] {
			changed = true
		}
	}
	if !changed {
		return nil, false
	}
	srcs := make([]goscript.SourceFile, len(w.files))
	for i, h := range w.files {
		w.version[i] = store.Version(h)
		srcs[i] = goscript.SourceFile{Name: w.names[i], Src: store.Get(h).src}
	}
	return srcs, true
}

// sources returns the files' current sources, or false while one is not
// Ready.
func (w *libraryWatch) sources(store *asset.Store[librarySource]) ([]goscript.SourceFile, bool) {
	if w == nil || w.scope == nil {
		return nil, false
	}
	srcs := make([]goscript.SourceFile, len(w.files))
	for i, h := range w.files {
		s, st := store.Lookup(h)
		if st != asset.Ready {
			return nil, false
		}
		srcs[i] = goscript.SourceFile{Name: w.names[i], Src: s.src}
	}
	return srcs, true
}

// importGraph records which scripts and libraries import each library, so
// a reload that changes an exported constant recompiles them. Scripts are
// recorded from the asset workers that compile them.
type importGraph struct {
	mu sync.Mutex
	// by is the importers of a library path: script keys and library paths.
	by map[string][]string
}

// noteImports records that importer (a script key or a library path)
// imports the libraries prog imports.
func (rt *Runtime) noteImports(importer string, prog *goscript.Program) {
	g := &rt.importers
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.by == nil {
		g.by = map[string][]string{}
	}
	for _, p := range prog.Imports() {
		if !slices.Contains(g.by[p], importer) {
			g.by[p] = append(g.by[p], importer)
		}
	}
}

// importersOf returns the importers recorded for library p.
func (rt *Runtime) importersOf(p string) []string {
	g := &rt.importers
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.by[p])
}

// pollLibraries reloads the libraries whose files changed, once per tick:
// the behavior runners and script systems call it before they run, so a
// changed library is live before the first script of the tick reaches it.
func (rt *Runtime) pollLibraries() {
	if t := rt.engine.Tick(); t != rt.polled || !rt.pollDone {
		rt.polled, rt.pollDone = t, true
		rt.reloadLibraries()
	}
}

// reloadLibraries loads a new version of each library whose files changed
// (D2, D13): the functions swap live for every importer, with fresh vars
// and init run again. A new version that fails keeps the last good one
// and is reported.
func (rt *Runtime) reloadLibraries() {
	if len(rt.libs.byPath) == 0 { // read on the game goroutine, the only writer
		return
	}
	store := asset.StoreOf[librarySource](rt.engine.Assets())
	rt.libs.mu.Lock()
	libs := rt.libs.scratch[:0] // reused: polling allocates nothing
	for _, l := range rt.libs.byPath {
		libs = append(libs, l)
	}
	rt.libs.scratch = libs
	rt.libs.mu.Unlock()
	slices.SortFunc(libs, func(a, b *scriptLibrary) int { return strings.Compare(a.path, b.path) })
	for _, l := range libs {
		if l.state == libraryUnmounted {
			continue
		}
		if srcs, ok := l.watch.changed(store); ok {
			rt.reloadLibrary(l, srcs, store)
		}
	}
}

// reloadLibrary loads srcs as the new version of l. When the exported
// constants changed, or l had failed (its importers failed too), the
// importers are recompiled: scripts through the asset server, libraries
// at once.
func (rt *Runtime) reloadLibrary(l *scriptLibrary, srcs []goscript.SourceFile, store *asset.Store[librarySource]) {
	next, err := rt.buildLibrary(l, srcs)
	if err != nil {
		rt.report(err)
		return
	}
	rt.libs.put(next)
	rt.keepResourceStart(l.path) // for a library whose first versions failed
	if l.prog != nil && l.prog.SameConsts(next.prog) {
		return
	}
	var scripts []string
	for _, imp := range rt.importersOf(l.path) {
		dep := rt.libs.get(imp)
		if dep == nil {
			scripts = append(scripts, imp)
			continue
		}
		if dep.state == libraryUnmounted {
			continue
		}
		if srcs, ok := dep.watch.sources(store); ok {
			rt.reloadLibrary(dep, srcs, store)
		}
	}
	if len(scripts) > 0 {
		rt.engine.Assets().Changed(scripts...)
	}
}
