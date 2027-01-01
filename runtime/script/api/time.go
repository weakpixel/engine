package api

import (
	"errors"
	"time"

	"github.com/weakpixel/engine/game"
)

// timeScale returns the game's time scale: 1 is normal speed.
//
// +script:export:ns=time,name=Scale
func timeScale(ctx *game.Context) float32 { return ctx.Engine.TimeScale() }

// timeSetScale sets the game's time scale from the next tick on, until it is
// set again: 1 is normal speed, 0.5 slow motion, 0 stops time.
//
// +script:export:ns=time,name=SetScale
func timeSetScale(ctx *game.Context, s float32) error {
	if s < 0 {
		return errors.New("negative time scale")
	}
	ctx.Engine.SetTimeScale(s)
	return nil
}

// timeFreeze stops time for seconds of real time, at least one tick, and
// lets it go on by itself at the scale it had. During a freeze another one
// only counts if it lasts longer than the rest of the first.
//
// +script:export:ns=time,name=Freeze
func timeFreeze(ctx *game.Context, seconds float32) error {
	if seconds < 0 {
		return errors.New("negative time")
	}
	ctx.Engine.Freeze(time.Duration(float64(seconds) * float64(time.Second)))
	return nil
}

// timeUnscaledDt returns the length of a tick in seconds of real time, for
// what must go on in slow motion or a freeze.
//
// +script:export:ns=time,name=UnscaledDt
func timeUnscaledDt(ctx *game.Context) float32 {
	return float32(ctx.Engine.Time().Unscaled.Seconds())
}
