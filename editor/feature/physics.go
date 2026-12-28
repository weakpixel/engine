package feature

import (
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
)

// Collision gives the object a shape that collides and triggers events.
// +game:feature:label="Collision",category=Physics
type Collision struct {
	// +game:component
	Collider *collision.Collider
}

// Mover moves by its Velocity, stops at walls and pushes or stands on
// bodies, but physics never pushes it: the character controller of the
// physics guide (MoveAndSlide or a script sets the Velocity). Its Mover
// component holds the move options of MoveAndSlideMover.
// +game:feature:label="Mover",category=Movement,oneOf=Movement
type Mover struct {
	Collision
	// +game:component
	Velocity *physics.Velocity
	// +game:component
	Contacts *physics.Contacts
	// +game:component
	Mover *physics.Mover
}

// KinematicBody moves only by its Velocity, set by code or tweens: it
// carries riders, pushes dynamic bodies and is never pushed.
// +game:feature:label="Kinematic body",category=Movement,oneOf=Movement
type KinematicBody struct {
	Collision
	// +game:component
	// +game:init:Kind=physics.Kinematic
	Body *physics.Body
	// +game:component
	Velocity *physics.Velocity
	// +game:component
	Contacts *physics.Contacts
}

// DynamicBody is moved by physics: gravity, collisions and other bodies.
// +game:feature:label="Dynamic body",category=Movement,oneOf=Movement
type DynamicBody struct {
	Collision
	// +game:component
	// +game:init:Kind=physics.Dynamic
	Body *physics.Body
	// +game:component
	Velocity *physics.Velocity
	// +game:component
	Contacts *physics.Contacts
}

// Surface sets how the collider's surface behaves: friction, bounce, a
// conveyor's surface velocity.
// +game:feature:label="Surface",category=Physics
type Surface struct {
	Collision
	// +game:component
	Material *physics.Material
}

// DrivenByTweens moves a kinematic body to a target that code or a tween
// sets every tick, so a tweened platform still carries riders.
// +game:feature:label="Driven by tweens",category=Movement
type DrivenByTweens struct {
	KinematicBody
	// +game:component
	Target *physics.KinematicTarget
}
