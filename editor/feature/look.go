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

// Text draws a string.
// +game:feature:label="Text",category=Look
type Text struct {
	// +game:component
	Label *gfx.Label
}

// ScreenSprite draws an image in screen space (HUD, UI): the camera is
// ignored.
// +game:feature:label="Screen sprite",category=Look
type ScreenSprite struct {
	// +game:component
	ScreenSprite *gfx.ScreenSprite
}

// ScreenPanel draws a nine-slice image in screen space.
// +game:feature:label="Screen panel",category=Look
type ScreenPanel struct {
	// +game:component
	ScreenNineSlice *gfx.ScreenNineSlice
}
