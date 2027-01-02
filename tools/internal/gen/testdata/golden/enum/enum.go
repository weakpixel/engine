// +game:group:name=enum
//
// Package enum covers +game:enum: an integer type whose constants become
// the x-enum of its schema wherever encoding/json reaches it.
package enum

// +game:view
type Emitter struct {
	// +game:component
	Shape *Shape
}

// Kind is the shape of an emitter.
//
// +game:enum
type Kind uint16

// Kind values. Unexported and other-typed constants are not members.
const (
	// KindPoint spawns at the origin.
	KindPoint  Kind = iota
	KindCircle      // KindCircle spawns inside a circle.
	KindRect

	kindHidden Kind = 9
)

// Untyped is not a member of Kind.
const Untyped = 5

// OpenKind is an extensible shape suggestion set.
//
// +game:enum:open=true
type OpenKind uint8

const (
	OpenPoint OpenKind = iota
	OpenCircle
)

// Mood is a string type with listed values, in this order.
//
// +game:enum
type Mood string

const (
	// MoodWild shakes.
	MoodWild Mood = "wild"
	MoodCalm Mood = "calm" // MoodCalm stands still.
)

// Plain is an integer type without the marker; it stays a number.
type Plain int

// Shape uses Kind directly, through a pointer, a slice and a map.
type Shape struct {
	Kind   Kind
	Maybe  *Kind
	Many   []Kind
	ByName map[string]Kind
	Open   OpenKind
	Size   Plain
	Mood   Mood
	Moods  []Mood
}
