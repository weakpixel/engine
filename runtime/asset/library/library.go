package library

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/weakpixel/asset"
)

// LoadFunc loads key into sc, as asset.Load does for one asset type. It
// must not block.
type LoadFunc func(sc *asset.Scope, key string)

// Library is an asset library opened over a root FS. Create it with [Open],
// hand [Library.FS] to the asset server, then [Library.Attach] the server.
type Library struct {
	fs      *mountFS
	pkgs    *lazyCatalog
	eager   bool // the packages came from a catalog file: all are resolved
	demand  bool // SetOnDemand on a listed base
	loaders map[Kind]LoadFunc
	srv     *asset.Server
	packs   *asset.Store[Pack]
	packOf  map[string]string // pack key -> package name
	pending []*Load
	hooks   []MountHook
	unhooks []UnmountHook
	// readable are the packages whose hooks ran, in that order, so a hook
	// added later catches up (OnMount).
	readable []readablePackage
}

// UnmountHook is called with the name of a package whose last pack was
// unmounted, its files no longer readable: the scope that held the pack
// was released and the pack unloaded. It runs on the goroutine that
// updates the asset server. A package of loose files is never unmounted.
type UnmountHook func(pkg string)

// OnUnmount adds a hook that runs when a package's pack is unmounted (see
// [UnmountHook]).
func (l *Library) OnUnmount(h UnmountHook) { l.unhooks = append(l.unhooks, h) }

// unmounted forgets that pkg is readable and runs the unmount hooks, once
// no pack of pkg is mounted any more (a hot reload mounts the new pack
// before it unmounts the old one).
func (l *Library) unmounted(pkg string) {
	if slices.Contains(l.fs.packages(), pkg) {
		return
	}
	l.readable = slices.DeleteFunc(l.readable, func(r readablePackage) bool { return r.pkg.Name == pkg })
	for _, h := range l.unhooks {
		h(pkg)
	}
}

// readablePackage is a package whose files became readable for a load
// into sc.
type readablePackage struct {
	sc  *asset.Scope
	pkg *Package
}

// MountHook is called when the files of package pkg have become readable
// through [Library.FS] for a load into sc: its pack is mounted, or at once
// for a package of loose files. It runs on the goroutine that calls
// LoadPackage, HoldPackage or Update, before the package's entries start
// loading, so it may read the package's files synchronously (package script
// loads the package's script libraries this way).
//
// A load runs the hooks for the packages it uses first, in the order of
// Package.Uses, and then for the package itself. Each load runs them again,
// so a package that two loads share is reported twice: a hook must be
// idempotent.
//
// On demand ([Library.SetOnDemand]) pkg has its Name only and the used
// packages are not reported: a hook that needs files asks
// [Library.FilesUnder].
type MountHook func(sc *asset.Scope, pkg *Package)

// OnMount adds a hook that runs whenever a package's files become readable
// (see [MountHook]). A hook added after packages became readable (a system
// installed after the engine started loading boot/ and global/) is called
// at once for each of them, in the order they became readable.
func (l *Library) OnMount(h MountHook) {
	l.hooks = append(l.hooks, h)
	for _, r := range l.readable {
		h(r.sc, r.pkg)
	}
}

// Open opens the library at the root of base. If base has an
// assets.catalog.json it is read: every package is known at once. Otherwise
// base is listed, lazily: Open reads only its root (the ignore file and the
// names of the top folders), and a package is listed and its references
// are read the first time something needs it ([Library.Package],
// LoadPackage, HoldPackage, a read of one of its files). Opening costs the
// same for a library of ten files and of fifty thousand; a package costs
// what its own folder holds. Open never checks anything (no image is
// opened, no reference is verified): run wpix assets check, which uses
// [Scan]. A file system that cannot list directories (HTTP) needs a
// catalog. A listed base keeps the rules of its ignore files
// ([IgnoreFile]): [Library.FS] does not serve an ignored file from it, so
// a loose library behaves like its packed or embedded build. Mounted
// overlays are not filtered.
//
// It returns an error for an invalid catalog or library.json, or a base
// without a catalog that cannot be listed.
//
// The files of the game's tests ([TestFile]) are left out like ignored ones,
// unless opts has [WithTests].
func Open(base fs.FS, opts ...Option) (*Library, error) {
	pk, eager, err := loadPackages(base, opts)
	if err != nil {
		return nil, err
	}
	l := &Library{pkgs: pk, eager: eager, loaders: map[Kind]LoadFunc{}, packOf: map[string]string{}}
	packed := map[string]bool{}
	if eager {
		for _, p := range pk.catalog.Packages {
			if p.Pack != "" {
				packed[p.Name] = true
				l.packOf[p.Pack] = p.Name
			}
		}
	}
	l.fs = newMountFS(base, packed)
	l.fs.cat = pk
	return l, nil
}

