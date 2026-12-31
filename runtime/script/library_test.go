package script

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// libraryFS returns the files of the libraries example in testdata, plus
// extra files.
func libraryFS(t *testing.T, extra map[string]string) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	root := os.DirFS("testdata/libraries")
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, p)
		m[p] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range extra {
		m[name] = &fstest.MapFile{Data: []byte(src)}
	}
	return m
}

// How a test engine reads its files.
const (
	fromRoot    = iota // Config.FS
	fromLibrary        // an asset library of loose files
	fromPacks          // an asset library of packs
	onDemand           // an asset library of loose files, with Config.AssetsOnDemand
)

// newLibraryEngine is a test engine over files, read as from says.
func newLibraryEngine(t *testing.T, files fstest.MapFS, from int) *testEngine {
	t.Helper()
	te := &testEngine{fs: files, changes: make(chan []string, 4)}
	gcfg := game.Config{AssetChanges: te.changes, OnAssetError: func(err error) { te.errors = append(te.errors, err) }}
	switch from {
	case fromRoot:
		gcfg.FS = files
	case fromLibrary, fromPacks, onDemand:
		var base fs.FS = files
		if from == fromPacks {
			out := t.TempDir()
			if _, _, err := library.WritePacks(files, out); err != nil {
				t.Fatal(err)
			}
			base = os.DirFS(out)
		}
		lib, err := library.Open(base)
		if err != nil {
			t.Fatal(err)
		}
		gcfg.Library = lib
		gcfg.AssetsOnDemand = from == onDemand
	}
	cfg, _ := gametest.Config(gcfg)
	te.e = game.New(cfg)
	t.Cleanup(func() { te.e.Close() })
	te.rt = Install(te.e, Config{OnError: func(err error) { te.errors = append(te.errors, err) }, Output: &te.out})
	te.w = te.e.World()
	return te
}

// TestLibrariesExample runs the example of the script libraries design: a
// behavior and a system import two libraries of global/, one of which
// imports the other; their components come from a prefab and a room,
// with an asset and an entity reference.
func TestLibrariesExample(t *testing.T) {
	for _, from := range []int{fromRoot, fromLibrary, fromPacks, onDemand} {
		t.Run([]string{"asset root", "asset library", "packs", "on demand"}[from], func(t *testing.T) {
			te := newLibraryEngine(t, libraryFS(t, nil), from)
			if from != fromRoot {
				// Mounted before the first tick, which starts the system.
				sc := te.e.Assets().NewScope("forest")
				if err := te.e.Library().MountPackage(sc, "forest"); err != nil {
					t.Fatal(err)
				}
				if !te.e.LoadPackage(sc, "forest").Mounted() {
					t.Fatal("forest is not mounted after MountPackage")
				}
			}
			te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
			te.e.AddRunner(game.StageSimulate, "smash", System("forest/lib/smash", "Smash"))
			if _, err := te.e.LoadRoom("forest/clearing.world.json", "", tilemap.SpawnOptions{}); err != nil {
				t.Fatal(err)
			}
			gametest.StepUntil(t, te.e, 60, "the golem and the tank die", func() bool {
				if len(te.errors) > 0 {
					t.Fatal(te.errors)
				}
				out := te.out.String()
				return strings.Contains(out, "golem died") && strings.Contains(out, "smashed")
			})
			gametest.Step(t, te.e, 2)
			if len(te.errors) > 0 {
				t.Fatal(te.errors)
			}
			out := te.out.String()
			if !strings.Contains(out, "golem angry at 77\n") {
				t.Errorf("the golem's Aggro does not reach the hero:\n%s", out)
			}
			// 30 health, 5 armor, 12 a hit: dead after the fifth.
			if !strings.Contains(out, "health -5\n") {
				t.Errorf("the golem died with the wrong health:\n%s", out)
			}
			var gems []gfx.Vec2
			for e, tr := range ecs.NewView1[gfx.Transform](te.w).Each() {
				if key, _ := god.PrefabOf(te.w, e); key == "global/prefabs/gem.prefab.json" {
					gems = append(gems, tr.Pos)
				}
			}
			if len(gems) != 2 {
				t.Fatalf("gems at %v, want two (the golem's and the tank's)", gems)
			}
			m := te.load(t, `package system
import "global/lib/combat"
func Kills() any { return combat.Kills }`)
			res, err := te.call(t, m, "Kills")
			if err != nil || res[0] != goscript.Int(2) {
				t.Fatalf("combat.Kills = %v, %v; want 2 (one library, one set of vars)", res, err)
			}
		})
	}
}

