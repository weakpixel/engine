package feature

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/script"
)

// Script runs a goscript behavior on the object.
// +game:feature:label="Script",category=Behavior
type Script struct {
	// +game:component
	Behavior *script.Behavior
}

// CameraTarget makes the camera follow the object.
// +game:feature:label="Camera target",category=Scene
type CameraTarget struct {
	// +game:component
	Target *camera.Target
}

// PlayerControlled says which input player controls the object.
// +game:feature:label="Player controlled",category=Scene
type PlayerControlled struct {
	// +game:component
	PlayerSlot *gfx.PlayerSlot
}

// IgnoresTimeScale keeps the object animating while game time is slowed
// or paused: a pause menu.
// +game:feature:label="Ignores time scale",category=Scene
type IgnoresTimeScale struct {
	// +game:component
	UnscaledTime *gfx.UnscaledTime
}
