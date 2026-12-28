package motion

import "github.com/weakpixel/engine/runtime/tween"

// Loop is what a [Tween] does when it reaches its end value.
//
// +game:enum
type Loop uint8

const (
	// PingPong runs to the end value and back, forever.
	PingPong Loop = iota
	// Once runs to the end value and stops there.
	Once
	// Restart jumps back to the start value and runs again, forever.
	Restart
)

// Tween animates one field of its object from the value it has when Play
// starts: a platform that glides back and forth, a sprite that pulses, a
// door that opens. The engine ([System]) starts the tween once, so a change
// of a field of the component during Play does not restart it; assigning
// a new Tween does, and so do Stop and Play.
//
// A Tween on an object that has a kinematic body must target the body's
// position (leave Field empty): see [System] for what is refused and why.
//
// +game:component:name=TweenMotion
type Tween struct {
	// Field is the field to animate: a component key and a dotted path,
	// "Sprite.Tint", "Parent.Local.Pos", "Transform.Scale" or a field of a
	// game component such as "game.Health.Shown". Float, Vec2 and Color
	// fields can be tweened. Empty means the object's position: the engine
	// picks KinematicTarget.Target for a body driven by tweens,
	// Parent.Local.Pos for a child that follows its parent and
	// Transform.Pos for any other object.
	Field string
	// Value is the end value, in the field's JSON form: a number, a Vec2
	// as {"X": 96, "Y": 0} or a Color as "#rrggbbaa". With Relative it is
	// added to the value the field has when the tween starts. Empty means
	// [DefaultMove] for a position (relative) and is an error for any other
	// field.
	Value any
	// Relative adds Value to the start value instead of replacing it, so
	// every instance of a prefab moves from where it is placed.
	//
	// +game:default=true
	Relative bool
	// Seconds is the duration of one run to the end value.
	//
	// +game:default=2
	Seconds float32
	// Ease shapes the motion.
	//
	// +game:default=tween.InOutSine
	Ease tween.Ease
	// Delay is the wait in seconds before the tween starts.
	Delay float32
	// Loop is what happens at the end value.
	Loop Loop

	// started is set when the system started the tween, so it runs once.
	started bool
}