// TestLibrariesOnDemand checks that an on-demand asset library loads the
// script libraries of every package when the runtime is installed, in an
// order in which they can import each other, without holding any package.
func TestLibrariesOnDemand(t *testing.T) {
	te := newLibraryEngine(t, fstest.MapFS{
		"forest/lib/altar/altar.gs": {Data: []byte("package altar\nimport \"temple/lib/runes\"\nfunc Power() any { return runes.Power + 1 }\n")},
		"temple/lib/runes/runes.gs": {Data: []byte("package runes\nvar Power = 6\n")},
		"lib/top/top.gs":            {Data: []byte("package top\nfunc One() any { return 1 }\n")},
		"temple/art/wall.png":       {Data: []byte("png")},
	}, onDemand)
	m := te.load(t, `package system
import "forest/lib/altar"
import "lib/top"
func Sum() any { return altar.Power() + top.One() }`)
	res, err := te.call(t, m, "Sum")
	if err != nil || res[0] != goscript.Int(8) {
		t.Fatalf("Sum = %v, %v; want 8", res, err)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

// TestLibraryErrors checks the problems a library or its use can have.
func TestLibraryErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		// run is the behavior to run, "" for none.
		run  string
		want []string
	}{
		{"key clash", map[string]string{
			"global/lib/other/other.gs": "package other\n// +game:component\ntype Armor struct{ Value int }\nfunc Ok() any { return 1 }\n",
			"s.gs":                      "package behavior\nimport \"global/lib/other\"\nfunc Update(self, dt) { print(\"ok\", other.Ok()) }\n",
		}, "s.gs", []string{`global/lib/other/other.gs: component Armor: component "Armor" is already registered with another type (skipped)`}},
		{"bare component name", map[string]string{
			"global/lib/bad/bad.gs": "package bad\n// +game:component\ntype Spikes struct{ N int }\nfunc F() any { return Spikes{} }\n",
		}, "", []string{"global/lib/bad/bad.gs:4:23: goscript: undefined: Spikes (did you mean comp.Spikes?)"}},
		{"wrong package clause", map[string]string{
			"global/lib/bad/bad.gs": "package other\nfunc F() {}\n",
		}, "", []string{"a file of library bad starts with package bad"}},
		{"file directly in lib", map[string]string{
			"global/lib/bad.gs": "package bad\n",
		}, "", []string{"a library folder holds one folder per library"}},
		{"import cycle", map[string]string{
			"global/lib/a/a.gs": "package a\nimport \"global/lib/b\"\nfunc F() any { return b.F() }\n",
			"global/lib/b/b.gs": "package b\nimport \"global/lib/a\"\nfunc F() any { return a.F() }\n",
		}, "", []string{"import cycle between script libraries: global/lib/a -> global/lib/b -> global/lib/a"}},
		{"unknown library", map[string]string{
			"s.gs": "package behavior\nimport \"global/lib/nope\"\nfunc Update(self, dt) { nope.F() }\n",
		}, "s.gs", []string{`could not import "global/lib/nope"`, "no such script library is loaded"}},
		{"not a library path", map[string]string{
			"s.gs": "package behavior\nimport \"global/combat\"\nfunc Update(self, dt) { combat.F() }\n",
		}, "s.gs", []string{`could not import "global/combat"`, "an import names a library folder"}},
		{"component outside a library", map[string]string{
			"s.gs": "package behavior\n// +game:component\ntype Spikes struct{ N int }\nfunc Update(self, dt) {}\n",
		}, "s.gs", []string{"s.gs: components are declared in script libraries: move Spikes to a library in <package>/lib/<name>/"}},
		{"resource outside a library", map[string]string{
			"s.gs": "package behavior\n// +game:resource\ntype Score struct{ N int }\nfunc Update(self, dt) {}\n",
		}, "s.gs", []string{"s.gs: resources are declared in script libraries: move Score to a library in <package>/lib/<name>/"}},
		{"bare resource name", map[string]string{
			"global/lib/bad/bad.gs": "package bad\n// +game:resource\ntype Score struct{ N int }\nfunc F() any { return Score{} }\n",
		}, "", []string{"global/lib/bad/bad.gs:4:23: goscript: undefined: Score (did you mean res.Score?)"}},
		{"resource keys that are taken", map[string]string{
			"global/lib/a/a.gs": "package a\n// +game:resource\ntype Score struct{ N int }\n",
			"global/lib/b/b.gs": "package b\n// +game:resource\ntype Score struct{ N int }\n// +game:resource\ntype Settings struct{ N int }\n// +game:resource\ntype ScriptData struct{}\n// +game:resource\ntype Get struct{}\n",
		}, "", []string{
			"global/lib/b/b.gs: resource Score: library global/lib/a declares it already (skipped)",
			"global/lib/b/b.gs: resource Settings: the engine or the game's Go code has a resource of that name (skipped)",
			"global/lib/b/b.gs: resource ScriptData: the engine or the game's Go code has a resource of that name (skipped)",
			"global/lib/b/b.gs: resource Get: the name Get is reserved (skipped)",
		}},
		{"library as a behavior", nil, "global/lib/loot/loot.gs", []string{"global/lib/loot/loot.gs is a script library, not a behavior"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			te := newLibraryEngine(t, libraryFS(t, tt.files), fromRoot)
			if tt.run != "" {
				te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
				te.behaviorEntity(tt.run, nil)
			}
			gametest.StepUntil(t, te.e, 30, "an error", func() bool { return len(te.errors) > 0 })
			var all []string
			for _, err := range te.errors {
				all = append(all, err.Error())
			}
			got := strings.Join(all, "\n")
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("errors lack %q:\n%s", w, got)
				}
			}
		})
	}
}

