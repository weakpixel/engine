//go:build js && wasm

package app

import (
	"io/fs"
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset/httpfs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/filekind"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/editor/internal/assetlist"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/internal/editorapp"

	// Every engine package with Game Object components or objects (the
	// packages behind godspecs/*.god.json), so the prefab stage knows all
	// engine components without a GOD file, in the engine's wpix-editor and
	// in every game's own. Most are linked anyway; room is not, and the
	// blank imports keep that from depending on chance. internal/deps
	// checks the list.
	_ "github.com/weakpixel/engine/runtime/camera"
	_ "github.com/weakpixel/engine/runtime/collision"
	_ "github.com/weakpixel/engine/editor/feature"
	_ "github.com/weakpixel/engine/gfx"
	_ "github.com/weakpixel/engine/runtime/hierarchy"
	_ "github.com/weakpixel/engine/runtime/physics"
	_ "github.com/weakpixel/engine/runtime/room"
	_ "github.com/weakpixel/engine/runtime/script"
	_ "github.com/weakpixel/engine/runtime/speech"
)

// Main is the main of a js/wasm wpix-editor. It runs the tool of the kind
// of the file weakpixelHost.path (with weakpixelHost.untitled an untitled
// document of that kind, such as untitled.fx.json for a new particle
// effect), reading assets over HTTP from weakpixelHost.assetBase; the host
// draws the panel, and there is no renderer and no debugui. A file of a
// stage kind (a prefab) opens in the prefab stage instead, with x's hooks.
// It returns when the window closes and ends the program with log.Fatal
// when the page is not a host page or names a file no tool opens.
func Main(x Extension) {
	if info, err := filekind.Of(worldKey(hostlink.Path())); err == nil && info.Stage {
		runStage(x, info.Kind)
		return
	}
	base, ok := hostlink.AssetBase()
	if !ok {
		log.Fatal("wpix-editor: the host page has no assetBase")
	}
	web, err := httpfs.New(base, nil)
	if err != nil {
		log.Fatal(err)
	}
	// Folders come from the host's listing endpoint; none means a page that
	// lists nothing (an asset library there needs a catalog).
	var fsys fs.FS = web
	if url, ok := hostlink.AssetList(); ok {
		list, err := assetlist.New(url, nil)
		if err != nil {
			log.Fatal(err)
		}
		fsys = assetlist.Web{Files: web, List: list}
	}
	// A plain .json or .xml is recognized by its content, read over HTTP.
	t, err := editorapp.KindOfFile(fsys, hostlink.Path())
	if err != nil {
		log.Fatalf("wpix-editor: %v", err)
	}
	untitled := hostlink.Untitled()
	if untitled && t.Untitled == nil {
		log.Fatalf("wpix-editor: a %s cannot be untitled", t.Kind)
	}
	// An untitled document has no asset key yet: ready names path "".
	key := hostlink.Path()
	if untitled {
		key = ""
	}
	inbox := new(toolshell.Inbox)
	tr, ok := hostlink.ConnectPage(inbox.Push)
	if !ok {
		log.Fatal("wpix-editor: the host page has no weakpixelHost")
	}
	tool := t.New()
	overlay := toolshell.NewOverlayFS(fsys)
	cfg := toolshell.Config{
		Name: t.Tool, Tool: tool, Key: key, FS: overlay, Overlay: overlay,
		HostNotifies: true, Transport: tr, Inbox: inbox, Initial: hostlink.Initial(),
	}
	if _, ok := tool.(toolshell.DocumentTool); ok {
		if untitled {
			cfg.Document = toolshell.NewMemoryDocument(t.Untitled())
		} else {
			cfg.Document = toolshell.NewHostDocument(tr)
		}
	}
	sh := toolshell.New(cfg)
	e := game.New(game.Config{
		Width: editorapp.FillWindow, Height: editorapp.FillWindow, IntegerScale: true,
		NoAudio:      !t.Sound,
		FS:           overlay,
		OnAssetError: sh.ReportError,
		Tool:         sh,
		Screenshots:  game.ScreenshotConfig{Key: game.DevScreenshotKey()},
	})
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	runErr := ebiten.RunGame(e)
	e.Close()
	if runErr != nil {
		log.Fatal(runErr)
	}
}

// worldKey is path without a room fragment ("forest.world.json#start"
// names a room of forest.world.json).
func worldKey(path string) string {
	key, _, _ := editor.WorldPath(path)
	return key
}

// runStage opens a file of a stage kind in the level editor: a prefab in
// its prefab stage, a world in its world stage. Without a game build no game code runs, so the page needs
// none: every engine component is linked (the blank imports above), the
// game's own components come from the page's GOD files (weakpixelHost.god)
// as types built from their schemas (host.Game.DataOnly), and x adds what a
// game's own wpix-editor links.
func runStage(x Extension, kind filekind.Kind) {
	p := host.PageFromHost()
	p.Stage = host.StagePrefab
	if kind == filekind.World {
		p.Stage = host.StageWorld
	}
	if err := host.RunPage(x.prefabGame(), p); err != nil {
		log.Fatalf("wpix-editor: %v", err)
	}
}