// loadPackages reads the catalog of base, or starts listing base lazily
// when it has none.
func loadPackages(base fs.FS, opts []Option) (pk *lazyCatalog, eager bool, err error) {
	data, err := fs.ReadFile(base, CatalogFile)
	if err == nil {
		cat, err := ReadCatalog(data)
		if err != nil {
			return nil, false, err
		}
		return eagerCatalog(cat), true, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, fmt.Errorf("library: %s: %w", CatalogFile, err)
	}
	pk, err = newLazyCatalog(base, newIgnore(opts))
	return pk, false, err
}

// FS returns the file system to read assets from: give it to
// asset.Options.FS (game.Config.Library does). It serves the base FS plus
// the mounted packs and overlays, and is safe for concurrent reads.
func (l *Library) FS() fs.FS { return l.fs }

// Catalog returns the library's catalog: every package with its files,
// entries, uses and pack, natively and over HTTP, before anything is
// downloaded. Without a catalog file it resolves every package, which
// lists the whole library and reads its references (once): a tool's call,
// not a running game's. Don't modify it.
func (l *Library) Catalog() *Catalog { return l.pkgs.whole() }

// Packages returns the names of the top folders that may be packages,
// sorted, without resolving any. A folder without files (or with only
// ignored ones) is listed here but has no [Library.Package].
func (l *Library) Packages() []string { return l.pkgs.names() }

// Package returns the package named name ("global", "forest"), resolving
// it on first use: its folder is listed and its references read, nothing of
// any other package. It is false for a name that is no package. A package
// that could not be read completely (a folder that fails to list, a
// reference file that fails to read) is returned with what could be read,
// and the error is in [Load.Err] of every load of it.
func (l *Library) Package(name string) (*Package, bool) {
	pkg, _, ok := l.pkgs.get(name)
	return pkg, ok
}

// SetOnDemand makes the library look only at what is asked for, for a
// program that opens one file of a library of any size (an editor page;
// game.Config.AssetsOnDemand sets it). It has an effect only on a library
// listed from its base ([Library.OnDemand]); one with a catalog knows its
// packages already. Then:
//
//   - [Library.HoldPackage] and [Library.MountPackage] neither list nor read
//     the package. The held Package has its Name only, and only its own mount
//     hooks run: which packages it uses is not known, and all loose files are
//     readable anyway.
//   - A read of a file lists the folders on its path, for their ignore files,
//     instead of the whole package.
//   - [Library.HasPackage] counts a top folder without files as a package.
//
// LoadPackage, Package and Catalog still list and read what they return.
// Call it right after [Open], before anything reads from the library.
func (l *Library) SetOnDemand() {
	if l.eager {
		return
	}
	l.demand = true
	l.pkgs.onDemand = true
}

// OnDemand reports whether [Library.SetOnDemand] is in effect.
func (l *Library) OnDemand() bool { return l.demand }

// HasPackage reports whether the library has a package name. On demand it
// answers from the list of top folders, otherwise like [Library.Package].
func (l *Library) HasPackage(name string) bool {
	if l.demand {
		return l.pkgs.states[name] != nil
	}
	_, ok := l.Package(name)
	return ok
}

// FilesUnder returns the files of package name in its folder dir ("lib", or
// "." for the whole package) and below, as sorted keys without ignored files.
// On demand it lists only that folder. It returns nothing for a package or
// folder that does not exist, and what could be listed with the error.
func (l *Library) FilesUnder(name, dir string) ([]string, error) {
	s := l.pkgs.states[name]
	if s == nil {
		return nil, nil
	}
	return l.pkgs.filesUnder(s, path.Join(name, dir))
}

// packKey returns the pack of package name, "" for loose files.
func (l *Library) packKey(name string) string {
	if !l.eager {
		return ""
	}
	if p, ok := l.Package(name); ok {
		return p.Pack
	}
	return ""
}

// hookPackage returns package name for a mount hook of a package that
// another one uses: its files must be readable, which needs its folder
// listed but none of its references (a world that uses a large art
// package does not read that package's atlases). Without a catalog it has
// the name and files only.
func (l *Library) hookPackage(name string) (*Package, bool) {
	if l.eager {
		return l.Package(name)
	}
	return l.pkgs.files(name)
}

