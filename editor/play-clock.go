package editor

import (
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/physics"
)

// playClock is what Play may change of how the whole game moves, as it was
// before: every Play starts with the game's own values.
type playClock struct {
	timeScale float32
	gravity   gfx.Vec2 // zero without physics
}

// clockOf returns e's current values.
func clockOf(e *game.Engine) playClock {
	c := playClock{timeScale: e.TimeScale()}
	if p := physics.Of(e.World()); p != nil {
		c.gravity = p.Gravity()
	}
	return c
}

// restore gives e the values of c back and ends a freeze.
func (c playClock) restore(e *game.Engine) {
	e.SetTimeScale(c.timeScale)
	e.EndFreeze()
	if p := physics.Of(e.World()); p != nil {
		p.SetGravity(c.gravity)
	}
}
