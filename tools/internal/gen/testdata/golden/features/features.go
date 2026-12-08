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
