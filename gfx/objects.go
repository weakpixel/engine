package gfx

// Transform and Sprite are authored as level data, so they are Game Object
// components, and so are Animator, SoundEmitter and ParticleEmitter
// (standalone components, see components.go). Label is a component too;
// ScreenSpace is a standalone tag; DebugShape is runtime-only.
//
// Visual and Text are typed views for code: they name the components a
// system works with and are not part of level or prefab files.

// Visual is a positioned, drawn thing: the typed view of the renderer's
// minimal set of components. Game views embed it with +game:embed.
// +game:view
type Visual struct {
	// Where the entity is.
	// +game:component
	Transform *Transform
	// How the entity looks.
	// +game:component
	Sprite *Sprite
}

// Text is a Label placed by a Transform: the typed view of a text entity.
// The Label is drawn in the world unless the entity has a ScreenSpace.
// +game:view
type Text struct {
	// Where the text is.
	// +game:component
	Transform *Transform
	// The string and how it is drawn.
	// +game:component
	Label *Label
}