// Mounted returns the names of the packages whose packs are mounted now,
// sorted. With loose files it is always empty: nothing needs mounting.
// Safe to call from any goroutine.
func (l *Library) Mounted() []string { return l.fs.packages() }

// Attach registers the pack asset type on srv, whose Options.FS must be
// [Library.FS]. Call it once, after the server's other loaders are
// registered, on the game goroutine.
//
// It panics with "library: Attach called twice", and like asset.Register
// if srv already has the Pack type.
func (l *Library) Attach(srv *asset.Server) {
	if l.srv != nil {
		panic("library: Attach called twice")
	}
	l.srv = srv
	l.packs = asset.Register[Pack, packData](srv, packLoader{lib: l}, Pack{})
}

// SetLoader makes [Library.LoadPackage] load entries of kind k with fn.
// Entries of a kind without a loader are skipped. game.New registers the
// engine's kinds; a game can replace them or add its own.
func (l *Library) SetLoader(k Kind, fn LoadFunc) { l.loaders[k] = fn }

// Mount serves fsys at prefix on top of the library: keys under prefix
// ("" for the whole root) are read from fsys first and fall through to
// what was mounted before, then to the packs and the base FS. Later mounts
// win, and every Mount stays above the packs, even those mounted after it,
// which makes patches (and later mods) an overlay. Call it on the game
// goroutine; assets already loaded keep their values until they reload.
func (l *Library) Mount(prefix string, fsys fs.FS) {
	l.fs.add(layerOverlay, strings.TrimSuffix(prefix, "/"), fsys)
}

// Unmount removes the newest [Library.Mount] of fsys at prefix and reports
// whether there was one.
func (l *Library) Unmount(prefix string, fsys fs.FS) bool {
	return l.fs.remove(layerOverlay, strings.TrimSuffix(prefix, "/"), fsys)
}

