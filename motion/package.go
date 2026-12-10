// Package motion plays authored tweens: a [Tween] component names a field
// of the object (or its position) and a value, and [System] starts one
// tween.Tweens tween for it when Play begins. It is what the level editor's
// "Tween motion" feature writes, so a platform, a pulsing tint or a door
// moves without code. See doc/guide/engine/tweens.md#tween-motion.
//
// The package is headless: it imports the ECS, gfx, hierarchy, physics and
// tween, and is run by game.Engine in the camera stage, right before the
// tween system.
package motion

//go:generate go run github.com/weakpixel/engine/tools/wpix gen
