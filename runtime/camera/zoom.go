package camera

import (
	"fmt"
	"math"

	"github.com/weakpixel/engine/gfx"
)

// ZoomMode selects how the rig sets Camera.Zoom. The zero value "" means
// ZoomManual. Values are plain strings so they read well in config files.
//
// +game:enum
type ZoomMode string

// The zoom modes.
const (
	// ZoomManual leaves Camera.Zoom to the game. It is the default.
	ZoomManual ZoomMode = "manual"
	// ZoomFixed sets Zoom.Value.
	ZoomFixed ZoomMode = "fixed"
	// ZoomFit is the largest zoom that shows all of Rig.Bounds; the axis
	// with room to spare shows more than the bounds.
	ZoomFit ZoomMode = "fit"
	// ZoomFill is the smallest zoom at which Rig.Bounds covers the whole
	// viewport; one axis of the bounds is cropped.
	ZoomFill ZoomMode = "fill"
	// ZoomFitWidth makes the width of Rig.Bounds fill the viewport.
	ZoomFitWidth ZoomMode = "fit-width"
	// ZoomFitHeight makes the height of Rig.Bounds fill the viewport.
	ZoomFitHeight ZoomMode = "fit-height"
)

// Zoom is the zoom policy of a [Rig]: which zoom the rig writes to
// Camera.Zoom, and how.
type Zoom struct {
	// Mode is the policy; "" means ZoomManual. An unknown mode panics in
	// System.Run and Check.
	Mode ZoomMode
	// Value is the zoom of ZoomFixed; it must be positive. Other modes
	// ignore it.
	Value float32
	// Integer rounds the zoom down to a whole number, and a zoom below 1
	// down to 1/n with n the next whole number above 1/zoom, so pixel art
	// keeps a regular pixel grid. It applies to every mode but manual.
	Integer bool
}

// Check panics with `camera: unknown zoom mode "x"` for an unknown Mode,
// and with `camera: fixed zoom needs a positive Value` for ZoomFixed with a
// Value of zero or less.
func (z Zoom) Check() {
	if !z.Mode.known() {
		panic(fmt.Sprintf("camera: unknown zoom mode %q", string(z.Mode)))
	}
	if z.Mode == ZoomFixed && z.Value <= 0 {
		panic("camera: fixed zoom needs a positive Value")
	}
}

// known reports whether m is one of the constants or the zero value.
func (m ZoomMode) known() bool {
	switch m {
	case "", ZoomManual, ZoomFixed, ZoomFit, ZoomFill, ZoomFitWidth, ZoomFitHeight:
		return true
	}
	return false
}

// For returns the zoom the policy asks for with the world rectangle
// bounds and a viewport of view pixels (Camera.ViewportRect's size), or 0
// for "leave the zoom alone": the manual mode, and a fit mode without bounds
// (or with empty ones). The system uses it every tick; tools use it to
// preview a policy. It does not allocate.
func (z Zoom) For(bounds gfx.Rect, view gfx.Vec2) float32 {
	var v float32
	switch z.Mode {
	case ZoomFixed:
		v = z.Value
	case ZoomFit, ZoomFill, ZoomFitWidth, ZoomFitHeight:
		if bounds.Empty() {
			return 0
		}
		sx, sy := view.X/bounds.W(), view.Y/bounds.H()
		switch z.Mode {
		case ZoomFit:
			v = min(sx, sy)
		case ZoomFill:
			v = max(sx, sy)
		case ZoomFitWidth:
			v = sx
		default:
			v = sy
		}
	default:
		return 0
	}
	if v <= 0 {
		return 0
	}
	if z.Integer {
		v = wholeZoom(v)
	}
	return v
}

// wholeZoom rounds v (positive) to a whole zoom, or 1/n below 1.
func wholeZoom(v float32) float32 {
	if v >= 1 {
		return float32(math.Floor(float64(v)))
	}
	return 1 / float32(math.Ceil(1/float64(v)))
}
