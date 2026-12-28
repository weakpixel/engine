package game

import (
	"io/fs"
	"log"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/input/inputsys"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/particles"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/sound"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// mountLibrary attaches Config.Library to the asset server, maps the
// library's kinds to the engine's loaders and mounts the first package in
// the global scope, blocking: boot/ when the library has one, else global/.
// Everything New and the game's Start hooks load from that package (the
// bindings file, a font) can then be read at once. A pack that fails is
// reported; loads of its files then fail too.
func (e *Engine) mountLibrary() {
	lib := e.cfg.Library
	if lib == nil {
		return
	}
	if e.cfg.AssetsOnDemand {
		lib.SetOnDemand()
	}
	lib.Attach(e.assets)
	first := library.GlobalDir
	if lib.HasPackage(library.BootDir) {
		first = library.BootDir
	}
	if lib.HasPackage(first) {
		if err := lib.MountPackage(e.assets.Global(), first); err != nil {
			e.reportAssetError(err)
		}
	}
}

// bootLibrary starts loading the entries of boot/ (when there is one) and
// of global/ into the global scope; with Config.AssetsOnDemand it only
// holds them (their files become readable, no entry loads). It runs after
// every loader is registered. With boot/, global/'s packs mount in the
// background.
func (e *Engine) bootLibrary() {
	lib := e.cfg.Library
	if lib == nil {
		return
	}
	if lib.HasPackage(library.BootDir) {
		e.loadOrHold(e.assets.Global(), library.BootDir)
	}
	if lib.HasPackage(library.GlobalDir) {
		e.boot = e.loadOrHold(e.assets.Global(), library.GlobalDir)
	}
}

// loadOrHold is LoadPackage, or HoldPackage with Config.AssetsOnDemand.
func (e *Engine) loadOrHold(sc *asset.Scope, name string) *library.Load {
	if e.cfg.AssetsOnDemand {
		return e.cfg.Library.HoldPackage(sc, name)
	}
	return e.cfg.Library.LoadPackage(sc, name)
}

// setLoaders maps every kind the convention knows to the engine's load
// function for it. Prefabs are assets; rooms are parts of a world, which the
// engine spawns itself. Bindings files are skipped without actions (acts
// nil or empty): every binding names an action, so each would fail to
// load. A program without a game's actions, such as the prefab editor,
// then reports nothing about the game's bindings.
func setLoaders(lib *library.Library, acts *input.Actions) {
	lib.SetLoader(library.KindTexture, func(sc *asset.Scope, key string) { asset.Load[render.Texture](sc, key) })
	lib.SetLoader(library.KindAtlas, func(sc *asset.Scope, key string) { render.LoadAtlas(sc, key) })
	lib.SetLoader(library.KindShader, func(sc *asset.Scope, key string) { render.LoadShader(sc, key) })
	lib.SetLoader(library.KindFont, func(sc *asset.Scope, key string) { render.LoadFont(sc, key) })
	lib.SetLoader(library.KindClipSet, func(sc *asset.Scope, key string) { anim.LoadClipSet(sc, key) })
	lib.SetLoader(library.KindTileset, func(sc *asset.Scope, key string) { tilemap.LoadTileset(sc, key) })
	lib.SetLoader(library.KindWorld, func(sc *asset.Scope, key string) { worldmap.LoadWorld(sc, key) })
	lib.SetLoader(library.KindSound, func(sc *asset.Scope, key string) { sound.LoadSound(sc, key) })
	lib.SetLoader(library.KindMusic, func(sc *asset.Scope, key string) { sound.LoadMusic(sc, key) })
	if acts != nil && acts.Len() > 0 {
		lib.SetLoader(library.KindBindings, func(sc *asset.Scope, key string) { inputsys.LoadBindings(sc, key) })
	}
	lib.SetLoader(library.KindPrefab, func(sc *asset.Scope, key string) { prefab.Load(sc, key) })
	lib.SetLoader(library.KindEffect, func(sc *asset.Scope, key string) { particles.LoadEffect(sc, key) })
}

// Library returns Config.Library, or nil.
func (e *Engine) Library() *library.Library { return e.cfg.Library }

// Boot returns the load of the library's global package, which New starts
// in the global scope: use its Progress and Done for a boot screen. It is
// nil without Config.Library or without a global/ folder. With a boot/
// package, New mounts boot/ first and global/ loads in the background, so a
// startup screen drawn with boot/'s assets can show this progress.
func (e *Engine) Boot() *library.Load { return e.boot }

// LoadPackage loads every entry of the library package name into sc and
// returns at once (see library.Library.LoadPackage): the explicit preload
// of a package, for prefabs, effects or sounds that code spawns or plays by
// key. Loading a room never preloads its package. Load into a room's
// scope (Room.Scope) to release the assets with the room. With
// Config.AssetsOnDemand it only makes the package's files readable (see
// library.Library.HoldPackage): no entry loads.
//
// It panics with "game: LoadPackage: Config.Library is nil" and like the
// library for an unknown package.
func (e *Engine) LoadPackage(sc *asset.Scope, name string) *library.Load {
	if e.cfg.Library == nil {
		panicf("LoadPackage: Config.Library is nil")
	}
	return e.loadOrHold(sc, name)
}

// updateLibrary advances package loads and starts the rooms whose packs
// were mounted this tick. It runs in the assets stage, right after the
// asset server's Update; without a library it is a nil check.
func (e *Engine) updateLibrary() {
	if e.cfg.Library == nil {
		return
	}
	e.cfg.Library.Update()
	if len(e.packagePending) == 0 {
		return
	}
	keep := e.packagePending[:0]
	for _, r := range e.packagePending {
		switch {
		case r.load.Mounted():
			e.startRoom(r)
		case r.load.Done():
			// A pack failed: the room never starts; Err says why.
		default:
			keep = append(keep, r)
		}
	}
	clear(e.packagePending[len(keep):])
	e.packagePending = keep
}

// ReportAssetError sends err to Config.OnAssetError, or logs it when that
// is nil. Packages that check asset data after it loaded (a script's
// parameters, an entity's overrides) report through it, so a game sees
// every bad asset in one place.
func (e *Engine) ReportAssetError(err error) { e.reportAssetError(err) }

// reportAssetError sends err to Config.OnAssetError, or logs it.
func (e *Engine) reportAssetError(err error) {
	if e.cfg.OnAssetError != nil {
		e.cfg.OnAssetError(err)
		return
	}
	log.Print(err)
}

// FS returns the asset root: Config.FS, or Library.FS when the engine has
// an asset library. It is nil for an engine without assets.
func (e *Engine) FS() fs.FS { return e.cfg.FS }
