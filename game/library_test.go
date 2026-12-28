package game

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// libraryFiles is a library of packages: a texture in global/, a package
// with a world, and a package with a world that has a broken object.
func libraryFiles(t *testing.T) fstest.MapFS {
	m := mapFiles(t)
	return fstest.MapFS{
		"global/ui.png":      m["t.png"],
		"one/one.world.json": {Data: []byte(strings.Replace(mapWorld, `"t.tsj"`, `"one/t.tsj"`, 1))},
		"one/t.tsj":          m["t.tsj"],
		"one/t.png":          m["t.png"],
		"two/two.world.json": {Data: []byte(strings.NewReplacer(`"objects":[]`, `"objects":[{"components":{"Nope":{}}}]`, `"t.tsj"`, `"two/t.tsj"`).Replace(mapWorld))},
		"two/t.tsj":          m["t.tsj"],
		"two/t.png":          m["t.png"],
	}
}

func newLibraryEngine(t *testing.T, fsys fs.FS, onErr func(error)) *Engine {
	t.Helper()
	lib, err := library.Open(fsys)
	if err != nil {
		t.Fatal(err)
	}
	e := New(Config{NoAudio: true, InlineAssets: true, Library: lib, OnAssetError: onErr})
	t.Cleanup(e.Close)
	return e
}

// packedLibrary writes fsys as a packed build and returns it.
func packedLibrary(t *testing.T, fsys fs.FS) fs.FS {
	t.Helper()
	out := t.TempDir()
	if _, _, err := library.WritePacks(fsys, out); err != nil {
		t.Fatal(err)
	}
	return os.DirFS(out)
}

func TestLibraryBootAndRoom(t *testing.T) {
	e := newLibraryEngine(t, libraryFiles(t), nil)
	objects := ecs.NewView1[gfx.Transform](e.World())
	boot := e.Boot()
	if boot == nil || boot.Package().Name != "global" {
		t.Fatalf("boot %v", boot)
	}
	tickUntil(t, e, boot.Done, func() {})
	if err := boot.Err(); err != nil {
		t.Fatal(err)
	}
	ui := asset.Load[render.Texture](e.Assets().Global(), "global/ui.png")
	if !asset.StoreOf[render.Texture](e.Assets()).Ready(ui) {
		t.Fatal("boot did not load the global texture")
	}

	l, err := e.LoadRoom("one/one.world.json", "m2", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return l.Spawned() && l.Done() }, func() {})
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	// Layer entities have a Transform too: 1 object + 2 layers.
	if layerCount(e.World()) != 2 || len(l.Objects()) != 1 || count(objects) != 3 {
		t.Fatalf("layers %d objects %d entities %d", layerCount(e.World()), len(l.Objects()), count(objects))
	}
	e.UnloadRoom(l)
	if count(objects) != 0 {
		t.Fatal("UnloadRoom left entities")
	}
}

func TestLibraryPackedRoom(t *testing.T) {
	var reported []error
	e := newLibraryEngine(t, packedLibrary(t, libraryFiles(t)), func(err error) { reported = append(reported, err) })
	objects := ecs.NewView1[gfx.Transform](e.World())

	// New mounted the global pack: global/ is readable before any Update.
	if !e.Boot().Mounted() {
		t.Fatal("global pack not mounted by New")
	}
	if _, err := asset.LoadSync[render.Texture](e.Assets().Global(), "global/ui.png"); err != nil {
		t.Fatal(err)
	}

	l, err := e.LoadRoom("one/one.world.json", "m2", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Objects()) != 0 || l.Spawned() || l.Done() {
		t.Fatal("a packed room spawned before its pack was mounted")
	}
	if got := e.Library().Mounted(); !slices.Equal(got, []string{"global"}) {
		t.Fatalf("mounted before the pack loaded = %v", got)
	}
	tickUntil(t, e, func() bool { return l.Spawned() && l.Done() }, func() {})
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	// Layer entities have a Transform too: 1 object + 2 layers.
	if len(l.Objects()) != 1 || count(objects) != 3 || layerCount(e.World()) != 2 {
		t.Fatalf("objects %d entities %d layers %d", len(l.Objects()), count(objects), layerCount(e.World()))
	}
	if got := e.Library().Mounted(); !slices.Equal(got, []string{"global", "one"}) {
		t.Fatalf("mounted = %v", got)
	}

	e.UnloadRoom(l)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFile(e.Library().FS(), "one/one.world.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("pack still mounted after UnloadRoom: %v", err)
	}

	// A room that does not spawn is reported once the pack is mounted.
	bad, err := e.LoadRoom("two/two.world.json", "m", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return bad.Err() != nil }, func() {})
	if err := bad.Err(); !strings.Contains(err.Error(), `component Nope is not registered`) || !strings.Contains(err.Error(), `component Nope is not registered`) {
		t.Fatalf("err %v", err)
	}
	if len(reported) != 1 {
		t.Fatalf("reported %v", reported)
	}
}

