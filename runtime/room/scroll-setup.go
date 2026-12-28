package room

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// setupGrace is how long, in seconds, open borders wait for a traveler and
// for the camera before the director reports them missing. Code may spawn the
// hero a little later, and may move the camera itself.
const setupGrace = 1

// scrollSetup finds a game with open borders whose hero can only walk out of
// view, because it lacks a component. Nothing else would tell: every part of
// such a game is valid.
type scrollSetup struct {
	// alone and unseen are how long, in seconds, there has been no traveler,
	// and how long the leading one has been out of view with no camera.Target
	// in the World.
	alone, unseen float32
}

// checkSetup reports to Config.OnError, once each, a World without a
// traveler and a traveler the camera does not follow. view is what the
// camera shows and dt the seconds since the last call.
func (r *Rooms) checkSetup(view gfx.Rect, dt float32) {
	s := &r.scroll.setup
	p, ok := r.leader()
	if ok {
		s.alone = 0
	} else if s.alone += dt; s.alone >= setupGrace && (!r.anyRoom || r.hasTarget()) {
		r.reportOnce("setup traveler", fmt.Errorf("room: %q has open borders, but no entity has a RoomTraveler: "+
			"add one to the hero, or the game does not notice that it walks into another room", r.room))
	}
	if !ok || view.Contains(p) || r.e.CameraRig().Mode == camera.FollowStatic || r.hasTarget() {
		s.unseen = 0
	} else if s.unseen += dt; s.unseen >= setupGrace {
		r.reportOnce("setup camera", errors.New("room: the hero is out of view and no entity has a CameraTarget: "+
			"add one to the hero, so that the camera follows it"))
	}
}

// hasTarget reports whether the camera has an entity to follow.
func (r *Rooms) hasTarget() bool {
	for range r.targets.Each() {
		return true
	}
	return false
}
