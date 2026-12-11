package script

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/goscript"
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

// newLibraryEngine is a test engine over files, read through an asset
// library when withLibrary is set and directly otherwise.
func newLibraryEngine(t *testing.T, files fstest.MapFS, withLibrary bool) *testEngine {
	t.Helper()
	te := &testEngine{fs: files, changes: make(chan []string, 4)}
	gcfg := game.Config{AssetChanges: te.changes, OnAssetError: func(err error) { te.errors = append(te.errors, err) }}
	if withLibrary {
		lib, err := library.Open(files)
		if err != nil {
			t.Fatal(err)
		}
		gcfg.Library = lib
	} else {
		gcfg.FS = files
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
// imports the other; their components come from a prefab and a level,
// with an asset and an entity reference.
func TestLibrariesExample(t *testing.T) {
	for _, withLibrary := range []bool{false, true} {
		name := "asset root"
		if withLibrary {
			name = "asset library"
		}
		t.Run(name, func(t *testing.T) {
			te := newLibraryEngine(t, libraryFS(t, nil), withLibrary)
			if withLibrary {
				ld := te.e.LoadPackage(te.e.Assets().NewScope("forest"), "forest")
				gametest.StepUntil(t, te.e, 60, "forest loads", ld.Done)
			}
			te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
			te.e.AddRunner(game.StageSimulate, "smash", System("systems/smash.gs"))
			if _, err := te.e.LoadLevel("forest/clearing.level.json"); err != nil {
				t.Fatal(err)
			}
			gametest.StepUntil(t, te.e, 60, "the golem and the tank die", func() bool {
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

// TestLibraryErrors checks the problems a library or its use can have.
func TestLibraryErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		// run is the script system to run, "" for none.
		run  string
		want []string
	}{
		{"key clash", map[string]string{
			"global/lib/other/other.gs": "package other\n// +game:component\ntype Armor struct{ Value int }\nfunc Ok() any { return 1 }\n",
			"s.gs":                      "package system\nimport \"global/lib/other\"\nfunc Update(dt) { print(\"ok\", other.Ok()) }\n",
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
			"s.gs": "package system\nimport \"global/lib/nope\"\nfunc Update(dt) { nope.F() }\n",
		}, "s.gs", []string{`could not import "global/lib/nope"`, "no such script library is loaded"}},
		{"not a library path", map[string]string{
			"s.gs": "package system\nimport \"global/combat\"\nfunc Update(dt) { combat.F() }\n",
		}, "s.gs", []string{`could not import "global/combat"`, "an import names a library folder"}},
		{"component outside a library", map[string]string{
			"s.gs": "package system\n// +game:component\ntype Spikes struct{ N int }\nfunc Update(dt) {}\n",
		}, "s.gs", []string{"s.gs: components are declared in script libraries: move Spikes to a library in <package>/lib/<name>/"}},
		{"library as a system", nil, "global/lib/loot/loot.gs", []string{"global/lib/loot/loot.gs is a script library, not a behavior or system"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			te := newLibraryEngine(t, libraryFS(t, tt.files), false)
			if tt.run != "" {
				te.e.AddRunner(game.StageSimulate, "s", System(tt.run))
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
