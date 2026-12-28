package room

import (
	"cmp"
	"math"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/xmath"
)

// This file moves the game through rooms with open borders, without a
// transition: it finds the room the travelers are in and lets the camera
// see into the rooms beside it, or slide there (slide.go).

// reachTime is the time constant, in seconds, with which the view's limits
// follow a change (a higher or lower room next door), when the rig has no
// Blend of its own.
const reachTime = 0.2

// DefaultEffectEase is how long, in seconds, the layer effects take to
// change at an open border, for a zero Config.EffectEase.
const DefaultEffectEase = 0.5

// scrolls reports whether the current room has open borders to another one.
func (r *Rooms) scrolls() bool {
	if r.cfg.NoExits || r.current == nil || !r.current.Spawned() {
		return false
	}
	lay := r.layoutOf(r.current)
	i := lay.index(r.room)
	return i >= 0 && len(lay.places[i].links) > 0
}

// scrollRooms runs once per tick without a transition: it loads and unloads
// the rooms around the view, and makes the room the leading traveler walked
// into the current one. A game with closed borders pays for scrolls alone.
func (r *Rooms) scrollRooms() {
	if !r.scrolls() {
		r.closeBorders()
		return
	}
	r.pollLoads()
	lay := r.layoutOf(r.current)
	here := lay.index(r.room)
	wanted := -1
	if p, ok := r.leader(); ok {
		if to := lay.crossed(here, p); to != here {
			id := lay.places[to].id
			if next := r.neighbor(r.world, id); next != nil && next.Spawned() {
				slides := lay.slides(here, to)
				r.cross(next, slides)
				if slides && r.run == nil {
					r.releaseLate()
					r.startSlide()
					return
				}
				here = to
			} else if !r.scroll.failed[id] {
				if next != nil {
					next.Hurry()
				}
				wanted = to
			}
		}
	}
	if wanted < 0 {
		r.releaseLate()
	} else if r.scroll.late == nil {
		r.scroll.late = r.e.Hold()
	}
	if r.run != nil {
		return // OnEnter started a transition
	}
	view := r.view()
	r.loadNear(lay, here, wanted, view)
	r.unloadFar(lay, here, view)
	dt := float32(r.e.Time().Unscaled.Seconds())
	r.followReach(dt)
	r.checkSetup(view, dt)
}

// closeBorders ends what open borders started, after the world's text or the
// current room changed to closed ones. Without that it does nothing.
func (r *Rooms) closeBorders() {
	r.releaseLate()
	if len(r.scroll.loaded) > 1 && r.current != nil && r.current.Spawned() {
		r.unloadApartFrom(r.current)
	}
	r.clearReach()
}

// releaseLate ends the hold for a room that is not there yet.
func (r *Rooms) releaseLate() {
	if r.scroll.late != nil {
		r.scroll.late()
		r.scroll.late = nil
	}
}

// leader returns the position of the traveler that decides which room is
// the current one: one the camera follows, else the one with the lowest id.
func (r *Rooms) leader() (gfx.Vec2, bool) {
	var best ecs.Entity
	var pos gfx.Vec2
	found, target := false, false
	for en, c := range r.travelers.Each() {
		followed := ecs.HasComp[camera.Target](r.w, en)
		if found && (target && !followed || target == followed && en.ID > best.ID) {
			continue
		}
		t, _ := c.Unpack()
		best, pos, found, target = en, t.Pos, true, followed
	}
	return pos, found
}

// cross makes the loaded neighbor next the current room; slides says that
// the border to it does.
func (r *Rooms) cross(next *game.Room, slides bool) {
	from := r.room
	r.leave(Left{From: from, To: next.ID(), Room: r.current, Scrolled: true})
	r.room, r.current = next.ID(), next
	if r.e.AutoRoomCamera() {
		r.e.EnterRoomCamera(next)
	} else {
		r.e.CameraRig().Bounds = next.Bounds()
	}
	ease := cmp.Or(r.cfg.EffectEase, DefaultEffectEase)
	if slides {
		ease = r.slideTime()
	}
	r.e.EaseRoomEffects(next, ease)
	r.syncBackdrops()
	r.enter(Entered{From: from, To: r.room, World: r.world, Room: next, Scrolled: true})
}