// TestLibraryPackages checks imports across packages: a forest script that
// imports a temple library makes forest use temple, which mounts first;
// when the packs unmount, a call into the library fails, and a new mount
// loads it again with fresh vars.
func TestLibraryPackages(t *testing.T) {
	files := libraryFS(t, map[string]string{
		"temple/lib/runes/runes.gs":  "package runes\nvar calls int\nfunc Word() any { calls++; return calls }\n",
		"forest/creatures/shaman.gs": "package behavior\nimport \"temple/lib/runes\"\nfunc Spawn(self) { print(\"shaman says\", runes.Word()) }\n",
	})
	te := newLibraryEngine(t, files, fromPacks)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	sc := te.e.Assets().NewScope("forest")
	ld := te.e.LoadPackage(sc, "forest")
	if !slices.Contains(ld.Package().Uses, "temple") {
		t.Fatalf("forest uses %v, want temple among them", ld.Package().Uses)
	}
	gametest.StepUntil(t, te.e, 60, "forest loads", ld.Done)
	m := te.load(t, "package system\nimport \"temple/lib/runes\"\nfunc F() any { return runes.Word() }\n")
	te.w.NewEntity(gfx.Transform{}, Behavior{File: Load(sc, "forest/creatures/shaman.gs")})
	gametest.StepUntil(t, te.e, 30, "the shaman speaks", func() bool { return strings.Contains(te.out.String(), "shaman says 1") })
	if res, err := te.call(t, m, "F"); err != nil || res[0] != goscript.Int(2) {
		t.Fatalf("runes.Word() = %v, %v; want 2", res, err)
	}

	sc.Release()
	gametest.Step(t, te.e, 2)
	if _, err := te.call(t, m, "F"); err == nil || !strings.Contains(err.Error(), `library "temple/lib/runes" is not loaded`) {
		t.Fatalf("a call after the unmount: %v", err)
	}
	if _, err := goscript.Compile("p.gs", []byte("package system\nimport \"temple/lib/runes\"\nfunc F() any { return runes.Word() }\n"), te.rt.Env()); err == nil || !strings.Contains(err.Error(), "its package is not mounted") {
		t.Fatalf("a compile after the unmount: %v", err)
	}

	ld = te.e.LoadPackage(te.e.Assets().NewScope("forest 2"), "forest")
	gametest.StepUntil(t, te.e, 60, "forest loads again", ld.Done)
	if res, err := te.call(t, m, "F"); err != nil || res[0] != goscript.Int(1) {
		t.Fatalf("after the remount runes.Word() = %v, %v; want 1 (fresh vars, the same import)", res, err)
	}
	te.errors = slices.DeleteFunc(te.errors, func(err error) bool { return strings.Contains(err.Error(), "is not loaded") })
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

// TestLibraryReload checks hot reload of a library: its functions swap
// live with fresh vars and init run again, without recompiling importers;
// a changed constant recompiles them; a component change is reported and
// the registered types stay; a broken version keeps the last good one.
func TestLibraryReload(t *testing.T) {
	const v1 = "package counter\nconst Step = 1\nvar n int\nfunc init() { print(\"init v1\") }\nfunc Next() any { n += Step; return n }\n"
	te := newLibraryEngine(t, fstest.MapFS{
		"global/lib/counter/counter.gs": {Data: []byte(v1)},
		"global/lib/twice/twice.gs":     {Data: []byte("package twice\nimport \"global/lib/counter\"\nfunc Step() any { return counter.Step * 2 }\n")},
		"global/lib/probe/probe.gs":     {Data: []byte("package probe\nimport \"global/lib/counter\"\ntype Probe struct{}\nfunc (p *Probe) Update(dt) { print(\"next\", counter.Next(), counter.Step) }\n")},
	}, fromRoot)
	te.e.AddRunner(game.StageSimulate, "s", System("global/lib/probe", "Probe"))
	gametest.StepUntil(t, te.e, 30, "the system runs", func() bool { return strings.Contains(te.out.String(), "next 2 1\n") })
	// The importing library is recompiled only for a changed constant: its
	// module is the same one after a function change.
	probe := func() *goscript.Module { return te.rt.libs.get("global/lib/probe").handle.Module() }
	first := probe()
	waitFor := func(what, want string) {
		t.Helper()
		gametest.StepUntil(t, te.e, 60, what, func() bool { return strings.Contains(te.out.String(), want) })
	}

	// A new function body: live, fresh vars, init again, s.gs untouched.
	te.edit("global/lib/counter/counter.gs", strings.ReplaceAll(strings.ReplaceAll(v1, "return n }", "return n * 10 }"), "v1", "v2"), 10)
	waitFor("v2 runs", "init v2\nnext 10 1\n")
	if probe() != first {
		t.Fatal("the probe library was reloaded for a function change")
	}

	// A new constant: s.gs is recompiled and sees it (it compiles on a
	// worker, so the old s.gs may run with v3 for a tick).
	v3 := strings.ReplaceAll(strings.ReplaceAll(v1, "Step = 1", "Step = 5"), "v1", "v3")
	te.edit("global/lib/counter/counter.gs", v3, 20)
	defer func() {
		if t.Failed() {
			t.Log(te.out.String(), te.errors)
		}
	}()
	waitFor("the probe sees the new constant", " 5\n")
	if probe() == first {
		t.Fatal("the probe library was not recompiled for a constant change")
	}
	m := te.load(t, "package system\nimport \"global/lib/twice\"\nfunc F() any { return twice.Step() }\n")
	if res, err := te.call(t, m, "F"); err != nil || res[0] != goscript.Int(10) {
		t.Fatalf("twice.Step() = %v, %v; want 10 (the importing library reloaded)", res, err)
	}

	// A new component: reported, not registered; the functions still swap.
	te.edit("global/lib/counter/counter.gs", strings.ReplaceAll(v3, "v3", "v4")+"// +game:component\ntype Extra struct{ N int }\n", 30)
	waitFor("v4 runs", "init v4\n")
	if _, ok := god.LookupComponent("", "Extra"); ok {
		t.Error("a component added by a reload was registered")
	}
	var found bool
	for _, err := range te.errors {
		found = found || strings.Contains(err.Error(), "global/lib/counter: components changed: restart the game to apply")
	}
	if !found {
		t.Errorf("errors lack the component change: %v", te.errors)
	}
	te.errors = nil

	// A broken version: reported, the last good one keeps running.
	te.edit("global/lib/counter/counter.gs", "package counter\nfunc Next( {\n", 40)
	gametest.StepUntil(t, te.e, 60, "the error", func() bool { return len(te.errors) > 0 })
	n := strings.Count(te.out.String(), "next")
	gametest.Step(t, te.e, 2)
	if strings.Count(te.out.String(), "next") != n+2 {
		t.Fatalf("the system stopped after a broken library version:\n%s", te.out.String())
	}
	if !strings.Contains(te.errors[0].Error(), "global/lib/counter/counter.gs:2:") {
		t.Fatalf("error = %v, want one in counter.gs", te.errors[0])
	}
}
