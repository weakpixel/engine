package editor

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// This file says where the viewport shows objects with gfx.ScreenSpace, whose
// positions are logical screen pixels of the game.

// screenView places the game's screen in the editor's world: its top-left
// corner is at origin, and one logical pixel is scale world units.
type screenView struct {
	origin gfx.Vec2
	scale  float32
}

func (v screenView) toWorld(p gfx.Vec2) gfx.Vec2  { return v.origin.Add(p.Mul(v.scale)) }
func (v screenView) toScreen(p gfx.Vec2) gfx.Vec2 { return p.Sub(v.origin).Mul(1 / v.scale) }

// screenView returns where the view shows the game's screen as a part of the
// world: a prefab stage around its origin, the room view in the camera frame,
// so that a status display is where the game shows it and pans and zooms with
// the room. It is false where objects are fixed to the view itself: during
// Play in a world, in a document and in the overview.
func (s *Session) screenView() (screenView, bool) {
	if s.InStage() {
		size := s.screenSize()
		return screenView{origin: gfx.Vec2{X: -float32(size.X) / 2, Y: -float32(size.Y) / 2}, scale: 1}, true
	}
	if s.play || s.world == nil || s.world.room == "" {
		return screenView{}, false
	}
	frame, ok := s.roomCameraFrame()
	if !ok {
		return screenView{}, false
	}
	return screenView{origin: frame.Min, scale: frame.W() / s.gameScreen().X}, true
}

// gameScreen is the logical size of the game's screen: [Config.Screen], or
// that of the view.
func (s *Session) gameScreen() gfx.Vec2 {
	size := s.cfg.Screen
	if size.X <= 0 || size.Y <= 0 {
		size = s.screenSize()
	}
	return gfx.Vec2{X: float32(size.X), Y: float32(size.Y)}
}

// screenToWorld converts logical screen pixels to where the view shows them.
func (s *Session) screenToWorld(p gfx.Vec2) gfx.Vec2 {
	if v, ok := s.screenView(); ok {
		return v.toWorld(p)
	}
	return s.e.Camera().ScreenToWorld(p, s.screenSize())
}

// ScreenPos is [Session.DocumentPos] for an object with gfx.ScreenSpace, which
// one on a screen layer of a world has too: it converts the world position p
// into the logical screen pixels that the view shows there.
func (s *Session) ScreenPos(p gfx.Vec2) gfx.Vec2 {
	if v, ok := s.screenView(); ok {
		return v.toScreen(p)
	}
	return s.e.Camera().WorldToScreen(p, s.screenSize())
}

func (s *Session) screenRectToWorld(r gfx.Rect) gfx.Rect {
	return normRect(s.screenToWorld(r.Min), s.screenToWorld(r.Max))
}

// objectWorldPoint converts p, in the space of e's Transform.Pos, to the
// editor's world coordinates: they differ for a ScreenSpace object.
func (s *Session) objectWorldPoint(e ecs.Entity, p gfx.Vec2) gfx.Vec2 {
	if !ecs.HasComp[gfx.ScreenSpace](s.e.World(), e) {
		return p
	}
	return s.screenToWorld(p)
}

// objectPoint is the inverse of [Session.objectWorldPoint]: it converts the
// world position p, such as the cursor, to the space of e's Transform.Pos.
func (s *Session) objectPoint(e ecs.Entity, p gfx.Vec2) gfx.Vec2 {
	if !ecs.HasComp[gfx.ScreenSpace](s.e.World(), e) {
		return p
	}
	return s.ScreenPos(p)
}

// roomCameraFrame returns the world rectangle one game screen shows in the
// open room, at the zoom its camera settings ask for; false while the screen
// size is unknown.
func (s *Session) roomCameraFrame() (gfx.Rect, bool) {
	room, ok := s.worldBounds()
	view := s.gameScreen()
	if !ok || view.X <= 0 || view.Y <= 0 {
		return gfx.Rect{}, false
	}
	manual := float32(1)
	if s.editCamSet && s.gameCamera.Zoom > 0 {
		manual = s.gameCamera.Zoom
	}
	return cameraFrame(room, view, game.CameraSettings(s.e.CameraBase(), s.world.camera), manual), true
}

// screenPreviewExtract turns the draw items in screen space into world-space
// items where [Session.screenView] shows the game's screen. The documents
// keep logical screen pixels.
type screenPreviewExtract struct{ s *Session }

func (x screenPreviewExtract) Run(ctx *system.Context) {
	v, ok := x.s.screenView()
	if !ok {
		return
	}
	q := ecs.GetResource[render.Queue](ctx.World)
	for i := range q.Len() {
		item := q.At(i)
		if item.Space != render.ScreenSpace {
			continue
		}
		item.Space = render.WorldSpace
		item.Pos = v.toWorld(item.Pos)
		if item.HasPrev {
			item.PrevPos = v.toWorld(item.PrevPos)
		}
		item.Scale = item.Scale.Mul(v.scale)
		if item.Kind == render.KindPanel {
			p := q.PanelOf(item)
			p.Clip = gfx.Rect{Min: v.toWorld(p.Clip.Min), Max: v.toWorld(p.Clip.Max)}
		}
	}
}
