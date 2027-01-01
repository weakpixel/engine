// Package deps holds the test that enforces the package dependency rules of
// doc/design/architecture.md. The module also contains Ebiten, so the module
// boundary does not keep it out of the headless packages.
package deps

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

const root = "github.com/weakpixel/engine/"

// ecsModule is the module path of the ECS core (package ecs, ecs/system and
// its internal packages), a dependency of the engine module.
const ecsModule = "github.com/weakpixel/ecs"

// isECS reports whether dep is a package of the ECS module.
func isECS(dep string) bool {
	return dep == ecsModule || strings.HasPrefix(dep, ecsModule+"/")
}

// assetModule is the module path of the asset system (package asset and
// httpfs), a dependency of the engine module.
const assetModule = "github.com/weakpixel/asset"

// isAsset reports whether dep is a package of the asset module.
func isAsset(dep string) bool {
	return dep == assetModule || strings.HasPrefix(dep, assetModule+"/")
}

// listDeps returns the import paths pkg depends on, transitively, that are
// not part of the standard library.
func listDeps(t *testing.T, pkg string) []string {
	t.Helper()
	return listDepsEnv(t, pkg)
}

// listDepsEnv is listDeps with extra environment variables (GOOS=js and
// GOARCH=wasm list what the browser build links).
func listDepsEnv(t *testing.T, pkg string, env ...string) []string {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", pkg)
	cmd.Env = append(cmd.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}
	var deps []string
	for _, line := range strings.Fields(string(out)) {
		if line != pkg {
			deps = append(deps, line)
		}
	}
	return deps
}

