package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
)

// watchInterval is how often the player checks game.gs and the assets for
// changes.
const watchInterval = 500 * time.Millisecond

// source is where a game's files come from: a folder on disk, a packed
// folder next to the executable or a web server.
type source interface {
	// readGame returns the texts of game.gs and game.json, with their names
	// in error positions, and the stamp of this version.
	readGame() (scriptgame.Source, stamp, error)
	// gameStamp returns the current stamp without reading the files.
	gameStamp() (stamp, error)
	// assetFS is the asset library root.
	assetFS() fs.FS
	// watching reports whether game.gs, game.json and the assets change while the game
	// runs (a development folder), so the player checks for changes and the
	// engine reloads assets.
	watching() bool
	// assetChanges feeds changed asset keys into the engine (a web page
	// that listens to the dev server); nil when the engine watches by
	// itself or nothing changes.
	assetChanges() <-chan []string
}

// stamp identifies a version of the files that describe the game: each part
// differs for every version of its file.
type stamp struct {
	// game is of game.gs, config of game.json, "" without one.
	game, config string
}

// changedFile names the file that differs between two stamps, game.gs when
// both do.
func (s stamp) changedFile(old stamp) string {
	if s.game == old.game {
		return gameconfig.FileName
	}
	return scriptgame.GameFile
}

// player is the ebiten.Game of the window. It holds the current engine and
// swaps it when game.gs or game.json changes, so the window stays open across restarts.
type player struct {
	src source
	out io.Writer
	// start is the room the command line chose, the zero Start for the
	// game's own. It stays for every restart.
	start scriptgame.Start
	// tune lets a test change the engine config (headless, manual input).
	tune func(game.Config) game.Config
	// interval is how long to wait between checks of the stamp; 0 checks on
	// every Update.
	interval time.Duration
	// once is set for a run that takes pictures and ends: a change of the
	// files does not restart it.
	once bool
	// errs counts the errors the game reported.
	errs int

	engine    *game.Engine
	game      *scriptgame.Game
	loaded    stamp // the version that runs
	failed    stamp // the last version that failed
	lastCheck time.Time
}

// newPlayer loads game.gs and builds the first engine. The error is the
// reason the game cannot start (every problem of game.gs and game.json, with positions).
// start, when its World is set, is the room to open instead of the game's.
func newPlayer(src source, start scriptgame.Start, out io.Writer, tune func(game.Config) game.Config, interval time.Duration) (*player, error) {
	p := &player{src: src, start: start, out: out, tune: tune, interval: interval}
	if err := p.load(); err != nil {
		return nil, err
	}
	return p, nil
}

// load builds a new engine from the game's files and swaps it in, closing the
// old one. The window gets the title, the size and the settings that changed.
// On any error nothing changes.
func (p *player) load() error {
	src, version, err := p.src.readGame()
	if err != nil {
		return err
	}
	src.Start = p.start
	g, err := scriptgame.Load(src)
	if err != nil {
		p.failed = version
		return err
	}
	cfg := game.Config{AssetChanges: p.src.assetChanges(), OnAssetError: p.logError}
	cfg.Input.OnError = p.logError
	g.OnError(p.logError)
	if p.src.watching() {
		cfg.WatchInterval = watchInterval
	}
	// The startup screen shows at the first start only: a restart after an
	// edit should not make the author wait for it.
	if g.UseStartup() && p.engine == nil {
		cfg.Startup = &game.StartupConfig{}
	}
	if p.tune != nil {
		cfg = p.tune(cfg)
	}
	cfg, err = g.Config(cfg, p.src.assetFS())
	if err != nil {
		p.failed = version
		return err
	}
	e := game.New(cfg)
	g.ApplyWindow(e.Window(), p.game)
	g.Setup(e, script.Config{Output: p.out, OnError: func(err error) { p.errs++; fmt.Fprintln(p.out, err) }})
	g.Start(e)
	if p.engine != nil {
		p.engine.Close()
	}
	p.engine, p.game, p.loaded = e, g, version
	p.failed = stamp{}
	return nil
}

// logError logs an error of the game's assets, bindings or rooms, as the
// engine does without a handler, and counts it.
func (p *player) logError(err error) {
	p.errs++
	log.Print(err)
}

// reloadIfChanged restarts the game when game.gs or game.json changed since the last load
// or failed attempt. A version that fails is printed once and the running
// game stays.
func (p *player) reloadIfChanged() {
	if p.once || !p.src.watching() || p.interval > 0 && time.Since(p.lastCheck) < p.interval {
		return
	}
	p.lastCheck = time.Now()
	version, err := p.src.gameStamp()
	if err != nil || version == p.loaded || version == p.failed {
		return
	}
	last := p.loaded
	if p.failed != (stamp{}) {
		last = p.failed
	}
	name := version.changedFile(last)
	if err := p.load(); err != nil {
		fmt.Fprintf(p.out, "%s not reloaded, the old game keeps running:\n%v\n", name, err)
		return
	}
	fmt.Fprintf(p.out, "%s reloaded\n", name)
}

// Update implements ebiten.Game.
func (p *player) Update() error {
	p.reloadIfChanged()
	err := p.engine.Update()
	if p.once && err != nil {
		shotenv.EndWithin(endGrace, p.exitCode(err))
	}
	return err
}

// endGrace is how long a run that takes pictures may take to close its
// window; it is shorter than the engine's own, which does not know p.errs.
const endGrace = 3 * time.Second

// exitCode is the exit code of a run that takes pictures and ended with err,
// the result of ebiten.RunGame or of the last Update.
func (p *player) exitCode(err error) int {
	if err != nil && !errors.Is(err, ebiten.Termination) || p.errs > 0 {
		return 1
	}
	return 0
}

// Draw implements ebiten.Game.
func (p *player) Draw(screen *ebiten.Image) { p.engine.Draw(screen) }

// DrawFinalScreen implements ebiten.FinalScreenDrawer: the engine draws the
// final screen itself (scaling, startup screen).
func (p *player) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, geoM ebiten.GeoM) {
	p.engine.DrawFinalScreen(screen, offscreen, geoM)
}

// Layout implements ebiten.Game.
func (p *player) Layout(outW, outH int) (int, int) { return p.engine.Layout(outW, outH) }

// Close releases the current engine.
func (p *player) Close() { p.engine.Close() }
