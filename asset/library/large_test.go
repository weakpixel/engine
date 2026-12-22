package library

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

// countingFS counts what a library reads from its base: every Open (which
// ReadFile and Stat go through unless the base has its own), ReadFile,
// ReadDir and Stat, by path. It is the stand-in for an HTTP file system,
// where each of these is a request.
type countingFS struct {
	fsys fs.FS
	mu   sync.Mutex
	n    map[string]int // "open", "readfile", "readdir", "stat" + " " + path
}

func newCountingFS(fsys fs.FS) *countingFS {
	return &countingFS{fsys: fsys, n: map[string]int{}}
}

func (c *countingFS) count(op, name string) {
	c.mu.Lock()
	c.n[op+" "+name]++
	c.mu.Unlock()
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.count("open", name)
	return c.fsys.Open(name)
}

func (c *countingFS) ReadFile(name string) ([]byte, error) {
	c.count("readfile", name)
	return fs.ReadFile(c.fsys, name)
}

func (c *countingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	c.count("readdir", name)
	return fs.ReadDir(c.fsys, name)
}

func (c *countingFS) Stat(name string) (fs.FileInfo, error) {
	c.count("stat", name)
	return fs.Stat(c.fsys, name)
}

// reset forgets the counts so far.
func (c *countingFS) reset() {
	c.mu.Lock()
	clear(c.n)
	c.mu.Unlock()
}

// total counts the reads of ops ("open", "readfile", "readdir", "stat"; none
// means all) of paths that have prefix.
func (c *countingFS) total(prefix string, ops ...string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for k, n := range c.n {
		op, p, _ := strings.Cut(k, " ")
		if len(ops) > 0 && !contains(ops, op) {
			continue
		}
		if prefix == "" || p == prefix || strings.HasPrefix(p, prefix+"/") {
			total += n
		}
	}
	return total
}

// files counts the reads of ops of paths with the suffix.
func (c *countingFS) files(suffix string, ops ...string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for k, n := range c.n {
		op, p, _ := strings.Cut(k, " ")
		if len(ops) > 0 && !contains(ops, op) {
			continue
		}
		if strings.HasSuffix(p, suffix) {
			total += n
		}
	}
	return total
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Sizes of the synthetic large library: big/ stands for a 50k-file art pack
// that the game uses by key.
const (
	largeFolders = 500
	largePNGs    = 10000
	largeAtlases = 100
)

// largeLibrary is a library with a small global/ (a script library, a level,
// an atlas), a level package forest/ that uses one texture of big/, and big/
// itself: largePNGs textures over largeFolders folders, largeAtlases tileset
// XMLs and an .assetignore. File data is tiny; only the number of files
// matters.
func largeLibrary() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	m := fstest.MapFS{
		"global/lib/ai/ai.gs":        f("fn think() {}\n"),
		"global/ui/panel.sheet.json": f(`{"image": "panel.png", "frameWidth": 8, "frameHeight": 8}`),
		"global/ui/panel.png":        f("png"),
		"forest/cave.level.json":     f(`{"objects": [{"components": {"Sprite": {"Sprite": "big/f0/t0.png"}}}]}`),
		"big/.assetignore":           f("*.psd\n"),
		"big/f0/source.psd":          f("psd"),
		"big/f0/notes.txt":           f("not a texture"),
		"big/readme.json":            f(`{"note": "big"}`),
		"_sources/big.zip":           f("zip"),
		"library.json":               f(`{}`),
	}
	for i := range largePNGs {
		folder := i % largeFolders
		m[fmt.Sprintf("big/f%d/t%d.png", folder, i/largeFolders)] = f("png")
	}
	for i := range largeAtlases {
		m[fmt.Sprintf("big/atlas/a%d.tsx", i)] = f(fmt.Sprintf(`<tileset name="a" tilewidth="1" tileheight="1"><image source="../f%d/t0.png" width="1" height="1"/></tileset>`, i))
	}
	return m
}

