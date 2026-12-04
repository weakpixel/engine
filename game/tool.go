package game

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// Tool is a development tool attached to an Engine with [Config.Tool], for
// example a level editor. It can pause and step the game, filter the input
// the game sees and draw over the finished frame at window resolution. The
// engine never implements one: a game that sets no Tool links no tool code
// and pays one nil check per Update and Draw.
type Tool interface {
	// Init is called once, at the end of [New], when every engine part
	// exists. The schedule is not built yet.
	Init(e *Engine)
	// Input is called once, in [New] before Init, with the device source
	// (Ebiten's, or InputConfig.Source). The router reads the source it returns, so a
	// tool can hide the clicks its own UI used from the game. Returning src
	// leaves input unchanged.
	Input(src input.Source) input.Source
	// Tick is called at the start of every Update, after the Start hooks of
	// the first one, and decides how this tick runs.
	Tick(e *Engine) TickMode
	// DrawFinal is called at the end of [Engine.DrawFinalScreen], after the
	// final pass, to draw in window pixels (use [Engine.WindowToLogical] to
	// map the mouse into the game).
	DrawFinal(e *Engine, screen ebiten.FinalScreen)
}

// TickMode is how one Update runs; a [Tool] returns it from Tick.
type TickMode int

const (
	// TickRun runs the whole schedule (the default).
	TickRun TickMode = iota
	// TickPause skips the game: the input stage (including the engine's
	// input system) and every system in StageSimulate, StageCamera and
	// StagePost. The engine's own stages still run: assets load and
	// hot-reload, transforms are snapshotted, animations play, the frame is
	// extracted and audio is updated, so the paused scene keeps drawing and
	// stays live. Simulation time (the shader Time uniform) keeps advancing.
	// Runners that are [EditRunner]s keep running. See
	// doc/guide/engine/engine.md#what-runs-when.
	TickPause
	// TickStep runs one full tick, like TickRun. A tool returns it once
	// while paused to advance the game by one tick, then TickPause again.
	TickStep
)

// String returns "run", "pause" or "step".
func (m TickMode) String() string {
	switch m {
	case TickRun:
		return "run"
	case TickPause:
		return "pause"
	case TickStep:
		return "step"
	}
	return "invalid"
}

// ToolPaused reports whether the current (or, outside Update, the last) tick
// ran in [TickPause] mode, which only a [Tool] sets. A pause menu is a
// [Scene], not this. See doc/guide/engine/engine.md#what-runs-when.
func (e *Engine) ToolPaused() bool { return e.toolPaused }

// WindowToLogical converts a position in window pixels (what
// ebiten.CursorPosition reports to a Tool, and what DrawFinal draws in) to
// logical screen pixels, the space render.Camera.ScreenToWorld takes. It
// inverts the scale and offset of the most recent [Engine.DrawFinalScreen];
// before the first one, it is the identity.
func (e *Engine) WindowToLogical(p image.Point) gfx.Vec2 {
	inv := e.finalGeoM
	if inv.IsInvertible() {
		inv.Invert()
	}
	x, y := inv.Apply(float64(p.X), float64(p.Y))
	return gfx.Vec2{X: float32(x), Y: float32(y)}
}

// LogicalToWindow is the inverse of [Engine.WindowToLogical]: it converts
// logical screen pixels (what render.Camera.WorldToScreen returns) to window
// pixels, where a Tool's DrawFinal draws.
func (e *Engine) LogicalToWindow(p gfx.Vec2) gfx.Vec2 {
	x, y := e.finalGeoM.Apply(float64(p.X), float64(p.Y))
	return gfx.Vec2{X: float32(x), Y: float32(y)}
}

// EditRunner is an optional interface for a system.Runner. A runner whose
// RunsWhilePaused returns true keeps running while a [Tool] pauses the game
// ([TickPause]), so an edited scene gets the setup and presentation work it
// needs (placing the hero once a world has spawned, merging layers). Use it
// for that, never for simulation. It is asked when the schedule is built and
// whenever the scene stack changes, and has no effect without a Tool. A held
// StageSimulate ([Engine.Hold]) skips EditRunners too.
// See doc/guide/engine/engine.md#what-runs-when.
type EditRunner interface {
	RunsWhilePaused() bool
}