// settled loads the rooms around the travelers a transition just placed and
// reports whether everything the view shows is there.
func (r *Rooms) settled() bool {
	if !r.scrolls() {
		return true
	}
	r.pollLoads()
	lay := r.layoutOf(r.current)
	here := lay.index(r.room)
	view := r.view()
	r.loadNear(lay, here, -1, view)
	r.unloadFar(lay, here, view)
	r.followReach(0)
	for i := range lay.places {
		p := &lay.places[i]
		if i == here || !lay.connected(here, i) || r.scroll.failed[p.id] || !p.rect.Overlaps(view) {
			continue
		}
		if l := r.neighbor(r.world, p.id); l == nil || !l.Spawned() || !l.Done() {
			if l != nil {
				l.Hurry()
			}
			return false
		}
	}
	return true
}

// reachEase is the camera.Rig.Reach the director sets, which moves smoothly
// when the rooms around the travelers change.
type reachEase struct {
	// set is the last rectangle given to the rig, the zero Rect for none.
	set gfx.Rect
	// to is where the limits go, from where they were when to changed, and
	// weight how much of from is left: 1 at the change, then down to 0.
	to, from gfx.Rect
	weight   float32
}

// next returns the limits dt seconds later, on their way to the rectangle to.
// near is the area around the traveler outside of which an edge cannot touch
// the view: only the part of a change inside it is eased, so a room that is
// far larger does not pull the camera away in one tick, and the limits do not
// lag behind a fast traveler.
func (r *reachEase) next(to, near gfx.Rect, dt float32) gfx.Rect {
	if to != r.to {
		r.to, r.from, r.weight = to, r.set, 1
	}
	r.weight *= float32(math.Exp(float64(-dt / reachTime)))
	if r.weight < 0.01 {
		r.weight = 0
		return to
	}
	f, w := &r.from, r.weight
	return gfx.Rect{
		Min: gfx.Vec2{X: easeLow(&f.Min.X, to.Min.X, near.Min.X, w), Y: easeLow(&f.Min.Y, to.Min.Y, near.Min.Y, w)},
		Max: gfx.Vec2{X: easeHigh(&f.Max.X, to.Max.X, near.Max.X, w), Y: easeHigh(&f.Max.Y, to.Max.Y, near.Max.Y, w)},
	}
}

// easeLow returns a left or top edge on its way from from to to, w being the
// part of from that is left. Only what is inside near counts. An edge that
// starts and ends outside is at its end at once, and from is set so that it
// stays there when near moves on.
func easeLow(from *float32, to, near, w float32) float32 {
	if *from <= near && to <= near {
		*from = to
	}
	if *from == to {
		return to
	}
	return xmath.Lerp(max(to, near), max(*from, near), w)
}

// easeHigh is easeLow for a right or bottom edge.
func easeHigh(from *float32, to, near, w float32) float32 {
	if *from >= near && to >= near {
		*from = to
	}
	if *from == to {
		return to
	}
	return xmath.Lerp(min(to, near), min(*from, near), w)
}

// followReach lets the view reach into the rooms beside the leading traveler
// (camera.Rig.Reach). The limits move there within a moment, or at once
// for dt 0. It leaves the camera alone in the static mode, which shows the
// current room, and when the game has set Bounds of its own.
func (r *Rooms) followReach(dt float32) {
	rig := r.e.CameraRig()
	if rig.Mode == camera.FollowStatic || rig.Bounds != r.current.Bounds() {
		r.clearReach()
		return
	}
	view := r.view()
	p, ok := r.leader()
	if !ok {
		p = view.Center()
	}
	lay := r.layoutOf(r.current)
	// Two views away an edge touches no view, whatever the follow mode does.
	to := lay.reach(lay.index(r.room), p, view.Size().Mul(2))
	e := &r.scroll.reach
	if dt > 0 && e.set != (gfx.Rect{}) && rig.Blend <= 0 {
		e.set = e.next(to, gfx.Rect{Min: p, Max: p}.GrowV(view.Size()), dt)
	} else {
		*e = reachEase{set: to, to: to}
	}
	rig.Reach = e.set
}

// clearReach takes back the reach the director set.
func (r *Rooms) clearReach() {
	e := &r.scroll.reach
	if e.set == (gfx.Rect{}) {
		return
	}
	if rig := r.e.CameraRig(); rig.Reach == e.set {
		rig.Reach = gfx.Rect{}
	}
	*e = reachEase{}
}
