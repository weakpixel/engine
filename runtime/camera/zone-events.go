package camera

import "github.com/weakpixel/ecs"

// ZoneEntered is the event (system.EventsOf[ZoneEntered]) that the camera
// went into a [Zone]. game.Engine sends it in StageCamera, so a system in
// StageSimulate reads it a tick later. Going from one zone straight into
// another sends ZoneLeft first. A zone that moves or changes its settings
// while the camera is in it sends nothing.
type ZoneEntered struct {
	// Zone is the entity with the Zone.
	Zone ecs.Entity
	// Target is the entity the camera follows.
	Target ecs.Entity
}

// ZoneLeft is the event that the camera went out of a [Zone], also because
// the zone is gone or the game entered another room. It names the Target of
// the zone's ZoneEntered. Either entity may be dead.
type ZoneLeft struct {
	Zone   ecs.Entity
	Target ecs.Entity
}
