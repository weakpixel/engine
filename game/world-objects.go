package game

import (
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// minWorldObjects is the length up to which worldObjects keeps dead entities.
const minWorldObjects = 64

// worldObjects is the record of the entities that belong to the current world
// of the room director besides the objects of its rooms: what the scene
// spawns while the world is current, and travelers that left their room.
type worldObjects struct {
	// scene is the scene whose spawns are recorded, nil for none.
	scene    *Scene
	entities []ecs.Entity
	// sweepAt is the length at which dead entities are dropped. It is twice
	// the length after the last sweep, so a game that spawns shots for hours
	// keeps a short list and each spawn pays a constant share of the sweeps.
	sweepAt int
}

// add records ents.
func (o *worldObjects) add(w *ecs.World, ents []ecs.Entity) {
	if o.scene == nil {
		return
	}
	if len(o.entities)+len(ents) > max(o.sweepAt, minWorldObjects) {
		o.entities = slices.DeleteFunc(o.entities, func(en ecs.Entity) bool { return !w.IsAlive(en) })
		o.sweepAt = 2 * (len(o.entities) + len(ents))
	}
	o.entities = append(o.entities, ents...)
}

// BeginWorld starts the record of what belongs to a world of the scene s
// ([Engine.Root] is one): from now on it takes the entities that s owns, so
// those of [Context.Spawn], of scripts and of [Scene.Own], and those of
// [Engine.AddWorldObjects]. Entities that Go code creates directly in the
// ECS belong to the game, not to a world.
//
// It returns the entities recorded since the last BeginWorld, for
// [Engine.DeleteWorldObjects]; some may be dead. A nil s records nothing.
//
// The room director (package room) calls it at every world change. A game
// without the director has no worlds that end, and need not call it.
func (e *Engine) BeginWorld(s *Scene) (previous []ecs.Entity) {
	previous = e.worldObjects.entities
	e.worldObjects = worldObjects{scene: s}
	return previous
}

// AddWorldObjects records entities as part of the current world
// ([Engine.BeginWorld]), such as a traveler that left its room. Without a
// current world it does nothing.
func (e *Engine) AddWorldObjects(ents ...ecs.Entity) { e.worldObjects.add(e.world, ents) }

// DeleteWorldObjects deletes those of ents that are alive, with everything
// attached to them (hierarchy.Parent), now. It must not run while a view
// iterates.
func (e *Engine) DeleteWorldObjects(ents []ecs.Entity) { hierarchy.Delete(e.world, ents...) }