// MountPackage loads the packs of the package name and of the packages it
// uses into sc and blocks until they are mounted, so the package's files
// can be read right away, by LoadSync calls for example. With loose files
// it does nothing. Use it at boot (game.New mounts boot/ or global/ this
// way), never in a running room: it drives the server like
// asset.LoadSync.
//
// It returns the joined errors of the packs that failed, and panics like
// [Library.LoadPackage].
func (l *Library) MountPackage(sc *asset.Scope, name string) error {
	p := l.mustPackage("MountPackage", name, false)
	var errs []error
	for _, pn := range append([]string{p.Name}, p.Uses...) {
		if pack := l.packKey(pn); pack != "" {
			if _, err := asset.LoadSync[Pack](sc, pack); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("library: package %s: %w", name, errors.Join(errs...))
	}
	return nil
}

// mustPackage returns the package name or panics. On demand it has its name
// only, unless full asks for its files and entries.
func (l *Library) mustPackage(op, name string, full bool) *Package {
	if l.srv == nil {
		panic("library: " + op + " before Attach")
	}
	if l.demand && !full && l.HasPackage(name) {
		return &Package{Name: name}
	}
	p, ok := l.Package(name)
	if !ok {
		panic(fmt.Sprintf("library: unknown package %q", name))
	}
	return p
}

// LoadPackage loads the package name into sc and returns at once: it
// mounts the packs of the package and of the packages it uses (in a
// packed build; each pack stays mounted while sc holds it), then loads
// every entry through the loader of its kind. It is the explicit preload of
// a package, for assets code spawns or plays by key. Call
// [Library.Update] after each Server.Update (the engine does) so the
// entries start once the packs are mounted; with loose files they start at
// once.
//
// It panics with "library: unknown package" and with "library:
// LoadPackage before Attach".
func (l *Library) LoadPackage(sc *asset.Scope, name string) *Load {
	return l.start("LoadPackage", sc, name, true)
}

// HoldPackage mounts the packs of the package name and of the packages it
// uses into sc, like [Library.LoadPackage], but loads no entries: the
// package's files become readable for loads that name them. The engine
// calls it before a room of the package spawns. It panics like
// LoadPackage.
func (l *Library) HoldPackage(sc *asset.Scope, name string) *Load {
	return l.start("HoldPackage", sc, name, false)
}

func (l *Library) start(op string, sc *asset.Scope, name string, entries bool) *Load {
	p := l.mustPackage(op, name, entries)
	ld := &Load{lib: l, sc: sc, pkg: p, entries: entries}
	if entries || !l.demand {
		_, ld.resolveErr, _ = l.pkgs.get(name)
	}
	for _, pn := range append([]string{p.Name}, p.Uses...) {
		if pack := l.packKey(pn); pack != "" {
			ld.packs = append(ld.packs, asset.Load[Pack](sc, pack))
		}
	}
	if !ld.advance() {
		l.pending = append(l.pending, ld)
	}
	return ld
}

// Update starts the entries of package loads whose packs are mounted and
// settles those whose packs failed. Call it on the game goroutine after
// Server.Update. With nothing pending it is a length check.
func (l *Library) Update() {
	if len(l.pending) == 0 {
		return
	}
	keep := l.pending[:0]
	for _, ld := range l.pending {
		if !ld.advance() {
			keep = append(keep, ld)
		}
	}
	clear(l.pending[len(keep):])
	l.pending = keep
}

// Load is a package being loaded by [Library.LoadPackage] or held by
// [Library.HoldPackage].
type Load struct {
	lib     *Library
	sc      *asset.Scope
	pkg     *Package
	entries bool // load the package's entries once mounted
	packs   []asset.Handle[Pack]
	started bool  // the packs are mounted (and the entries, if any, started)
	err     error // a pack failed; the entries never start
	// resolveErr is what the package's folder could not give (a listing or
	// a reference file that failed to read): the load goes on with the rest.
	resolveErr error
}

// Package returns the package being loaded.
func (ld *Load) Package() *Package { return ld.pkg }

// Scope returns the scope the package loads into.
func (ld *Load) Scope() *asset.Scope { return ld.sc }

// Mounted reports whether the package's files are readable: its packs (if
// any) are mounted and its entries (for LoadPackage) have started loading.
func (ld *Load) Mounted() bool { return ld.started }

// Progress returns how much is ready and how much there is: the packs
// until they are mounted, then everything the scope needs (sc.Progress).
func (ld *Load) Progress() (ready, total int) {
	if ld.started {
		return ld.sc.Progress()
	}
	for _, h := range ld.packs {
		if ld.lib.packs.Ready(h) {
			ready++
		}
	}
	total = len(ld.packs)
	if ld.entries {
		total += len(ld.pkg.Entries)
	}
	return ready, total
}

// Done reports whether loading has settled: every asset of the scope is
// Ready or Failed, or a pack failed.
func (ld *Load) Done() bool {
	return ld.err != nil || ld.started && ld.sc.Done()
}

// Err returns the failed packs, the failed assets of the scope and the
// error of resolving the package (see [Library.Package]), joined, or nil.
func (ld *Load) Err() error {
	if ld.err != nil {
		return errors.Join(ld.resolveErr, ld.err)
	}
	return errors.Join(ld.resolveErr, ld.sc.Err())
}

// advance starts the entries once every pack is Ready and reports whether
// the load needs no more Updates.
func (ld *Load) advance() bool {
	var errs []error
	for _, h := range ld.packs {
		_, st := ld.lib.packs.Lookup(h)
		switch st {
		case asset.Ready:
		case asset.Failed:
			errs = append(errs, ld.lib.packs.Err(h))
		default:
			return false
		}
	}
	if len(errs) > 0 {
		ld.err = fmt.Errorf("library: package %s: %w", ld.pkg.Name, errors.Join(errs...))
		return true
	}
	for _, name := range append(slices.Clone(ld.pkg.Uses), ld.pkg.Name) {
		pkg, ok := ld.pkg, true
		if name != ld.pkg.Name {
			pkg, ok = ld.lib.hookPackage(name)
		}
		if !ok {
			continue
		}
		ld.lib.markReadable(ld.sc, pkg)
		for _, h := range ld.lib.hooks {
			h(ld.sc, pkg)
		}
	}
	if ld.entries {
		for _, key := range ld.pkg.Entries {
			p, _, _ := strings.Cut(key, "#")
			if fn := ld.lib.loaders[KindOf(p)]; fn != nil {
				fn(ld.sc, key)
			}
		}
	}
	ld.started = true
	return true
}

// markReadable records that pkg's files are readable for a load into sc,
// once per package.
func (l *Library) markReadable(sc *asset.Scope, pkg *Package) {
	for _, r := range l.readable {
		if r.pkg.Name == pkg.Name {
			return
		}
	}
	l.readable = append(l.readable, readablePackage{sc: sc, pkg: pkg})
}