// TestLibraryBootPackage checks that New mounts boot/ before global/, and
// that global/ then loads in the background.
func TestLibraryBootPackage(t *testing.T) {
	files := libraryFiles(t)
	files["boot/logo.png"] = files["global/ui.png"]
	e := newLibraryEngine(t, packedLibrary(t, files), nil)
	if _, err := asset.LoadSync[render.Texture](e.Assets().Global(), "boot/logo.png"); err != nil {
		t.Fatalf("boot/ not mounted by New: %v", err)
	}
	boot := e.Boot()
	if boot.Package().Name != "global" || boot.Mounted() {
		t.Fatalf("boot load %s, mounted %v: global/ must load in the background", boot.Package().Name, boot.Mounted())
	}
	if _, total := boot.Progress(); total == 0 {
		t.Fatal("no progress to show")
	}
	tickUntil(t, e, boot.Done, func() {})
	if err := boot.Err(); err != nil {
		t.Fatal(err)
	}
	if got := e.Library().Mounted(); !slices.Equal(got, []string{"boot", "global"}) {
		t.Fatalf("mounted = %v", got)
	}
}

func TestLibraryErrors(t *testing.T) {
	e := newLibraryEngine(t, libraryFiles(t), nil)
	if _, err := e.LoadRoom("nope/nope.world.json", "", tilemap.SpawnOptions{}); err == nil || !strings.Contains(err.Error(), "the library has no package nope") {
		t.Fatalf("err %v", err)
	}
	if len(e.Rooms()) != 0 {
		t.Fatal("a refused room was kept")
	}
	mustPanic(t, "game: LoadPackage: Config.Library is nil", func() {
		plain := New(Config{NoAudio: true, InlineAssets: true})
		defer plain.Close()
		plain.LoadPackage(plain.Assets().Global(), "global")
	})

	lib, _ := library.Open(libraryFiles(t))
	mustPanic(t, "game: set Config.FS or Config.Library, not both", func() {
		New(Config{NoAudio: true, InlineAssets: true, Library: lib, FS: libraryFiles(t)})
	})
}

// TestLibraryLoadPackage checks the explicit preload.
func TestLibraryLoadPackage(t *testing.T) {
	e := newLibraryEngine(t, libraryFiles(t), nil)
	sc := e.Assets().NewScope("one")
	ld := e.LoadPackage(sc, "one")
	tickUntil(t, e, ld.Done, func() {})
	if err := ld.Err(); err != nil {
		t.Fatal(err)
	}
	if _, total := sc.Progress(); total == 0 {
		t.Fatal("LoadPackage loaded nothing")
	}
}

// TestLibraryBindingsNeedActions checks that global/'s bindings files are
// preloaded with the game's actions, and skipped without any (as in the
// prefab editor, which runs no game code), where each would fail.
func TestLibraryBindingsNeedActions(t *testing.T) {
	files := libraryFiles(t)
	files["global/hero.bindings.json"] = &fstest.MapFile{Data: []byte(testBindings)}
	// boot loads global/ with the actions and returns how many assets it
	// loaded; a load error fails the test.
	boot := func(t *testing.T, actions ...string) int {
		t.Helper()
		acts := &input.Actions{}
		for _, a := range actions {
			acts.Button(a, "")
		}
		lib, err := library.Open(files)
		if err != nil {
			t.Fatal(err)
		}
		var errs []error
		e := New(Config{NoAudio: true, InlineAssets: true, Library: lib, Input: InputConfig{Actions: acts},
			OnAssetError: func(err error) { errs = append(errs, err) }})
		t.Cleanup(e.Close)
		ld := e.Boot()
		tickUntil(t, e, ld.Done, func() {})
		if err := errors.Join(append(errs, ld.Err())...); err != nil {
			t.Fatal(err)
		}
		_, total := e.Assets().Global().Progress()
		return total
	}
	without, with := boot(t), boot(t, "jump")
	if with != without+1 {
		t.Errorf("global assets: %d with actions, %d without; want the bindings file only with actions", with, without)
	}
}

