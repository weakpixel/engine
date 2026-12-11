// Package combat is the Go form of the script library in combat.gs: the
// generator and package script/decl must describe both the same way.
package combat

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

// Health is how much damage an entity can take.
// +game:component
type Health struct {
	// Current is the health left.
	// +game:default=10
	// +game:editor:min=0,max=100
	Current int
	Max     int // Max is the health at full strength.
}

// Armor absorbs damage.
// +game:component:name=Plate,group=gear
type Armor struct {
	Value float32
	Small uint8
	Big   uint64
	Rate  float64
	Pos   gfx.Vec2 // where the armor sits
	// +game:default:X=1,Y=2
	Offset gfx.Vec2
	Bounds gfx.Rect
	Tint   gfx.Color
	Owner  ecs.Entity
	// +game:asset:kind=sprite
	Icon gfx.SpriteHandle `json:"-"`
	// +game:asset:kind=sound
	Hit   gfx.SoundHandle `json:"-"`
	Shiny bool
	// +game:editor:showIf=Shiny
	Glow  float32
	Label string
	Level int16
}

// +game:component:internal=true
type Stunned struct{}
