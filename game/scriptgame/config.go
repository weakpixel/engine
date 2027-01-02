package scriptgame

import (
	"fmt"
	"image/color"
	"io/fs"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/support/gameconfig"
)

// UseStartup reports whether the game shows the startup screen while the
// first assets load (Startup, on unless main turned it off, and never in a
// direct run, see Source.Start). The window
// command sets game.Config.Startup from it; tests and the editor build
// leave the screen off, as Go games do.
func (g *Game) UseStartup() bool { return g.startup && g.chosen.World == "" }

// Config adds the description's settings to cfg and returns it: the asset
// library at the root of assets, the resolution, scale, tick rate,
// background, camera zoom and the input actions with their bindings. Other
// fields of cfg stay as the caller set them (a test's input source, the
// asset watch of the command).
//
// An action that input rejects (a name with a character it does not
// accept) comes back as an error naming the action. The actions are built
// anew by every call, so one Game configures any number of engines.
func (g *Game) Config(cfg game.Config, assets fs.FS) (game.Config, error) {
	var opts []library.Option
	if g.tests {
		opts = append(opts, library.WithTests())
	}
	lib, err := library.Open(assets, opts...)
	if err != nil {
		return cfg, err
	}
	cfg.Library = lib
	cfg.Width, cfg.Height = g.width, g.height
	cfg.IntegerScale = cfg.IntegerScale || g.integerScale
	if g.tps != 0 {
		cfg.TPS = g.tps
	}
	if g.hasBackground {
		c := g.background
		cfg.Background = color.RGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
	}
	cfg.Camera = render.Camera{
		Zoom:            g.zoom,
		PixelSnap:       g.pixelSnap == gameconfig.PixelSnapAlways,
		PixelSnapZoomed: g.pixelSnap == gameconfig.PixelSnapZoomed,
	}
	cfg.Post = g.post
	if len(g.actions) > 0 {
		actions, err := g.buildActions()
		if err != nil {
			return cfg, err
		}
		cfg.Input.Actions = actions
	}
	if g.bindings != "" {
		cfg.Input.Bindings = g.bindings
	}
	if g.players != 0 {
		cfg.Input.Players = g.players
	}
	return cfg, nil
}

// buildActions declares the actions of the description on a frozen table.
// input panics on a bad declaration (programmer error in Go); here the
// declaration came from a script, so it comes back as an error.
func (g *Game) buildActions() (actions *input.Actions, err error) {
	var current string
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("action %q: %v", current, r)
		}
	}()
	actions = &input.Actions{}
	for _, a := range g.actions {
		current = a.name
		switch a.kind {
		case input.Button:
			actions.Button(a.name, a.doc)
		case input.Axis:
			actions.Axis(a.name, a.doc)
		case input.Vec2:
			actions.Vec2(a.name, a.doc)
		}
	}
	actions.Freeze()
	return actions, nil
}