func TestPackageDependencyRules(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	tests := []struct {
		name string
		pkgs []string
		// allowed reports whether dep may appear in the dependencies of the
		// packages; the reason is quoted in the failure message.
		allowed func(dep string) bool
		reason  string
	}{
		{
			name:    "god uses the standard library and the ECS module only",
			pkgs:    []string{"runtime/god"},
			allowed: func(dep string) bool { return isECS(dep) || strings.HasPrefix(dep, root+"runtime/god") },
			reason:  "god may depend only on the standard library and the github.com/weakpixel/ecs module",
		},
		{
			name:    "the MCP layer uses the standard library only",
			pkgs:    []string{"tools/internal/mcp"},
			allowed: func(dep string) bool { return false },
			reason:  "tools/internal/mcp may depend on nothing but the standard library (no MCP SDK, no weakpixel package)",
		},
		{
			name:    "the marker parser and enum lister use the standard library only",
			pkgs:    []string{"internal/marker", "internal/marker/enum"},
			allowed: func(dep string) bool { return false },
			reason:  "internal/marker and internal/marker/enum are standalone-ready libraries and may depend on nothing but the standard library",
		},
		{
			name:    "the shader parameter markers need only the marker library",
			pkgs:    []string{"formats/shaderparam"},
			allowed: func(dep string) bool { return dep == root+"internal/marker" },
			reason:  "shaderparam may import the standard library and internal/marker only (no Ebiten, no render, no ecs)",
		},
		{
			name:    "the JSON splice helper, the project file reader and the test report use the standard library only",
			pkgs:    []string{"support/jsonedit", "support/project", "support/testreport"},
			allowed: func(dep string) bool { return false },
			reason:  "jsonedit, project and testreport may depend on nothing but the standard library (they are shared by the tools and by editor hosts in other modules)",
		},
		{
			name:    "the script game settings use the JSON splice helper and the world format only",
			pkgs:    []string{"support/gameconfig"},
			allowed: func(dep string) bool { return dep == root+"support/jsonedit" || dep == root+"formats/worldfile" },
			reason:  "gameconfig is called by editor hosts and tools without Ebiten: it may import the standard library, jsonedit and worldmap/worldfile only",
		},
		{
			name:    "the screenshot flags and variables use the standard library only",
			pkgs:    []string{"internal/shotenv"},
			allowed: func(dep string) bool { return false },
			reason:  "internal/shotenv is shared by the engine and by wpix, which must not link Ebiten for it",
		},
		{
			name:    "the field path resolver uses the standard library only",
			pkgs:    []string{"internal/fieldpath"},
			allowed: func(dep string) bool { return false },
			reason:  "internal/fieldpath may depend on nothing but the standard library: tween and script both build on it",
		},
		{
			name: "the world text edits use the standard library and the document packages",
			pkgs: []string{"support/worldedit"},
			allowed: func(dep string) bool {
				return dep == root+"formats/worldfile" || dep == root+"support/jsonedit"
			},
			reason: "worldmap/worldedit is called by editor hosts and tools without Ebiten: it may import the standard library, worldmap/worldfile and jsonedit only",
		},
		{
			name: "the host side of the world messages uses the text edits only",
			pkgs: []string{"editor/bridge/hostedit"},
			allowed: func(dep string) bool {
				return dep == root+"formats/worldfile" || dep == root+"support/jsonedit" || dep == root+"support/worldedit"
			},
			reason: "editor/bridge/hostedit is called by editor hosts: it may import the standard library, worldmap/worldedit, worldmap/worldfile and jsonedit only",
		},
		{
			name:    "the world document reader uses the standard library only",
			pkgs:    []string{"formats/worldfile"},
			allowed: func(dep string) bool { return false },
			reason:  "worldmap/worldfile is read by the runtime, the tools and editor hosts, and may depend on nothing but the standard library",
		},
		{
			name: "the Tiled map converter uses the standard library and the format packages",
			pkgs: []string{"support/tiledimport"},
			allowed: func(dep string) bool {
				return dep == root+"formats/tiled" || dep == root+"formats/fileformat" || dep == root+"formats/worldfile"
			},
			reason: "worldmap/tiledimport may import the standard library, tiled, fileformat and worldmap/worldfile only",
		},
		{
			name:    "games do not read Tiled maps",
			pkgs:    []string{"game", "game/scriptgame", "runtime/room", "runtime/tilemap", "tools/wpix-runtime"},
			allowed: func(dep string) bool { return dep != root+"support/tiledimport" },
			reason:  "a Tiled map is converted by the editor's preview only: games load native worlds",
		},
		{
			name:    "xmath uses the standard library only",
			pkgs:    []string{"xmath"},
			allowed: func(dep string) bool { return false },
			reason:  "xmath may depend on nothing but the standard library",
		},
		{
			name:    "release uses the standard library only",
			pkgs:    []string{"support/release"},
			allowed: func(dep string) bool { return false },
			reason:  "release downloads and builds the editor files for programs in other modules (the Studio) and may depend on nothing but the standard library",
		},
		{
			name:    "the goscript language core uses the standard library only",
			pkgs:    []string{"goscript"},
			allowed: func(dep string) bool { return false },
			reason:  "goscript is the standalone-ready language core (parser, compiler, VM) and may depend on nothing but the standard library; the engine integration belongs in another package",
		},
		{
			name: "script/decl and internal/gamemark use only god, internal/marker and the standard library",
			pkgs: []string{"runtime/script/decl", "internal/gamemark"},
			allowed: func(dep string) bool {
				return isECS(dep) || dep == root+"runtime/god" || dep == root+"internal/marker" || dep == root+"internal/gamemark"
			},
			reason: "wpix gen -scripts and the script runtime share them, so they must not pull in the engine",
		},
		{
			name: "headless engine packages and tools do not import Ebiten",
			pkgs: []string{
				"xmath", "runtime/asset/library", "runtime/assetkind", "input", "gfx", "formats/animfile", "formats/tiled", "formats/textureatlas", "formats/atlasfile",
				"formats/fxfile", "runtime/tween", "runtime/collision", "runtime/physics", "runtime/script/decl", "internal/gamemark",
				// The command-line tools run without a display. Their tests may
				// still use render; listDeps ignores test imports.
				"tools/internal/anim", "tools/internal/assets", "tools/internal/framelog", "tools/internal/newgame", "tools/internal/goddoc", "tools/internal/gen", "tools/internal/mcpserver", "tools/wpix", "tools/wpix/cmd",
			},
			allowed: func(dep string) bool {
				return !strings.Contains(dep, "hajimehoshi/ebiten") && !strings.Contains(dep, "ebitengine")
			},
			reason: "these packages must stay free of Ebiten",
		},
		{
			name:    "fileformat uses the standard library only",
			pkgs:    []string{"formats/fileformat"},
			allowed: func(dep string) bool { return false },
			reason:  "fileformat is shared by the runtime (render) and the editor (editor/filekind): it may depend on nothing but the standard library",
		},
		{
			name:    "tiled/tilesetedit uses the standard library, tiled and jsonedit",
			pkgs:    []string{"formats/tilesetedit"},
			allowed: func(dep string) bool { return dep == root+"formats/tiled" || dep == root+"support/jsonedit" },
			reason:  "tiled/tilesetedit is called by editor hosts and tools without Ebiten: it may import the standard library, tiled and jsonedit only",
		},
		{
			name:    "textureatlas uses the standard library only",
			pkgs:    []string{"formats/textureatlas"},
			allowed: func(dep string) bool { return false },
			reason:  "textureatlas is shared by the render atlas loader and the wpix tileset tool: it may depend on nothing but the standard library",
		},
		{
			name: "atlasfile uses the standard library and the atlas format packages",
			pkgs: []string{"formats/atlasfile"},
			allowed: func(dep string) bool {
				switch dep {
				case root + "formats/fileformat", root + "formats/textureatlas", root + "formats/tiled":
					return true
				}
				return false
			},
			reason: "atlasfile is read by the render atlas loader and by tools: it may import nothing but the standard library and the engine's standard-library-only format packages",
		},
		{
			name:    "editor/filekind uses the standard library and fileformat",
			pkgs:    []string{"editor/filekind"},
			allowed: func(dep string) bool { return dep == root+"formats/fileformat" },
			reason:  "filekind is read by Studio and the preview router: it may import nothing but the standard library and fileformat",
		},
		{
			name:    "input uses the standard library only",
			pkgs:    []string{"input"},
			allowed: func(dep string) bool { return false },
			reason:  "input may depend on nothing but the standard library: the bindings asset is in input/inputsys",
		},
		{
			name:    "the host link uses the standard library only",
			pkgs:    []string{"editor/hostlink"},
			allowed: func(dep string) bool { return false },
			reason:  "editor/hostlink may depend on nothing but the standard library: the bridge and the tool shell both build on it",
		},
		{
			name:    "the asset kind registry imports only the asset module",
			pkgs:    []string{"runtime/assetkind"},
			allowed: isAsset,
			reason:  "assetkind may import the standard library and github.com/weakpixel/asset only, so every package that owns an asset kind (render included) can import it",
		},
		{
			name: "the resolver knows no asset kind",
			pkgs: []string{"runtime/resolver"},
			allowed: func(dep string) bool {
				return isECS(dep) || isAsset(dep) || dep == root+"runtime/god" || dep == root+"runtime/assetkind"
			},
			reason: "resolver may import only ecs, god, the asset module and assetkind: the packages that own an asset kind register it there",
		},
		{
			name:    "the asset library imports only the asset module and fileformat",
			pkgs:    []string{"runtime/asset/library"},
			allowed: func(dep string) bool { return isAsset(dep) || dep == root+"formats/fileformat" },
			reason:  "asset/library may import the standard library, github.com/weakpixel/asset and fileformat only (and the asset module itself only the standard library)",
		},
		{
			// gfx brings ecs, god and the asset module along through its
			// generated Game Object code; nothing else is allowed, so the
			// loader (render, asset loading) stays in particles.
			name: "the fx file format imports only gfx and xmath",
			pkgs: []string{"formats/fxfile"},
			allowed: func(dep string) bool {
				return isECS(dep) || isAsset(dep) || dep == root+"runtime/god" || dep == root+"gfx" || dep == root+"xmath"
			},
			reason: "particles/fxfile may import only gfx and xmath (and what gfx itself needs: ecs, god, the asset module); the loader stays in particles",
		},
		{
			name:    "scripts are opt-in",
			pkgs:    []string{"game"},
			allowed: func(dep string) bool { return dep != root+"script" && dep != root+"goscript" },
			reason:  "game must not import script or goscript: games install scripting with script.Install",
		},
		{
			name:    "rooms are opt-in",
			pkgs:    []string{"game"},
			allowed: func(dep string) bool { return dep != root+"runtime/room" },
			reason:  "game must not import room: games install rooms with room.Install",
		},
		{
			name: "collision is headless",
			pkgs: []string{"runtime/collision"},
			allowed: func(dep string) bool {
				return !strings.HasPrefix(dep, root) || strings.HasPrefix(dep, root+"runtime/god") ||
					strings.HasPrefix(dep, root+"gfx") ||
					dep == root+"xmath"
			},
			reason: "collision may import only ecs, ecs/system, god, gfx and xmath (and their stdlib-only dependencies)",
		},
		{
			name: "anim does not know collision",
			pkgs: []string{"runtime/anim", "render/extract"},
			allowed: func(dep string) bool {
				return dep != root+"runtime/collision" && dep != root+"runtime/anim/animbody"
			},
			reason: "anim and extract must not depend on collision: the anim-body sync lives in anim/animbody",
		},
		{
			name: "physics is headless",
			pkgs: []string{"runtime/physics"},
			allowed: func(dep string) bool {
				return !strings.HasPrefix(dep, root) || strings.HasPrefix(dep, root+"runtime/god") ||
					strings.HasPrefix(dep, root+"gfx") ||
					dep == root+"runtime/collision" || dep == root+"runtime/tween" || dep == root+"internal/fieldpath" || dep == root+"xmath"
			},
			reason: "physics may import only ecs, ecs/system, god, gfx, xmath, collision and tween (and their dependencies, such as internal/fieldpath)",
		},
		{
			name: "motion is headless",
			pkgs: []string{"runtime/motion"},
			allowed: func(dep string) bool {
				return !strings.HasPrefix(dep, root) || strings.HasPrefix(dep, root+"runtime/god") ||
					strings.HasPrefix(dep, root+"gfx") ||
					dep == root+"runtime/hierarchy" || dep == root+"runtime/physics" || dep == root+"runtime/collision" ||
					dep == root+"runtime/tween" || dep == root+"internal/fieldpath" || dep == root+"xmath"
			},
			reason: "motion may import only ecs, ecs/system, god, gfx, xmath, hierarchy, physics and tween (and their dependencies, such as collision and internal/fieldpath)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var errs []error
			for _, pkg := range tc.pkgs {
				for _, dep := range listDeps(t, root+pkg) {
					if !tc.allowed(dep) {
						errs = append(errs, fmt.Errorf("%s imports %s", pkg, dep))
					}
				}
			}
			if err := errors.Join(errs...); err != nil {
				t.Errorf("%s:\n%v", tc.reason, err)
			}
		})
	}
}

