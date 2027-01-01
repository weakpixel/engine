package library

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// readsRefs reports whether the file at p may name other files, so that
// resolving its package reads it.
func readsRefs(p string) bool { return jsonFile(p) || xmlFile(p) || KindOf(p) == KindScript }

// buildPackage computes the package name from its files (sorted keys) and
// the references of its files that name others (refs, by file): the
// entries that load with it and the packages it uses. extra are the keys
// library.json adds to its entries; one whose file is not in files is
// left out (Scan reports it).
//
// A package depends only on its own files: a reference to another package
// counts as a use when isPackage says that package exists, whether or not
// the referenced file does (Scan reports a missing file as an error). That
// is what lets [Open] resolve one package without listing the others, and
// makes a lazily resolved package equal to the one [Scan] builds.
func buildPackage(name string, files []string, refs map[string][]ref, extra []string, isPackage func(string) bool) Package {
	pkg := Package{Name: name, Files: files}
	own := make(map[string]bool, len(files))
	for _, f := range files {
		own[f] = true
	}
	// have makes the duplicate check below a map lookup: a package of tens of
	// thousands of files made it a quadratic scan of the entries.
	have := map[string]bool{}
	for _, key := range extra {
		if p, _, _ := strings.Cut(key, "#"); own[p] {
			pkg.Entries = append(pkg.Entries, key)
			have[key] = true
		}
	}
	uses := map[string]bool{}
	local := map[string]bool{} // referenced from inside the package
	for _, f := range files {
		for _, r := range refs[f] {
			if r.Path == "" {
				continue
			}
			if other := PackageOf(r.Path); other != "" && other != name && isPackage(other) {
				uses[other] = true
			}
			local[r.Path] = true
		}
	}
	for _, f := range files {
		if entryKind(KindOf(f)) && !local[f] && !have[f] {
			pkg.Entries = append(pkg.Entries, f)
			have[f] = true
		}
	}
	slices.Sort(pkg.Entries)
	pkg.Uses = slices.Sorted(maps.Keys(uses))
	return pkg
}

// lazyCatalog resolves the packages of a library listed from its base one
// at a time, on first use. A package's files, entries and uses depend only
// on its own folder, the root's ignore file and library.json, so nothing
// of one package is read to resolve another.
//
// Resolving has two stages, each done once per package: walking (the
// package's files and ignore rules; needed to read any of its files, since
// an ignore file may hide them) and resolving (the references of its files:
// entries and uses). It is safe for concurrent use.
type lazyCatalog struct {
	base   fs.FS
	cfg    Config
	states map[string]*pkgState // by name; read-only after newLazyCatalog

	// ignore holds the rules known so far: the root's, then each package's
	// once walked. It only grows, as new values (copy on write), so readers
	// never lock.
	ignore atomic.Pointer[Ignore]
	root   *Ignore    // the root's rules alone
	mu     sync.Mutex // serializes publishing ignore rules

	// onDemand reads ignore rules along a key's path instead of walking its
	// package (ensureRules). Set before the first read.
	onDemand bool
	// folders are the folders whose ignore file was looked for that way.
	foldersMu sync.Mutex
	folders   map[string]*folderRules

	all     sync.Once
	catalog *Catalog
}

// pkgState is one package of a lazyCatalog.
type pkgState struct {
	name string

	walkOnce sync.Once
	walked   atomic.Bool // walkOnce ran: the package's ignore rules are all known
	files    []string
	walkErr  error
	light    *Package // name and files only

	// under caches filesUnder, by folder.
	underMu sync.Mutex
	under   map[string][]string

	resolveOnce sync.Once
	pkg         *Package
	err         error
}

// folderRules is the state of one folder's ignore file: read or not. Its
// lock makes concurrent readers of the folder wait for the first one.
type folderRules struct {
	mu   sync.Mutex
	read bool
}

// newLazyCatalog lists the root of base: library.json, the root's ignore
// file and the names of the top folders that may be packages (not
// reserved, not ignored). ig has the rules that hold without a file. It lists the root once and reads nothing below a
// package.
func newLazyCatalog(base fs.FS, ig *Ignore) (*lazyCatalog, error) {
	entries, err := fs.ReadDir(base, ".")
	if err != nil {
		return nil, fmt.Errorf("library: the file system cannot list directories and has no %s (write one with wpix assets catalog): %w", CatalogFile, err)
	}
	cfg, err := readConfig(base)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == IgnoreFile && !e.IsDir() }) {
		data, err := fs.ReadFile(base, IgnoreFile)
		if err != nil {
			return nil, fmt.Errorf("library: list files: %w", err)
		}
		rules, _ := parseIgnore("", data)
		ig.add("", rules)
	}
	c := &lazyCatalog{base: base, cfg: cfg, root: ig, states: map[string]*pkgState{}, folders: map[string]*folderRules{}}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || reservedFolder(name) {
			continue
		}
		if ok, _ := ig.Match(name, true); ok {
			continue
		}
		c.states[name] = &pkgState{name: name}
	}
	c.ignore.Store(ig)
	return c, nil
}

