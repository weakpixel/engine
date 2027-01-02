package render

import (
	"image"
	"math"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// Camera is a plain value: a CameraSystem writes it during Update and the
// Renderer reads a copy in Draw. Pos is the world point shown at the center
// of the viewport.
//
// All methods take the logical screen size in pixels (the size passed to
// Ebiten's Layout), because the camera itself does not know it.
type Camera struct {
	// Pos is the world position at the viewport center for the current
	// tick.
	Pos gfx.Vec2
	// Prev is the view (position, zoom, rotation) at the previous tick,
	// which Draw blends to the current one (see At). The engine records it
	// at the start of every tick (Snapshot). The zero Prev means "no
	// previous view": frames show the current view, as after Jump.
	Prev CameraPose
	// Zoom is the scale from world units to pixels. Zero means 1.
	Zoom float32
	// Rotation rotates the view, in radians, clockwise on screen.
	Rotation float32
	// Viewport is the screen region the camera draws into. The zero
	// rectangle means the whole screen.
	Viewport image.Rectangle
	// PixelSnap rounds the camera position so that the world sits on whole
	// logical pixels: viewport center - Pos*Zoom becomes an integer, which
	// moves the view by at most half a pixel per axis. The Renderer rounds
	// once per frame, after blending the previous view, and WorldToScreen,
	// ScreenToWorld and WorldBounds round the same way, so picking and
	// culling match the drawn pixels.
	//
	// Use it for pixel art. Without it, a camera at a sub-pixel position
	// under a non-integer Zoom changes, from frame to frame, which texels of
	// a sprite are drawn one pixel wide and which two, and the art shimmers
	// while the camera moves. It is ignored while Rotation is not 0.
	//
	// An entity the camera follows smoothly can wobble by a pixel: it and the
	// view are rounded on their own. PixelSnapZoomed avoids that where the
	// art does not need the rounding.
	PixelSnap bool
	// PixelSnapZoomed is PixelSnap only while Zoom is not a whole number. At
	// a whole zoom every texel has the same size at any camera position, so
	// nothing shimmers there without rounding. PixelSnap wins if both are set.
	PixelSnapZoomed bool
}

// snaps reports whether the camera rounds its view at its zoom.
func (c *Camera) snaps() bool {
	if c.PixelSnap {
		return true
	}
	z := float64(c.zoom())
	return c.PixelSnapZoomed && z != math.Trunc(z)
}

// pixelSnapped returns the camera as PixelSnap draws it: with Pos moved by
// at most half a pixel per axis so that the world-to-screen offset
// (viewport center - Pos*Zoom) is a whole number of pixels, and both snap
// fields cleared, so the result's methods don't round again. Every world point then
// keeps its sub-pixel phase on screen while the camera moves, so each sprite
// is rasterized the same way in every frame and only shifts as a whole.
// Where the camera does not round (no snap field, a whole zoom with
// PixelSnapZoomed, a rotation) only the fields are cleared, so the methods
// that call it don't call it again.
func (c Camera) pixelSnapped(screen image.Point) Camera {
	snaps := c.snaps() && c.Rotation == 0
	c.PixelSnap, c.PixelSnapZoomed = false, false
	if !snaps {
		return c
	}
	vp := c.ViewportRect(screen)
	z := float64(c.zoom())
	// float64: Pos*Zoom must round-trip exactly enough that the snapped
	// offset lands on the integer, not a hair beside it.
	snap := func(pos float32, lo, hi int) float32 {
		center := float64(lo+hi) / 2
		off := math.Round(center - float64(pos)*z)
		return float32((center - off) / z)
	}
	c.Pos.X = snap(c.Pos.X, vp.Min.X, vp.Max.X)
	c.Pos.Y = snap(c.Pos.Y, vp.Min.Y, vp.Max.Y)
	return c
}

// zoom returns Zoom with the zero value resolved to 1.
func (c *Camera) zoom() float32 {
	if c.Zoom == 0 {
		return 1
	}
	return c.Zoom
}

// ViewportRect returns the pixel region the camera draws into, given the
// screen size.
func (c *Camera) ViewportRect(screen image.Point) image.Rectangle {
	if c.Viewport.Empty() {
		return image.Rectangle{Max: screen}
	}
	return c.Viewport
}

// CameraPose is a camera's view at one tick. The zero CameraPose (Set
// false) means "none".
type CameraPose struct {
	Pos gfx.Vec2
	// Zoom and Rotation are as in Camera (a zero Zoom means 1).
	Zoom, Rotation float32
	// Set reports whether the pose was recorded.
	Set bool
}

// Snapshot records the current view in Prev. game.Engine calls it at the
// start of every tick; a schedule without the engine calls it in its first
// stage, before anything moves the camera.
func (c *Camera) Snapshot() {
	c.Prev = CameraPose{Pos: c.Pos, Zoom: c.Zoom, Rotation: c.Rotation, Set: true}
}

// Jump clears Prev, so the frames of the rest of the tick show the current
// view instead of sweeping from the old one: for cuts, snaps and editor
// camera moves.
func (c *Camera) Jump() { c.Prev = CameraPose{} }

// PrevPose returns the view at the start of the tick: Prev when it is set,
// else the current view. The result has Set true.
func (c *Camera) PrevPose() CameraPose {
	if c.Prev.Set {
		return c.Prev
	}
	return CameraPose{Pos: c.Pos, Zoom: c.Zoom, Rotation: c.Rotation, Set: true}
}

// At returns a copy whose view is blended from Prev to the current one by
// alpha in [0,1], for drawing between ticks: position and zoom linearly,
// rotation along the shorter arc. The copy has no Prev.
func (c Camera) At(alpha float32) Camera {
	if c.Prev.Set && alpha < 1 {
		p := c.Prev
		c.Pos = p.Pos.Lerp(c.Pos, alpha)
		pz, z := p.zoom(), c.zoom()
		c.Zoom = pz + (z-pz)*alpha
		c.Rotation = blendAngle(p.Rotation, c.Rotation, alpha)
	}
	c.Prev = CameraPose{}
	return c
}

// zoom returns Zoom with the zero value resolved to 1.
func (p CameraPose) zoom() float32 {
	if p.Zoom == 0 {
		return 1
	}
	return p.Zoom
}

// WorldToScreen converts a world position to logical screen pixels. With
// PixelSnap it uses the rounded position, as the Renderer draws.
func (c *Camera) WorldToScreen(p gfx.Vec2, screen image.Point) gfx.Vec2 {
	if c.snaps() {
		v := c.pixelSnapped(screen)
		return v.WorldToScreen(p, screen)
	}
	vp := c.ViewportRect(screen)
	sin, cos := xmath.Sincos(-c.Rotation)
	d := p.Sub(c.Pos)
	z := c.zoom()
	x := (d.X*cos - d.Y*sin) * z
	y := (d.X*sin + d.Y*cos) * z
	return gfx.Vec2{
		X: x + float32(vp.Min.X+vp.Max.X)/2,
		Y: y + float32(vp.Min.Y+vp.Max.Y)/2,
	}
}

// ScreenToWorld converts logical screen pixels to a world position, for
// mouse picking and aiming. It is the inverse of WorldToScreen, PixelSnap
// included.
func (c *Camera) ScreenToWorld(p gfx.Vec2, screen image.Point) gfx.Vec2 {
	if c.snaps() {
		v := c.pixelSnapped(screen)
		return v.ScreenToWorld(p, screen)
	}
	vp := c.ViewportRect(screen)
	z := c.zoom()
	x := (p.X - float32(vp.Min.X+vp.Max.X)/2) / z
	y := (p.Y - float32(vp.Min.Y+vp.Max.Y)/2) / z
	sin, cos := xmath.Sincos(c.Rotation)
	return gfx.Vec2{X: x*cos - y*sin + c.Pos.X, Y: x*sin + y*cos + c.Pos.Y}
}

// WorldBounds returns the axis-aligned world rectangle that contains
// everything the camera can see, for culling. With a rotation it is larger
// than the view (it bounds the rotated rectangle). With PixelSnap it is the
// rounded view's rectangle.
func (c *Camera) WorldBounds(screen image.Point) gfx.Rect {
	if c.snaps() {
		v := c.pixelSnapped(screen)
		return v.WorldBounds(screen)
	}
	vp := c.ViewportRect(screen)
	corners := [4]gfx.Vec2{
		{X: float32(vp.Min.X), Y: float32(vp.Min.Y)},
		{X: float32(vp.Max.X), Y: float32(vp.Min.Y)},
		{X: float32(vp.Max.X), Y: float32(vp.Max.Y)},
		{X: float32(vp.Min.X), Y: float32(vp.Max.Y)},
	}
	first := c.ScreenToWorld(corners[0], screen)
	r := gfx.Rect{Min: first, Max: first}
	for _, corner := range corners[1:] {
		w := c.ScreenToWorld(corner, screen)
		r.Min.X, r.Min.Y = min(r.Min.X, w.X), min(r.Min.Y, w.Y)
		r.Max.X, r.Max.Y = max(r.Max.X, w.X), max(r.Max.Y, w.Y)
	}
	return r
}

// DrawBounds returns the world rectangle that frames drawn during the
// current tick can show, for culling in extract systems: the union of
// WorldBounds at the previous view and at the current one. The Renderer
// blends the view between the two, so culling against the current view
// alone could drop a sliver at the trailing screen edge while the camera
// moves or zooms. PixelSnap needs no extra margin: rounding is monotonic,
// so the rounded blended view lies between the rounded end views, which
// WorldBounds already returns. A blended rotation can show slightly more
// than both end views; the bounds of a rotated view are already larger
// than the view, which covers it for the small turns of one tick.
func (c *Camera) DrawBounds(screen image.Point) gfx.Rect {
	prev := *c
	p := c.PrevPose()
	prev.Pos, prev.Zoom, prev.Rotation = p.Pos, p.Zoom, p.Rotation
	a, b := c.WorldBounds(screen), prev.WorldBounds(screen)
	r := gfx.Rect{
		Min: gfx.Vec2{X: min(a.Min.X, b.Min.X), Y: min(a.Min.Y, b.Min.Y)},
		Max: gfx.Vec2{X: max(a.Max.X, b.Max.X), Y: max(a.Max.Y, b.Max.Y)},
	}
	// While the zoom changes, the rounding is no longer monotonic in alpha:
	// a blended view can be snapped up to half a pixel past both end views.
	if (c.PixelSnap || c.PixelSnapZoomed) && p.zoom() != c.zoom() {
		m := 0.5 / min(p.zoom(), c.zoom())
		r.Min = r.Min.Sub(gfx.Vec2{X: m, Y: m})
		r.Max = r.Max.Add(gfx.Vec2{X: m, Y: m})
	}
	return r
}

// blendAngle blends two angles along the shorter arc, so a camera whose
// rotation wraps at ±π does not spin the long way round for a frame. Equal
// angles, the common case, skip the wrap.
func blendAngle(from, to, a float32) float32 {
	if from == to {
		return to
	}
	return xmath.LerpAngle(from, to, a)
}
