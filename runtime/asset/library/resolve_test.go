package library

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

// TestLazyMatchesScan checks that the packages a library resolves on demand
// are the ones Scan builds, for every fixture of the package tests and the
// large library: both go through buildPackage.
func TestLazyMatchesScan(t *testing.T) {
	tests := []struct {
		name string
		fsys fs.FS
	}{
		{"fixture", fixture()},
		{"ignore", ignoreFixture()},
		{"large", largeLibrary()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, _, err := Scan(tt.fsys)
			if err != nil {
				t.Fatal(err)
			}
			lib, err := Open(tt.fsys)
			if err != nil {
				t.Fatal(err)
			}
			// One package at a time, in reverse order: no package depends on
			// another having been resolved first.
			names := lib.Packages()
			slices.Reverse(names)
			for _, name := range names {
				got, ok := lib.Package(name)
				wp, wok := want.Package(name)
				if ok != wok {
					t.Errorf("package %s: lazy has it = %v, Scan has it = %v", name, ok, wok)
					continue
				}
				if ok && !bytes.Equal((&Catalog{Packages: []Package{*got}}).Encode(), (&Catalog{Packages: []Package{*wp}}).Encode()) {
					t.Errorf("package %s differs:\nlazy: %+v\nscan: %+v", name, *got, *wp)
				}
			}
			if got := lib.Catalog().Encode(); !bytes.Equal(got, want.Encode()) {
				t.Errorf("Catalog differs from Scan:\n%s\nwant:\n%s", got, want.Encode())
			}
		})
	}
}

// TestLazyPackageIgnoreFilesApplyToTheirPackage checks that a package's own
// ignore file applies to it alone, and the root's to every package.
func TestLazyPackageIgnoreFilesApplyToTheirPackage(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	fsys := fstest.MapFS{
		".assetignore":          f("*.tmp\n"),
		"global/a.tmp":          f("x"),
		"global/a.png":          f("x"),
		"forest/.assetignore":   f("*.png\n"),
		"forest/b.png":          f("x"),
		"forest/b.ogg":          f("x"),
		"forest/c.tmp":          f("x"),
		"cave/.assetignore":     f("*\n"),
		"cave/d.png":            f("x"),
		"cave/sub/.assetignore": f("!e.png\n"),
	}
	lib, err := Open(fsys)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"global": {"global/a.png"},
		"forest": {"forest/b.ogg"},
	} {
		pkg, ok := lib.Package(name)
		if !ok || !slices.Equal(pkg.Files, want) {
			t.Errorf("%s: files = %v (%v), want %v", name, pkg, ok, want)
		}
	}
	if _, ok := lib.Package("cave"); ok {
		t.Error("cave has only ignored files and must not be a package")
	}
	if got := lib.Packages(); !slices.Equal(got, []string{"cave", "forest", "global"}) {
		t.Errorf("Packages = %q: a folder is listed even when all its files are ignored", got)
	}
}

// TestReadOfIgnoredKeyInUnresolvedPackage checks that a read through FS of a
// key hidden by its package's ignore file fails even when nothing resolved
// that package before, and that the read does not need the package's
// references.
func TestReadOfIgnoredKeyInUnresolvedPackage(t *testing.T) {
	cfs := newCountingFS(ignoreFixture())
	lib, err := Open(cfs)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fs.ReadFile(lib.FS(), "forest/raw/sketch.png")
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "forest/.assetignore:1") {
		t.Fatalf("read of an ignored key: %v", err)
	}
	if data, err := fs.ReadFile(lib.FS(), "forest/keep.psd"); err != nil || string(data) != "kept" {
		t.Fatalf("re-included key = %q, %v", data, err)
	}
	cfs.mu.Lock()
	defer cfs.mu.Unlock()
	for k := range cfs.n {
		op, p, _ := strings.Cut(k, " ")
		if (op == "readfile" || op == "open") && strings.HasPrefix(p, "forest/") && !strings.HasSuffix(p, IgnoreFile) && p != "forest/keep.psd" {
			t.Errorf("a read of one key read %s (%s): it resolved the package's references", p, op)
		}
	}
}

// failingFS fails reads of the files named in fail.
type failingFS struct {
	fs.FS
	fail map[string]bool
}

func (f failingFS) ReadFile(name string) ([]byte, error) {
	if f.fail[name] {
		return nil, errors.New("boom " + name)
	}
	return fs.ReadFile(f.FS, name)
}

func (f failingFS) Open(name string) (fs.File, error) {
	if f.fail[name] {
		return nil, errors.New("boom " + name)
	}
	return f.FS.Open(name)
}

// TestResolveErrorInLoad checks that a reference file that cannot be read
// leaves the package usable and shows in Load.Err.
func TestResolveErrorInLoad(t *testing.T) {
	fsys := failingFS{FS: fixture(), fail: map[string]bool{"forest/forest.world.json": true}}
	lib, srv := open(t, fsys)
	pkg, ok := lib.Package("forest")
	if !ok || !slices.Contains(pkg.Files, "forest/bg.png") {
		t.Fatalf("package forest = %v (%v), want its files", pkg, ok)
	}
	ld := lib.HoldPackage(srv.NewScope("forest"), "forest")
	settle(t, lib, srv, ld)
	if err := ld.Err(); err == nil || !strings.Contains(err.Error(), "boom forest/forest.world.json") {
		t.Fatalf("Load.Err = %v, want the read error", err)
	}
}

// TestLazyConcurrent checks that reads through FS and resolves from many
// goroutines agree (run with -race).
func TestLazyConcurrent(t *testing.T) {
	lib, err := Open(ignoreFixture())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch i % 4 {
			case 0:
				if _, err := fs.ReadFile(lib.FS(), "forest/raw/sketch.png"); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("ignored key read: %v", err)
				}
			case 1:
				lib.Package("forest")
			case 2:
				_ = lib.Catalog()
			case 3:
				if _, err := fs.ReadFile(lib.FS(), "forest/keep.psd"); err != nil {
					t.Errorf("re-included key: %v", err)
				}
			}
		}()
	}
	wg.Wait()
}

// buildPackage lists a file once, however it became an entry (a library.json
// "entries" key and an unreferenced file of an entry kind), and tens of
// thousands of files stay a linear pass.
func TestBuildPackageEntriesOnce(t *testing.T) {
	files := []string{"a/x.png", "a/y.png", "a/z.png"}
	pkg := buildPackage("a", files, map[string][]ref{"a/x.png": nil}, []string{"a/y.png", "a/y.png#sub", "other/q.png"}, func(string) bool { return false })
	want := []string{"a/x.png", "a/y.png", "a/y.png#sub", "a/z.png"}
	if !slices.Equal(pkg.Entries, want) {
		t.Errorf("entries %v, want %v", pkg.Entries, want)
	}
}