// eagerCatalog is a lazyCatalog whose packages all came from a catalog
// file: nothing is listed or read.
func eagerCatalog(cat *Catalog) *lazyCatalog {
	c := &lazyCatalog{states: map[string]*pkgState{}, catalog: cat}
	c.all.Do(func() {})
	for i := range cat.Packages {
		p := &cat.Packages[i]
		s := &pkgState{name: p.Name, files: p.Files, pkg: p, light: p}
		s.walkOnce.Do(func() {})
		s.walked.Store(true)
		s.resolveOnce.Do(func() {})
		c.states[p.Name] = s
	}
	c.ignore.Store(&Ignore{})
	return c
}

// names returns the names of the top folders that may be packages, sorted.
// A folder without files resolves to no package.
func (c *lazyCatalog) names() []string { return slices.Sorted(maps.Keys(c.states)) }

// walk lists the package's files and reads its ignore files, once, and
// publishes the rules.
func (c *lazyCatalog) walk(s *pkgState) {
	s.walkOnce.Do(func() {
		work := c.root.clone()
		var files []string
		_, s.walkErr = walkFrom(c.base, s.name, work, func(p string) { files = append(files, p) })
		s.files = files
		s.light = &Package{Name: s.name, Files: files}
		c.publish(s.name, work)
		s.walked.Store(true)
	})
}

// publish adds the rules of work below dir to the shared ignore rules.
func (c *lazyCatalog) publish(dir string, work *Ignore) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.ignore.Load().clone()
	for d, rules := range work.rules {
		if d == dir || strings.HasPrefix(d, dir+"/") {
			next.rules[d] = rules
		}
	}
	c.ignore.Store(next)
}

// ensureRules makes the ignore rules that decide on key known, before a read
// of it. Keys outside a package need nothing: the root's rules are known from
// the start. A package is walked for it, except on demand: then only the
// ignore files of the folders on the key's path are read.
func (c *lazyCatalog) ensureRules(key string) {
	s := c.states[PackageOf(key)]
	switch {
	case s == nil || s.walked.Load():
	case c.onDemand:
		c.readPathRules(key)
	default:
		c.walk(s)
	}
}

// readPathRules reads the ignore files of the folders above key, top down,
// each once. It stops at an ignored folder: nothing below it can be
// re-included.
func (c *lazyCatalog) readPathRules(key string) {
	for i := range len(key) {
		if key[i] != '/' {
			continue
		}
		dir := key[:i]
		if ok, _ := c.ignore.Load().Match(dir, true); ok {
			return
		}
		c.readFolderRules(dir)
	}
}

// readFolderRules reads the ignore file of dir, if it has one, and publishes
// its rules. "No ignore file" is remembered too; a failed read is not, so the
// next read of a key below dir tries again.
func (c *lazyCatalog) readFolderRules(dir string) {
	c.foldersMu.Lock()
	f := c.folders[dir]
	if f == nil {
		f = &folderRules{}
		c.folders[dir] = f
	}
	c.foldersMu.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.read {
		return
	}
	// Look in the listing first, as walkFrom does.
	if hasIgnoreFile(c.base, dir) {
		data, err := fs.ReadFile(c.base, path.Join(dir, IgnoreFile))
		if err != nil {
			return
		}
		rules, _ := parseIgnore(dir, data)
		work := &Ignore{}
		work.add(dir, rules)
		c.publish(dir, work)
	}
	f.read = true
}

// filesUnder returns the files of the package in the folder dir and below
// it, sorted, without ignored ones. On demand it lists that folder alone, once;
// otherwise it picks them from the walked package.
func (c *lazyCatalog) filesUnder(s *pkgState, dir string) ([]string, error) {
	if !c.onDemand || s.walked.Load() {
		c.walk(s)
		var out []string
		for _, f := range s.files {
			if strings.HasPrefix(f, dir+"/") {
				out = append(out, f)
			}
		}
		return out, s.walkErr
	}
	s.underMu.Lock()
	defer s.underMu.Unlock()
	if out, ok := s.under[dir]; ok {
		return out, nil
	}
	if !c.hasFolder(dir) {
		return nil, nil
	}
	c.readPathRules(dir)
	work := c.ignore.Load().clone()
	if ok, _ := work.Match(dir, true); ok {
		return nil, nil
	}
	var out []string
	if _, err := walkFrom(c.base, dir, work, func(p string) { out = append(out, p) }); err != nil {
		return out, err
	}
	if s.under == nil {
		s.under = map[string][]string{}
	}
	s.under[dir] = out
	return out, nil
}

