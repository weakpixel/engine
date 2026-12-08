package extmod

import "github.com/weakpixel/engine/gfx"

// Pos is a position local to the extension module.
type Pos struct{ X, Y float64 }

// Thing mixes a local component with one of the engine.
// +game:object
type Thing struct {
	// +game:component
	Pos *Pos

	// Position as the engine sees it.
	// +game:component
	Transform *gfx.Transform
}

// Placed is an editor feature over a local and an engine component: its
// generated registration must compile from another module too.
// +game:feature:label="Placed",category=Scene
type Placed struct {
	// +game:component
	// +game:init:X=1
	Pos *Pos
	// +game:component
	// +game:init:Scale.X=2
	Transform *gfx.Transform
}

// Marker is a preset that turns Placed on.
// +game:preset:label="Marker",base=Object
type Marker struct {
	Placed
}
