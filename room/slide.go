package room

import "time"

// This file moves the view across a border with worldfile.BordersSlide: the
// room changes as at an open border, then the camera glides over to the new
// room while the game holds.

// DefaultSlide is the duration, in seconds, of the slide at a border, for a
// zero Config.Slide.
const DefaultSlide = 0.5

// startSlide lets the view slide into the room that has just become the
// current one.
func (r *Rooms) startSlide() {
	d := r.cfg.Slide
	if d == 0 {
		d = DefaultSlide
	}
	// Reach first: the glide ends where the new room's limits put the view.
	r.followReach(0)
	r.e.CameraRig().Glide(time.Duration(d * float32(time.Second)))
	if d < 0 {
		return
	}
	r.scroll.slide = func() {}
	if !r.cfg.KeepSimulating {
		r.scroll.slide = r.e.Hold()
	}
}

// sliding reports whether the view slides, and lets the game go on once it
// has arrived.
func (r *Rooms) sliding() bool {
	if r.scroll.slide == nil {
		return false
	}
	if r.e.CameraRig().Gliding() {
		return true
	}
	r.endSlide()
	return false
}

// endSlide ends the hold of a slide, if there is one.
func (r *Rooms) endSlide() {
	if r.scroll.slide != nil {
		r.scroll.slide()
		r.scroll.slide = nil
	}
}
