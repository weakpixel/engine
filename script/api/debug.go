package api

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// debugLine draws a line from a to b in this tick's frame while the debug
// overlay is on (gfx.DebugDraw); it does nothing while it is off.
//
// +script:export:ns=debug,name=Line
func debugLine(ctx *game.Context, a, b gfx.Vec2, c gfx.Color) {
	if d := ecs.GetResourceOrNil[gfx.DebugDraw](ctx.World); d != nil {
		d.Line(a, b, c)
	}
}

// debugRect draws the outline of r, like Line.
//
// +script:export:ns=debug,name=Rect
func debugRect(ctx *game.Context, r xmath.Rect, c gfx.Color) {
	if d := ecs.GetResourceOrNil[gfx.DebugDraw](ctx.World); d != nil {
		d.Rect(r, c)
	}
}

// debugCircle draws the outline of the circle of radius r around center,
// like Line.
//
// +script:export:ns=debug,name=Circle
func debugCircle(ctx *game.Context, center gfx.Vec2, r float32, c gfx.Color) {
	if d := ecs.GetResourceOrNil[gfx.DebugDraw](ctx.World); d != nil {
		d.Circle(center, r, c)
	}
}

// debugEnabled reports whether the debug overlay is on, so a script can
// skip work that only feeds debug drawing.
//
// +script:export:ns=debug,name=Enabled
func debugEnabled(ctx *game.Context) bool { return ctx.Engine.Debug() }
