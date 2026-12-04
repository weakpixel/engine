package game

import (
	"maps"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/god"
)

// sceneOwners maps the entities of pushed scenes to their scene. The root's
// entities are not in it, so a game that never pushes a scene with
// entities keeps it empty and [Engine.SceneOf] costs one length check.
type sceneOwners map[ecs.Entity]*Scene

// SceneOf returns the scene that owns e: the scene that spawned it
// ([Context.Spawn], [Scene.Own]) or loaded the level it belongs to
// ([Scene.LoadLevel], [Scene.LoadMap], [Scene.LoadLevelBase]), else the
// root. A dead entity, or one that no scene owns, returns the root. Map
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

// ownObjects records the entities of objs for the level's scene.
func (e *Engine) ownObjects(l *Level, objs []god.Object) {
	if l.owner == nil {
		return
	}
	for _, o := range objs {
		e.own(l.owner, o.Entity)
	}
}

// ownLevel records every entity a level spawned so far for s; the rest are
// recorded as they spawn, through Level.owner.
func (e *Engine) ownLevel(s *Scene, l *Level) {
	l.owner = s
	e.ownObjects(l, l.objects)
	for _, m := range l.maps {
		e.own(s, m.Layers...)
	}
}

// forgetLevel drops the records of a scene level that is unloaded before its
// scene pops (a room change in a scene).
func (e *Engine) forgetLevel(l *Level) {
	if l.owner == nil || len(e.owners) == 0 {
		return
	}
	for _, o := range l.objects {
		delete(e.owners, o.Entity)
	}
	for _, m := range l.maps {
		for _, en := range m.Layers {
			delete(e.owners, en)
		}
	}
}

// forgetScene drops every record of s, when it pops.
func (e *Engine) forgetScene(s *Scene) {
	maps.DeleteFunc(e.owners, func(_ ecs.Entity, o *Scene) bool { return o == s })
}
