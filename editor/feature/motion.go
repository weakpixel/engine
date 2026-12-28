package feature

import "github.com/weakpixel/engine/runtime/motion"

// TweenMotion animates one field of the object while the game plays: a
// platform that glides back and forth, a sprite that pulses, a door that
// opens. By default it moves the object's position, relative to where it is
// placed; a Field names any float, Vec2 or Color field instead. On a body
// it works with Driven by tweens, which carries what stands on it.
// +game:feature:label="Tween motion",category=Movement
type TweenMotion struct {
	// +game:component
	Motion *motion.Tween
}
