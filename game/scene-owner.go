package game

import (
	"maps"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/god"
)

// sceneOwners maps the entities of pushed scenes to their scene. The root's
// entities are not in it, so a game that never pushes a scene with
// entities keeps it empty and [Engine.SceneOf] costs one length check.
type sceneOwners map[ecs.Entity]*Scene

// SceneOf returns the scene that owns e: the scene that spawned it
// ([Context.Spawn], [Scene.Own]) or loaded the room it belongs to
// ([Scene.LoadRoom]), else the root. A dead entity, or one that no scene owns, returns the root. Map
// layer entities count; other entities a map spawns do not.
//
// Systems that run per scene use it to pick their entities: a behavior
// runner on a pause scene runs that scene's buttons, the root's runner the
// rest. It is a map lookup when scenes own entities and allocates nothing.
func (e *Engine) SceneOf(en ecs.Entity) *Scene {
	if len(e.owners) == 0 {
		return e.root
	}
	if s, ok := e.owners[en]; ok {
		return s
	}
	return e.root
}

// own records that s owns ents. The root owns everything unrecorded, so it
// records nothing.
func (e *Engine) own(s *Scene, ents ...ecs.Entity) {
	if s == nil || s == e.root {
		return
	}
	if e.owners == nil {
		e.owners = sceneOwners{}
	}
	for _, en := range ents {
		e.owners[en] = s
	}
}

// ownObjects records the entities of objs for the room's scene.
func (e *Engine) ownObjects(r *Room, objs []god.Object) {
	if r.owner == nil {
		return
	}
	for _, o := range objs {
		e.own(r.owner, o.Entity)
	}
}

// ownRoom records every entity a room spawned so far for s; the rest are
// recorded as they spawn, through Room.owner.
func (e *Engine) ownRoom(s *Scene, r *Room) {
	r.owner = s
	e.ownObjects(r, r.objects)
	e.own(s, r.tiles.Layers...)
}

// forgetRoom drops the records of a scene's room that is unloaded before its
// scene pops (a room change in a scene).
func (e *Engine) forgetRoom(r *Room) {
	if r.owner == nil || len(e.owners) == 0 {
		return
	}
	for _, o := range r.objects {
		delete(e.owners, o.Entity)
	}
	for _, en := range r.tiles.Layers {
		delete(e.owners, en)
	}
}

// forgetScene drops every record of s, when it pops.
func (e *Engine) forgetScene(s *Scene) {
	maps.DeleteFunc(e.owners, func(_ ecs.Entity, o *Scene) bool { return o == s })
}
