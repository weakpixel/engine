package library

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/asset"
)

// openOnDemand is open for an on-demand library.
func openOnDemand(t *testing.T, cfs *countingFS) (*Library, *asset.Server) {
	t.Helper()
	lib, err := Open(cfs)
	if err != nil {
		t.Fatal(err)
	}
	lib.SetOnDemand()
	srv := asset.NewServer(asset.Options{FS: lib.FS(), OnError: func(error) {}})
	t.Cleanup(srv.Close)
	asset.Register[text, string](srv, textLoader{}, text{S: "placeholder"})
	lib.Attach(srv)
	return lib, srv
}

// TestOnDemandReadsSameFiles checks that every file reads the same on demand
// as from a walked package, whichever key is asked for first.
func TestOnDemandReadsSameFiles(t *testing.T) {
	files := ignoreFixture()
	maps.Copy(files, fstest.MapFS{
		"forest/deep/.assetignore":       {Data: []byte("*.txt\n!keep.txt\n")},
		"forest/deep/a/drop.txt":         {Data: []byte("drop")},
		"forest/deep/a/keep.txt":         {Data: []byte("keep")},
		"forest/raw/.assetignore":        {Data: []byte("!*.png\n")}, // in an ignored folder: has no effect
		"forest/deep/b/.assetignore":     {Data: []byte("!drop.txt\n")},
		"forest/deep/b/drop.txt":         {Data: []byte("back")},
		"forest/deep/a/nested/x/drop.md": {Data: []byte("md")},
	})
	walked, wsrv := open(t, files)
	for _, p := range walked.Packages() {
		if err := walked.MountPackage(wsrv.NewScope(p), p); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{}
	for key := range files {
		want[key] = textOf(wsrv, wsrv.Global(), key)
	}
	if want["forest/deep/a/drop.txt"] != "" || want["forest/deep/b/drop.txt"] != "back" || want["forest/raw/sketch.png"] != "" {
		t.Fatalf("the fixture does not ignore what it should: %q", want)
	}
	for key := range files {
		_, srv := openOnDemand(t, newCountingFS(files)) // each key first once
		if got := textOf(srv, srv.Global(), key); got != want[key] {
			t.Errorf("%s = %q on demand, want %q", key, got, want[key])
		}
	}
	_, srv := openOnDemand(t, newCountingFS(files))
	for key := range files {
		if got := textOf(srv, srv.Global(), key); got != want[key] {
			t.Errorf("%s = %q after other keys, want %q", key, got, want[key])
		}
	}
}

// TestOnDemandAgreesAfterRead checks that rules read along a path and a later
// walk of the same package give the walked package's files.
func TestOnDemandAgreesAfterRead(t *testing.T) {
	lib, srv := openOnDemand(t, newCountingFS(ignoreFixture()))
	textOf(srv, srv.Global(), "forest/music/theme.ogg")
	eager, _ := open(t, ignoreFixture())
	got, _ := lib.Package("forest")
	want, _ := eager.Package("forest")
	if !slices.Equal(got.Files, want.Files) {
		t.Errorf("files = %q, want %q", got.Files, want.Files)
	}
	if textOf(srv, srv.Global(), "forest/keep.psd") != "kept" || textOf(srv, srv.Global(), "forest/raw/sketch.png") != "" {
		t.Error("the rules are wrong after the walk")
	}
}

// TestOnDemandConcurrentReads checks that files of one folder read by many
// goroutines at once all see its ignore rules, read once.
func TestOnDemandConcurrentReads(t *testing.T) {
	files := fstest.MapFS{"p/.assetignore": {Data: []byte("*.psd\n")}, "p/d/.assetignore": {Data: []byte("*.tmp\n")}}
	for i := range 20 {
		files[fmt.Sprintf("p/d/%d.png", i)] = &fstest.MapFile{Data: []byte("png")}
		files[fmt.Sprintf("p/d/%d.psd", i)] = &fstest.MapFile{}
		files[fmt.Sprintf("p/d/%d.tmp", i)] = &fstest.MapFile{}
	}
	cfs := newCountingFS(files)
	lib, _ := openOnDemand(t, cfs)
	fsys := lib.FS()
	var wg sync.WaitGroup
	for i := range 20 {
		for ext, ok := range map[string]bool{"png": true, "psd": false, "tmp": false} {
			wg.Go(func() {
				f, err := fsys.Open(fmt.Sprintf("p/d/%d.%s", i, ext))
				if err == nil {
					f.Close()
				}
				if (err == nil) != ok {
					t.Errorf("%d.%s: error %v, want readable %v", i, ext, err, ok)
				}
			})
		}
	}
	wg.Wait()
	if n := cfs.files("p/d/"+IgnoreFile, "readfile"); n != 1 {
		t.Errorf("the ignore file was read %d times, want once", n)
	}
}

// TestOnDemandHoldListsNothing checks that holding a package lists nothing,
// that the hook sees the held package alone, and that a read lists only the
// folders on its path.
func TestOnDemandHoldListsNothing(t *testing.T) {
	cfs := newCountingFS(largeLibrary())
	lib, srv := openOnDemand(t, cfs)
	if !lib.OnDemand() {
		t.Fatal("OnDemand = false")
	}
	var hooked []string
	lib.OnMount(func(_ *asset.Scope, p *Package) { hooked = append(hooked, p.Name) })
	cfs.reset()
	for _, p := range []string{"forest", "big"} {
		if err := lib.MountPackage(srv.NewScope(p), p); err != nil {
			t.Fatal(err)
		}
		settle(t, lib, srv, lib.HoldPackage(srv.NewScope(p), p))
	}
	if n := cfs.total(""); n != 0 {
		t.Errorf("holding two packages read %d times, want 0", n)
	}
	if want := []string{"forest", "big"}; !slices.Equal(hooked, want) {
		t.Errorf("hooks ran for %q, want %q", hooked, want)
	}
	if got := textOf(srv, srv.Global(), "big/f0/t0.png"); got != "png" {
		t.Errorf("big/f0/t0.png = %q", got)
	}
	if n := cfs.total("", "readdir"); n != 2 {
		t.Errorf("reading one file listed %d folders, want big and big/f0", n)
	}
}

func TestHasPackage(t *testing.T) {
	files := fixture()
	files["boot"] = &fstest.MapFile{Mode: fs.ModeDir | 0o755} // an empty folder
	eager, _ := open(t, files)
	demand, srv := openOnDemand(t, newCountingFS(files))
	if !eager.HasPackage("forest") || eager.HasPackage("boot") || eager.HasPackage("nope") {
		t.Error("HasPackage wrong for a listed library")
	}
	if !demand.HasPackage("forest") || !demand.HasPackage("boot") || demand.HasPackage("nope") {
		t.Error("HasPackage wrong on demand")
	}
	settle(t, demand, srv, demand.HoldPackage(srv.Global(), "boot"))
}

func TestFilesUnder(t *testing.T) {
	files := fstest.MapFS{
		"p/lib/a/a.gs": {}, "p/lib/a/a.bak": {}, "p/lib/.assetignore": {Data: []byte("*.bak\n")},
		"p/other/x.png": {}, "p/libs/y.gs": {}, "q/z.png": {},
	}
	for _, onDemand := range []bool{false, true} {
		t.Run(fmt.Sprintf("onDemand=%v", onDemand), func(t *testing.T) {
			cfs := newCountingFS(files)
			lib, err := Open(cfs)
			if err != nil {
				t.Fatal(err)
			}
			if onDemand {
				lib.SetOnDemand()
			}
			for _, tc := range []struct {
				pkg, dir string
				want     []string
			}{
				{"p", "lib", []string{"p/lib/a/a.gs"}},
				{"q", "lib", nil},
				{"q", ".", []string{"q/z.png"}},
				{"nope", "lib", nil},
			} {
				got, err := lib.FilesUnder(tc.pkg, tc.dir)
				if err != nil || !slices.Equal(got, tc.want) {
					t.Errorf("FilesUnder(%s, %s) = %q, %v; want %q", tc.pkg, tc.dir, got, err, tc.want)
				}
			}
			if n := cfs.total("p/other", "readdir"); onDemand && n != 0 {
				t.Errorf("p/other was listed %d times", n)
			}
		})
	}
}

// TestOnDemandPacked checks that SetOnDemand does nothing to a library with a
// catalog.
func TestOnDemandPacked(t *testing.T) {
	out := fstest.MapFS{CatalogFile: {Data: []byte(`{"version":0}`)}}
	lib, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	lib.SetOnDemand()
	if lib.OnDemand() {
		t.Error("a library with a catalog is on demand")
	}
}
