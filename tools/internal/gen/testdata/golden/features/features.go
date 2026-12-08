// Package features covers what editors read beside the schemas: internal
// components, base classes, features and presets.
package features

// Pos is where an entity is.
// +game:component
type Pos struct{ X, Y float32 }

// Sprite draws an image.
// +game:component
type Sprite struct {
	Image string
}

// Touch is runtime state physics fills: editors hide it.
// +game:component:internal=true
type Touch struct {
	Ground bool
}

// Thing is the plain object editors start from.
// +game:object:base=true
type Thing struct {
	// +game:component
	Pos *Pos
}

// Visual is not a base.
// +game:object
type Visual struct {
	// +game:embed
	Thing
	// +game:component
	Sprite *Sprite
	// +game:component
	// +game:optional
	Touch *Touch
}

// BodyKind says how a body moves.
//
// +game:enum
type BodyKind uint8

// Body kinds.
const (
	Dynamic BodyKind = iota
	Kinematic
)

// Body is moved by physics.
// +game:component
type Body struct {
	Kind BodyKind
	// +game:default=1
	Mass float32
	Drag struct{ X, Y float32 }
}

// Velocity is a speed.
// +game:component
type Velocity struct{ X, Y float32 }

// Drawn shows a sprite.
// +game:feature:label="Sprite",category=Look
type Drawn struct {
	// +game:component
	Sprite *Sprite
}

// DynamicBody is pushed around by physics.
// +game:feature:name=DynamicBody,label="Dynamic body",category=Physics,oneOf=Movement
type DynamicFeature struct {
	Drawn
	// +game:component
	// +game:init:Kind=Dynamic
	Body *Body
	// +game:component
	Velocity *Velocity
	// +game:component
	Touch *Touch
}

// KinematicBody moves by its velocity only.
// +game:feature:label="Kinematic body",category=Physics,oneOf=Movement
type KinematicBody struct {
	Drawn
	// +game:component
	// +game:init:Kind=Kinematic,Drag.X=0.5
	Body *Body
	// +game:component
	Velocity *Velocity
}

// Crate is a heavy box.
// +game:preset:label="Crate",base=Thing
type Crate struct {
	DynamicFeature
	// +game:component
	// +game:init:Mass=4
	Body *Body
}
