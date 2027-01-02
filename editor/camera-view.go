package editor

import (
	"cmp"
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// This file draws what a camera does, for the camera of a room and for that
// of a camera zone: the screen it shows, and on it the dead zone and the
// look-ahead, each with a label that says what it is.

const (
	// cameraLabelSize is the font size of the labels, in gizmo pixels.
	cameraLabelSize = 12
	// lookDots is how many dots draw the look-ahead.
	lookDots = 32
	// dashLength is the length of a dash and of the gap after it, in gizmo
	// pixels.
	dashLength = 5
)

var (
	deadZoneColor  = color.RGBA{R: 120, G: 235, B: 130, A: 255}
	lookAheadColor = color.RGBA{R: 255, G: 160, B: 60, A: 255}
	// gizmoRimColor is the dark rim of the camera's lines, which keeps them
	// readable on a bright picture.
	gizmoRimColor = color.RGBA{A: 150}
)

// cameraView is what one game screen shows with the settings set.
type cameraView struct {
	frame gfx.Rect // the world rectangle of the screen
	set   camera.Settings
	zoom  float32
}

// deadZone returns the part of the screen in which the target moves without
// moving the camera, and false without a dead zone. The camera does not
// follow along a locked axis, so there the part is the whole screen.
func (v cameraView) deadZone() (gfx.Rect, bool) {
	if v.set.Mode == camera.FollowStatic || v.set.Mode != camera.FollowDeadZone && !v.set.DeadZone.On {
		return gfx.Rect{}, false
	}
	half := cmp.Or(v.set.DeadZone.HalfSize, camera.DefaultDeadZone)
	r := gfx.Rect{Min: v.frame.Center().Sub(half), Max: v.frame.Center().Add(half)}
	switch v.set.Axes {
	case camera.AxesX:
		r.Min.Y, r.Max.Y = v.frame.Min.Y, v.frame.Max.Y
	case camera.AxesY:
		r.Min.X, r.Max.X = v.frame.Min.X, v.frame.Max.X
	}
	return r, true
}

// lookAhead returns how far on each axis the target gets from the middle of
// the screen while the camera looks ahead of it, and false without a
// look-ahead.
func (v cameraView) lookAhead() (gfx.Vec2, bool) {
	if v.set.Mode == camera.FollowStatic || v.set.Mode != camera.FollowLookAhead && !v.set.LookAhead.On {
		return gfx.Vec2{}, false
	}
	d := v.set.LookAhead.Distance
	if d <= 0 {
		d = camera.DefaultLookDistance
	}
	reach := gfx.Vec2{X: d, Y: d}
	switch v.set.Axes {
	case camera.AxesX:
		reach.Y = 0
	case camera.AxesY:
		reach.X = 0
	}
	return reach, true
}

// drawCameraView draws the frame of v with a label that starts with name,
// and with stages the dead zone and the look-ahead.
func (s *Session) drawCameraView(screen ebiten.FinalScreen, name string, v cameraView, stages bool) {
	r := s.windowRect(v.frame)
	s.strokeRim(screen, r, 2, cameraFrameColor)
	label := name + ": one screen, zoom " + shortNumber(v.zoom)
	s.drawCameraLabel(screen, label, gfx.Vec2{X: r.Min.X, Y: r.Max.Y + roomLabelGap*s.gizmoPx()}, cameraFrameColor)
	if !stages {
		return
	}
	if dead, ok := v.deadZone(); ok {
		w := s.windowRect(dead)
		s.strokeDashes(screen, w, deadZoneColor)
		size := dead.Size()
		s.drawCameraLabel(screen, fmt.Sprintf("Dead zone %s × %s", shortNumber(size.X), shortNumber(size.Y)), gfx.Vec2{X: w.Min.X, Y: w.Max.Y + roomLabelGap*s.gizmoPx()}, deadZoneColor)
	}
	if reach, ok := v.lookAhead(); ok {
		c := v.frame.Center()
		w := s.windowRect(gfx.Rect{Min: c.Sub(reach), Max: c.Add(reach)})
		s.drawLookAhead(screen, w)
		s.drawCameraLabel(screen, "Look-ahead "+shortNumber(max(reach.X, reach.Y)), gfx.Vec2{X: w.Min.X, Y: w.Min.Y - s.cameraLabelHeight() - roomLabelGap*s.gizmoPx()}, lookAheadColor)
	}
}

// drawLookAhead draws the reach of a look-ahead, r in window pixels, as a
// dotted ellipse, which is a line for a camera that follows one axis.
func (s *Session) drawLookAhead(screen ebiten.FinalScreen, r gfx.Rect) {
	c, half, dot := r.Center(), r.Size().Mul(0.5), 3*s.gizmoPx()
	for i := range lookDots {
		sin, cos := math.Sincos(float64(i) * 2 * math.Pi / lookDots)
		x, y := c.X+float32(cos)*half.X-dot/2, c.Y+float32(sin)*half.Y-dot/2
		s.fillRect(screen, x-1, y-1, dot+2, dot+2, gizmoRimColor)
		s.fillRect(screen, x, y, dot, dot, lookAheadColor)
	}
}

// strokeRim outlines the window rectangle r, width gizmo pixels wide inside
// it, with a dark rim on both sides.
func (s *Session) strokeRim(screen ebiten.FinalScreen, r gfx.Rect, width float32, c color.RGBA) {
	r = wholePixels(r)
	w := max(round32(width*s.gizmoPx()), 1)
	s.strokeRect(screen, r.Grow(1), gizmoRimColor)
	s.strokeRect(screen, r.Grow(-w), gizmoRimColor)
	s.fillRect(screen, r.Min.X, r.Min.Y, r.W(), w, c)
	s.fillRect(screen, r.Min.X, r.Max.Y-w, r.W(), w, c)
	s.fillRect(screen, r.Min.X, r.Min.Y+w, w, r.H()-2*w, c)
	s.fillRect(screen, r.Max.X-w, r.Min.Y+w, w, r.H()-2*w, c)
}

// strokeDashes outlines the window rectangle r with dashes on a dark line.
func (s *Session) strokeDashes(screen ebiten.FinalScreen, r gfx.Rect, c color.RGBA) {
	r = wholePixels(r)
	w, dash := max(round32(2*s.gizmoPx()), 1), dashLength*s.gizmoPx()
	s.strokeRect(screen, r.Grow(1), gizmoRimColor)
	// Dashes longer than the view would only cost draws.
	step := max(2*dash, max(r.W(), r.H())/200)
	for x := r.Min.X; x < r.Max.X; x += step {
		n := min(step/2, r.Max.X-x)
		s.fillRect(screen, x, r.Min.Y, n, w, c)
		s.fillRect(screen, x, r.Max.Y-w, n, w, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y += step {
		n := min(step/2, r.Max.Y-y)
		s.fillRect(screen, r.Min.X, y, w, n, c)
		s.fillRect(screen, r.Max.X-w, y, w, n, c)
	}
}

// wholePixels rounds r to whole pixels: a thin line between two pixels is
// blurred, and mixes with its rim.
func wholePixels(r gfx.Rect) gfx.Rect {
	return gfx.Rect{
		Min: gfx.Vec2{X: round32(r.Min.X), Y: round32(r.Min.Y)},
		Max: gfx.Vec2{X: round32(r.Max.X), Y: round32(r.Max.Y)},
	}
}

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

// cameraLabelHeight is the height of a label's plate in window pixels.
func (s *Session) cameraLabelHeight() float32 {
	return lineHeight(cameraLabelSize*s.gizmoPx()) + roomLabelPad*s.gizmoPx()
}

// cameraLabelWidth is the width of the plate of the label t.
func (s *Session) cameraLabelWidth(t string) float32 {
	return textWidth(t, overlayFace(cameraLabelSize*s.gizmoPx())) + 2*roomLabelPad*s.gizmoPx()
}

// drawCameraLabel draws t in the color c on a dark plate, whose top left
// corner is the window pixel at.
func (s *Session) drawCameraLabel(screen ebiten.FinalScreen, t string, at gfx.Vec2, c color.RGBA) {
	px := s.gizmoPx()
	s.fillRect(screen, at.X, at.Y, s.cameraLabelWidth(t), s.cameraLabelHeight(), roomLabelPlate)
	s.texts.draw(screen, t, cameraLabelSize*px, at.Add(gfx.Vec2{X: roomLabelPad * px, Y: roomLabelPad * px / 2}), c)
}

// shortNumber writes v with at most two digits after the point.
func shortNumber(v float32) string {
	return fmt.Sprint(math.Round(float64(v)*100) / 100)
}
