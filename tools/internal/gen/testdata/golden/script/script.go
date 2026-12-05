// Package script is a golden test of +script:export: one function per kind
// of parameter and result the glue converts.
package script

import (
	"errors"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// Level is a named int.
type Level int

// Box is a struct passed by value.
type Box struct{ Min, Max xmath.Vec2 }

// Score takes plain scalars and returns an int.
//
// +script:export
func Score(base int, mult float32, bonus bool, name string) int { return base }

// Named takes and returns named scalar types.
//
// +script:export:ns=game,name=SetLevel
func Named(l Level, d time.Duration) Level { return l }

// Spawn takes the context, a handle (or a key), a vector and components.
//
// +script:export:ns=game
func Spawn(ctx *game.Context, p gfx.PrefabHandle, at xmath.Vec2, overrides ...any) (ecs.Entity, error) {
	return ecs.Entity{}, errors.New("not ready")
}

// Tint takes an entity and a color and returns nothing.
//
// +script:export:ns=game
func Tint(e ecs.Entity, c gfx.Color) {}

// Grow takes and returns a struct value and several results.
//
// +script:export:ns=game
func Grow(b Box, by float64) (Box, xmath.Vec2, gfx.SoundHandle, string) {
	return b, b.Min, gfx.SoundHandle{}, ""
}

// Check returns only an error.
//
// +script:export:ns=game
func Check(ctx *game.Context) error { return nil }

// helper is not exported.
func helper() {}