// onDemandFiles is libraryFiles plus a script library in global/ and a
// texture nothing references, which a preloading boot would load.
func onDemandFiles(t *testing.T) fstest.MapFS {
	files := libraryFiles(t)
	files["global/extra.png"] = files["global/ui.png"]
	return files
}

// TestLibraryAssetsOnDemand checks that boot holds global/ without loading
// its entries, that a key loads when asked, and that LoadPackage only holds.
func TestLibraryAssetsOnDemand(t *testing.T) {
	lib, err := library.Open(onDemandFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	var mounted []string
	lib.OnMount(func(_ *asset.Scope, pkg *library.Package) { mounted = append(mounted, pkg.Name) })
	e := New(Config{NoAudio: true, InlineAssets: true, Library: lib, AssetsOnDemand: true})
	t.Cleanup(e.Close)
	boot := e.Boot()
	if boot == nil {
		t.Fatal("no boot load")
	}
	tickUntil(t, e, boot.Done, func() {})
	if err := boot.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mounted, []string{"global"}) {
		t.Fatalf("mount hooks ran for %v, want [global]", mounted)
	}
	if ready, total := e.Assets().Global().Progress(); total != 0 {
		t.Fatalf("boot loaded %d of %d assets, want none", ready, total)
	}

	// A key loads on request.
	h, err := asset.LoadSync[render.Texture](e.Assets().Global(), "global/ui.png")
	if err != nil || !asset.StoreOf[render.Texture](e.Assets()).Ready(h) {
		t.Fatalf("texture on request: %v", err)
	}

	// LoadPackage holds: the files are readable, no entry loads.
	sc := e.Assets().NewScope("one")
	ld := e.LoadPackage(sc, "one")
	tickUntil(t, e, ld.Done, func() {})
	if _, total := sc.Progress(); total != 0 {
		t.Fatalf("LoadPackage loaded %d assets, want none", total)
	}
	if !slices.Contains(mounted, "one") {
		t.Fatalf("mount hooks ran for %v: LoadPackage must still mount", mounted)
	}
}

// TestLibraryPreloadsByDefault checks that without AssetsOnDemand the boot
// loads the entries of global/.
func TestLibraryPreloadsByDefault(t *testing.T) {
	e := newLibraryEngine(t, onDemandFiles(t), nil)
	tickUntil(t, e, e.Boot().Done, func() {})
	if _, total := e.Assets().Global().Progress(); total == 0 {
		t.Fatal("boot loaded nothing")
	}
}

func TestLibraryAssetsOnDemandNeedsLibrary(t *testing.T) {
	mustPanic(t, "game: Config.AssetsOnDemand needs Config.Library", func() {
		New(Config{NoAudio: true, InlineAssets: true, AssetsOnDemand: true})
	})
}

// TestLibraryEmptyBoot checks that an empty boot/ folder does not stop the
// engine from starting.
func TestLibraryEmptyBoot(t *testing.T) {
	for _, onDemand := range []bool{false, true} {
		t.Run(fmt.Sprintf("onDemand=%v", onDemand), func(t *testing.T) {
			files := libraryFiles(t)
			files["boot"] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
			lib, err := library.Open(files)
			if err != nil {
				t.Fatal(err)
			}
			e := New(Config{NoAudio: true, InlineAssets: true, Library: lib, AssetsOnDemand: onDemand})
			t.Cleanup(e.Close)
			tickUntil(t, e, e.Boot().Done, func() {})
			if err := e.Boot().Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