// TestOpenReadsNoImages checks that Open opens no image and reads nothing
// below the root: it lists the root, reads its ignore file and library.json.
func TestOpenReadsNoImages(t *testing.T) {
	cfs := newCountingFS(largeLibrary())
	if _, err := Open(cfs); err != nil {
		t.Fatal(err)
	}
	if n := cfs.files(".png"); n != 0 {
		t.Errorf("Open touched %d images, want 0", n)
	}
	t.Logf("Open: %d reads in all", cfs.total(""))
}

// TestOpenListsOnlyRoot checks that Open lists the root and nothing below
// the packages.
func TestOpenListsOnlyRoot(t *testing.T) {
	cfs := newCountingFS(largeLibrary())
	lib, err := Open(cfs)
	if err != nil {
		t.Fatal(err)
	}
	if n := cfs.total("", "readdir"); n != 1 || cfs.total(".", "readdir") != 1 {
		t.Errorf("Open listed %d folders, want only the root", n)
	}
	for _, pkg := range []string{"global", "forest", "big"} {
		if n := cfs.total(pkg); n != 0 {
			t.Errorf("Open read %d times below %s/, want 0", n, pkg)
		}
	}
	if got, want := lib.Packages(), []string{"big", "forest", "global"}; !slices.Equal(got, want) {
		t.Errorf("Packages = %q, want %q", got, want)
	}
}

// TestHoldResolvesOnlyItsUses checks that holding or loading a package reads
// its own folder and the folders of the packages it uses (their files, not
// their references), and nothing of the others.
func TestHoldResolvesOnlyItsUses(t *testing.T) {
	cfs := newCountingFS(largeLibrary())
	lib, srv := open(t, cfs)
	cfs.reset()

	ld := lib.HoldPackage(srv.NewScope("global"), "global")
	settle(t, lib, srv, ld)
	if n := cfs.total("big") + cfs.total("forest"); n != 0 {
		t.Errorf("holding global read %d times below big/ and forest/, want 0", n)
	}
	if n := cfs.total("global"); n == 0 {
		t.Error("holding global read nothing of global")
	}

	// forest uses big: big's folders are listed so that its files are
	// readable, but none of its references are read.
	cfs.reset()
	ld = lib.HoldPackage(srv.NewScope("forest"), "forest")
	settle(t, lib, srv, ld)
	if n := cfs.files(".png"); n != 0 {
		t.Errorf("holding forest opened %d images", n)
	}
	if n := cfs.files(".tsx"); n != 0 {
		t.Errorf("holding forest read %d tilesets of big, want 0", n)
	}
	if pkg, _ := lib.Package("forest"); !slices.Equal(pkg.Uses, []string{"big"}) {
		t.Errorf("forest uses %q, want [big]", pkg.Uses)
	}
}

// TestResolveReadsNoImages checks that resolving the large package reads its
// reference files and no image.
func TestResolveReadsNoImages(t *testing.T) {
	cfs := newCountingFS(largeLibrary())
	lib, err := Open(cfs)
	if err != nil {
		t.Fatal(err)
	}
	pkg, ok := lib.Package("big")
	if !ok {
		t.Fatal("no package big")
	}
	if n := cfs.files(".png"); n != 0 {
		t.Errorf("resolving big opened %d images, want 0", n)
	}
	if n := cfs.files(".tsx", "readfile", "open"); n != largeAtlases {
		t.Errorf("resolving big read %d tilesets, want %d", n, largeAtlases)
	}
	if len(pkg.Files) != largePNGs+largeAtlases+2 { // + notes.txt, readme.json; source.psd is ignored
		t.Errorf("big has %d files, want %d", len(pkg.Files), largePNGs+largeAtlases+2)
	}
}

// BenchmarkOpenLarge is the cost of Open over the large library, on a
// plain in-memory file system.
func BenchmarkOpenLarge(b *testing.B) {
	m := largeLibrary()
	b.ResetTimer()
	for range b.N {
		if _, err := Open(m); err != nil {
			b.Fatal(err)
		}
	}
}