// TestGameDoesNotWireCollision checks that game does not import
// collision itself: games add collision.NewSystem (and animbody.NewSystem
// for anim-body colliders). It still depends on it through tilemap.
func TestGameDoesNotWireCollision(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	out, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", root+"game").Output()
	if err != nil {
		t.Fatalf("go list game: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if imp == root+"runtime/collision" {
			t.Errorf("game imports collision: collision is opt-in")
		}
	}
}

// TestNoDirectEbitenImports checks the packages that sit on top of render and
// so depend on Ebiten transitively, but make no Ebiten calls of their own.
func TestNoDirectEbitenImports(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	for _, pkg := range []string{"runtime/particles", "runtime/speech", "game/scriptgame"} {
		out, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", root+pkg).Output()
		if err != nil {
			t.Fatalf("go list %s: %v", pkg, err)
		}
		for _, imp := range strings.Fields(string(out)) {
			if strings.Contains(imp, "hajimehoshi/ebiten") || strings.Contains(imp, "ebitengine") {
				t.Errorf("%s imports %s: it must not call Ebiten itself", pkg, imp)
			}
		}
	}
}

// TestVoiceLibraryOnlyInSpeech checks that github.com/weakpixel/voice is
// imported by speech alone, and that speech imports nothing
// but the standard library, the voice core and the engine packages it builds
// on.
func TestVoiceLibraryOnlyInSpeech(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	const voiceMod = "github.com/weakpixel/voice"
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}`, root+"...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	speechAllowed := func(imp string) bool {
		if !strings.Contains(imp, ".") {
			return true // standard library
		}
		for _, p := range []string{"runtime/god", "runtime/asset/library", "gfx", "runtime/sound", "game", "runtime/assetkind", "xmath"} {
			if imp == root+p || strings.HasPrefix(imp, root+p+"/") {
				return true
			}
		}
		return isECS(imp) || isAsset(imp) || imp == voiceMod || strings.HasPrefix(imp, voiceMod+"/")
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		pkg, imps := fields[0], fields[1:]
		speech := pkg == root+"runtime/speech" || strings.HasPrefix(pkg, root+"runtime/speech/")
		for _, imp := range imps {
			if speech && !speechAllowed(imp) {
				t.Errorf("%s imports %s: speech may import the standard library, the voice core, ecs, god, the asset module, asset/library, gfx, sound, game, assetkind and xmath only", pkg, imp)
			}
			if !speech && (imp == voiceMod || strings.HasPrefix(imp, voiceMod+"/")) {
				t.Errorf("%s imports %s: only speech may import the voice library", pkg, imp)
			}
		}
	}
}

// TestToolShellDependencies checks that debugui and Cobra reach only the
// native wpix-editor: the tool shell, the tools and the whole js/wasm
// build of the command stay free of them. A game module that builds the wasm
// editor for an editor host then needs no go.sum entries for either.
func TestToolShellDependencies(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	const debugui = "github.com/ebitengine/debugui"
	var errs []error
	check := func(what string, deps []string, bad func(dep string) bool) {
		for _, dep := range deps {
			if bad(dep) {
				errs = append(errs, fmt.Errorf("%s imports %s", what, dep))
			}
		}
	}
	isDebugUI := func(dep string) bool {
		return strings.HasPrefix(dep, debugui) || strings.Contains(dep, "hajimehoshi/bitmapfont")
	}
	isCobra := func(dep string) bool {
		return strings.HasPrefix(dep, cobra) || strings.HasPrefix(dep, "github.com/spf13/pflag")
	}
	for _, pkg := range []string{"editor/toolshell", "editor/viewer", "editor/animedit", "editor/fxedit"} {
		check(pkg, listDeps(t, root+pkg), isDebugUI)
	}
	// A tool links neither the level editor nor its bridge: what they share
	// is in editor/hostlink. Only the js/wasm build of the command links
	// them, for the prefab stage (editor/app); the native command refuses a
	// prefab.
	isLevelEditor := func(dep string) bool {
		return dep == root+"editor" || dep == root+"editor/bridge" || dep == root+"editor/host"
	}
	check("editor/toolshell", listDeps(t, root+"editor/toolshell"), isLevelEditor)
	// The headless loop is shared by the editor host and the native wpix-editor.
	check("editor/headless", listDeps(t, root+"editor/headless"), isLevelEditor)
	cmd := root + "tools/wpix-editor"
	wasm := listDepsEnv(t, cmd, "GOOS=js", "GOARCH=wasm")
	check("js/wasm "+cmd, wasm, isDebugUI)
	check("js/wasm "+cmd, wasm, isCobra)
	check(cmd, listDeps(t, cmd), isLevelEditor)
	if err := errors.Join(errs...); err != nil {
		t.Errorf("debugui may only be linked by editor/toolshell/debugpanel and the native editor, Cobra not by the wasm editor, and the tool shell and the native wpix-editor must not link the level editor (editor, its bridge or its host):\n%v", err)
	}
}

const cobra = "github.com/spf13/cobra"

// TestToolPackageImports checks the direct imports of the packages of the
// root module: Cobra only under tools/ (and not in the tool packages of
// tools/internal, which neither import it nor flag), debugui only in
// debugpanel and the native editor.
func TestToolPackageImports(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list ./...: %v", err)
	}
	const debugui = "github.com/ebitengine/debugui"
	var errs []error
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, imports, _ := strings.Cut(line, " ")
		rel := strings.TrimPrefix(pkg, root)
		for _, imp := range strings.Fields(imports) {
			if strings.HasPrefix(imp, cobra) && !strings.HasPrefix(rel, "tools/") {
				errs = append(errs, fmt.Errorf("%s imports %s: Cobra may be imported only under tools/", rel, imp))
			}
			// The tool packages take options structs: no command line parsing.
			if strings.HasPrefix(rel, "tools/internal/") && rel != "tools/internal/cli" &&
				(strings.HasPrefix(imp, cobra) || imp == "flag") {
				errs = append(errs, fmt.Errorf("%s imports %s: tool packages take options and leave the command line to tools/<binary>/cmd", rel, imp))
			}
			if strings.HasPrefix(imp, debugui) &&
				rel != "editor/toolshell/debugpanel" && rel != "tools/wpix-editor/internal/native" {
				errs = append(errs, fmt.Errorf("%s imports %s: debugui may be imported only by debugpanel and the native editor", rel, imp))
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		t.Error(err)
	}
}
