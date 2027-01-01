package feature

import "github.com/weakpixel/engine/runtime/camera"

// CameraZone gives a part of a room a camera of its own: limits, zoom, mode.
// +game:feature:label="Camera zone",category=Rooms
type CameraZone struct {
	// +game:component
	// +game:init:Size.X=320
	// +game:init:Size.Y=180
	Zone *camera.Zone
}

// CameraZonePreset is a camera zone of one usual screen.
// +game:preset:name=CameraZone,label="Camera zone",category=Rooms
type CameraZonePreset struct {
	CameraZone
}