// hasFolder reports whether dir, a folder in a package, exists: its parent
// lists it.
func (c *lazyCatalog) hasFolder(dir string) bool {
	parent, name := path.Split(dir)
	if parent == "" {
		return c.states[name] != nil
	}
	entries, err := fs.ReadDir(c.base, path.Clean(parent))
	return err == nil && slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.IsDir() && e.Name() == name })
}

// resolve reads the references of the package's files and builds it, once.
func (c *lazyCatalog) resolve(s *pkgState) {
	c.walk(s)
	s.resolveOnce.Do(func() {
		var errs []error
		if s.walkErr != nil {
			errs = append(errs, s.walkErr)
		}
		refs := map[string][]ref{}
		for _, f := range s.files {
			if !readsRefs(f) {
				continue
			}
			data, err := fs.ReadFile(c.base, f)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			refs[f] = scanRefs(f, data)
		}
		pkg := buildPackage(s.name, s.files, refs, c.cfg.Entries[s.name], func(n string) bool { return c.states[n] != nil })
		s.pkg = &pkg
		if len(errs) > 0 {
			s.err = fmt.Errorf("library: package %s: %w", s.name, errors.Join(errs...))
		}
	})
}

// get returns the resolved package name, and the error that made it
// incomplete. It is false for a folder with no files and for a name that
// is not a top folder.
func (c *lazyCatalog) get(name string) (*Package, error, bool) {
	s := c.states[name]
	if s == nil {
		return nil, nil, false
	}
	c.resolve(s)
	return s.pkg, s.err, len(s.files) > 0
}

// files returns the package name with its name and files only (what a
// mount hook of a used package needs): it walks the package but reads none
// of its files.
func (c *lazyCatalog) files(name string) (*Package, bool) {
	s := c.states[name]
	if s == nil {
		return nil, false
	}
	c.walk(s)
	if s.pkg != nil {
		return s.pkg, len(s.files) > 0
	}
	return s.light, len(s.files) > 0
}

// whole resolves every package and returns them as a catalog.
func (c *lazyCatalog) whole() *Catalog {
	c.all.Do(func() {
		cat := &Catalog{Version: CatalogVersion}
		for _, name := range c.names() {
			if pkg, _, ok := c.get(name); ok {
				cat.Packages = append(cat.Packages, *pkg)
			}
		}
		c.catalog = cat
	})
	return c.catalog
}

// clone returns a copy of ig that can take more rules without changing ig.
func (ig *Ignore) clone() *Ignore {
	out := &Ignore{rules: map[string][]ignoreRule{}}
	if ig != nil {
		out.tests = ig.tests
		for d, rules := range ig.rules {
			out.rules[d] = rules
		}
	}
	return out
}

// ListTree tells fsys that the folder dir (a valid path, "." for the root)
// and everything below it is about to be walked. A file system that lists
// over a network fetches the whole tree at once then, instead of one folder
// per request: it has a method ListTree(dir string) error. For every other
// file system, nil included, it does nothing.
func ListTree(fsys fs.FS, dir string) error {
	if l, ok := fsys.(interface{ ListTree(dir string) error }); ok {
		return l.ListTree(dir)
	}
	return nil
}

// walkFrom is walkLibrary below dir ("." for the root) with the rules of
// ig, which it extends with the ignore files it reads. Only the root walk
// applies the reserved top folders.
func walkFrom(fsys fs.FS, dir string, ig *Ignore, file func(p string)) (bad []error, err error) {
	if err := ListTree(fsys, dir); err != nil {
		return nil, err
	}
	err = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch {
			case p == ".":
				p = ""
			case !strings.Contains(p, "/") && reservedFolder(p):
				return fs.SkipDir
			default:
				if ok, _ := ig.Match(p, true); ok {
					return fs.SkipDir
				}
			}
			// Look in the listing before reading: over HTTP (the editor)
			// a read of a missing file is a request per folder, and a
			// server may answer it with something other than 404.
			if !hasIgnoreFile(fsys, p) {
				return nil
			}
			data, err := fs.ReadFile(fsys, path.Join(p, IgnoreFile))
			if err != nil {
				return err
			}
			rules, errs := parseIgnore(p, data)
			ig.add(p, rules)
			bad = append(bad, errs...)
			return nil
		}
		if !d.Type().IsRegular() || path.Base(p) == IgnoreFile {
			return nil
		}
		if ok, _ := ig.Match(p, false); ok {
			return nil
		}
		if file != nil {
			file(p)
		}
		return nil
	})
	return bad, err
}
