// Package headless makes a game's Config one that runs without a window, a
// sound device and the wall clock. The Go test helpers (game/gametest) and
// the runner of goscript tests (game/scriptgame/scripttest) share it.
package headless

import (
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
)

// Config returns cfg made headless and deterministic, and the input source
// the engine reads: see gametest.Config, which documents it.
func Config(cfg game.Config) (game.Config, *input.ManualSource) {
	cfg.NoAudio = true
	cfg.InlineAssets = true
	cfg.Input.HideTouchControls = true
	if cfg.Window == nil {
		cfg.Window = game.NewMemoryWindow(cfg.Width, cfg.Height)
	}
	if cfg.Input.Source == nil {
		src := &input.ManualSource{}
		src.Frame.Width, src.Frame.Height = 640, 360
		if cfg.Width > 0 && cfg.Height > 0 {
			src.Frame.Width, src.Frame.Height = uint16(cfg.Width), uint16(cfg.Height)
		}
		cfg.Input.Source = src
	}
	src, _ := cfg.Input.Source.(*input.ManualSource)
	return cfg, src
}
