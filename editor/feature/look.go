package feature

import "github.com/weakpixel/engine/gfx"

// Sprite draws an image at the object's position.
// +game:feature:label="Sprite",category=Look
type Sprite struct {
	// +game:component
	Sprite *gfx.Sprite
}

// Animation plays clips on the sprite.
// +game:feature:label="Animation",category=Look
type Animation struct {
	Sprite
	// +game:component
	Animator *gfx.Animator
}

// Panel draws a nine-slice image that resizes without distorting its
// border: a UI frame or panel.
// +game:feature:label="Panel",category=Look
type Panel struct {
	// +game:component
	NineSlice *gfx.NineSlice
}

// ParallaxPanel shows up to four images behind each other in a frame, each
// with its own parallax and scrolling: a sky with clouds, the view through a
// window.
// +game:feature:label="Parallax panel",category=Look
type ParallaxPanel struct {
	// +game:component
	// +game:init:Size.X=320
	// +game:init:Size.Y=180
	ParallaxPanel *gfx.ParallaxPanel
}

// Text draws a string.
// +game:feature:label="Text",category=Look
type Text struct {
	// +game:component
	Label *gfx.Label
}

// FixedToScreen draws the object's sprite, panels and text in screen space
// (HUD, UI): the position is in screen pixels and the camera is ignored.
// +game:feature:label="Fixed to screen",category=Look
type FixedToScreen struct {
	// +game:component
	ScreenSpace *gfx.ScreenSpace
}
