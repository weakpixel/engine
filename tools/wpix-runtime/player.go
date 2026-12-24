package main

import (
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/script"
	"github.com/weakpixel/engine/scriptgame"
)

// watchInterval is how often the player checks game.gs and the assets for
// changes.
const watchInterval = 500 * time.Millisecond

// source is where a game's files come from: a folder on disk, a packed
// folder next to the executable or a web server.
type source interface {
	// name is the name of game.gs in error positions.
	name() string
	// readGame returns the text of game.gs and a stamp that differs for
	// every version of it.
	readGame() (src []byte, stamp string, err error)
	// gameStamp returns the current stamp of game.gs without reading it.
	gameStamp() (string, error)
	// assetFS is the asset library root.
	assetFS() fs.FS
	// watching reports whether game.gs and the assets change while the game
	// runs (a development folder), so the player checks for changes and the
	// engine reloads assets.
	watching() bool
	// assetChanges feeds changed asset keys into the engine (a web page
	// that listens to the dev server); nil when the engine watches by
	// itself or nothing changes.
	assetChanges() <-chan []string
}

// player is the ebiten.Game of the window. It holds the current engine and
// swaps it when game.gs changes, so the window stays open across restarts.
type player struct {
	src source
	out io.Writer
	// start is the room the command line chose, the zero Start for the
	// game's own. It stays for every restart.
	start scriptgame.Start
	// tune lets a test change the engine config (headless, manual input).
	tune func(game.Config) game.Config
	// interval is how long to wait between checks of game.gs; 0 checks on
	// every Update.
	interval time.Duration

	engine    *game.Engine
	game      *scriptgame.Game
	loaded    string // stamp of the loaded game.gs
	failed    string // stamp of the last game.gs that failed
	lastCheck time.Time
}

// newPlayer loads game.gs and builds the first engine. The error is the
// reason the game cannot start (every problem of game.gs, with positions).
// start, when its World is set, is the room to open instead of the game's.
func newPlayer(src source, start scriptgame.Start, out io.Writer, tune func(game.Config) game.Config, interval time.Duration) (*player, error) {
	p := &player{src: src, start: start, out: out, tune: tune, interval: interval}
	if err := p.load(); err != nil {
		return nil, err
	}
	return p, nil
}

// load builds a new engine from game.gs and swaps it in, closing the old
// one. On any error nothing changes.
func (p *player) load() error {
	text, stamp, err := p.src.readGame()
	if err != nil {
		return err
	}
	g, err := scriptgame.Load(scriptgame.Source{Name: p.src.name(), Text: text, Start: p.start})
	if err != nil {
		p.failed = stamp
		return err
	}
	cfg := game.Config{AssetChanges: p.src.assetChanges()}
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
		p.failed = stamp
		return err
	}
	e := game.New(cfg)
	g.ApplyWindow(e.Window(), p.game)
	g.Setup(e, script.Config{Output: p.out, OnError: func(err error) { fmt.Fprintln(p.out, err) }})
	g.Start(e)
	if p.engine != nil {
		p.engine.Close()
	}
	p.engine, p.game, p.loaded = e, g, stamp
	return nil
}

// reloadIfChanged restarts the game when game.gs changed since the last load
// or failed attempt. A version that fails is printed once and the running
// game stays.
func (p *player) reloadIfChanged() {
	if !p.src.watching() || p.interval > 0 && time.Since(p.lastCheck) < p.interval {
		return
	}
	p.lastCheck = time.Now()
	stamp, err := p.src.gameStamp()
	if err != nil || stamp == p.loaded || stamp == p.failed {
		return
	}
	if err := p.load(); err != nil {
		fmt.Fprintf(p.out, "game.gs not reloaded, the old game keeps running:\n%v\n", err)
		return
	}
	fmt.Fprintln(p.out, "game.gs reloaded")
}

// Update implements ebiten.Game.
func (p *player) Update() error {
	p.reloadIfChanged()
	return p.engine.Update()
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
