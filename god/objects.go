package god

import (
	"iter"

	"github.com/weakpixel/ecs"
)

// Objects yields the entities of world that a document holds: every entity
// with at least one registered component type that is not internal (see
// [ComponentSchema.Internal]), as an Object with [Object.Prefab] and
// [Object.Part] set from its [PrefabInstance] tag, in query order
// (archetype, then row; not creation order). Entities with only internal
// or unregistered components (run-time helpers) are left out. Its result
// can go straight to [Serialize]:
//
//	god.Serialize(world, w, slices.Collect(god.Objects(world))...)
//
// It looks up every registered component type once per entity: a tool
// path, not a per-tick one. Structural changes to world while iterating
// follow the rules of [ecs.Query.Each].
func Objects(world *ecs.World) iter.Seq[Object] {
	return func(yield func(Object) bool) {
		var authored []ecs.ComponentID
		for c := range Components() {
			if !c.Internal {
				authored = append(authored, c.RuntimeID)
			}
		}
		for e := range world.Query().Each() {
			if !hasAny(world, e, authored) {
				continue
			}
			key, part, _ := PrefabPartOf(world, e)
			if !yield(Object{Prefab: key, Part: part, Entity: e}) {
				return
			}
		}
	}
}

// hasAny reports whether e has one of the component types ids.
func hasAny(world *ecs.World, e ecs.Entity, ids []ecs.ComponentID) bool {
	for _, id := range ids {
		if world.HasComp(e, id) {
			return true
		}
	}
	return false
}
