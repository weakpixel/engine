package worldmap

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tilemap"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// RoomCollision is the collision grids of one spawned room in the World's
// collision.Space. Remove them with [RoomCollision.Remove] when the room
// unloads.
type RoomCollision struct {
	space *collision.Space
	grids []*tilemap.CollisionGrid
}

// AddCollision builds a collision grid for every tile layer of room that
// names a collisionLayer, placed at pos (the room's position, which may be
// negative), and adds it to collision.SpaceOf(w) with that layer. m is the
// room's Ready map, whose Layers[i] is room.MapLayers[i].
//
// A room without such layers returns nil and leaves the World alone, so a
// game without collision never gets a Space. Collision layer names resolve
// through collision.LayerNamed (register them with collision.NameLayers
// first); every unknown name is an error naming its JSON path, and then no
// grid is added. Cost: O(cells) per grid, like tilemap.NewCollisionGrid.
//
// It lives here, not in game, because game never imports collision: the
// collision package stays opt-in.
func AddCollision(w *ecs.World, m *tilemap.Map, room *worldfile.Room, pos gfx.Vec2) (*RoomCollision, error) {
	type pending struct {
		layer *tilemap.Layer
		mask  collision.Layers
	}
	var todo []pending
	var errs []error
	for i := range room.MapLayers {
		src := &room.MapLayers[i]
		if src.CollisionLayer == "" {
			continue
		}
		mask, ok := collision.LayerNamed(src.CollisionLayer)
		if !ok {
			errs = append(errs, fmt.Errorf("rooms[%s].mapLayers[%s].collisionLayer: unknown collision layer %q (register it with collision.NameLayers)",
				room.ID, src.ID, src.CollisionLayer))
			continue
		}
		todo = append(todo, pending{layer: &m.Layers[i], mask: mask})
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if len(todo) == 0 {
		return nil, nil
	}
	rc := &RoomCollision{space: collision.SpaceOf(w)}
	for _, p := range todo {
		g := tilemap.NewCollisionGridAt(pos, m, p.layer)
		rc.space.AddTiles(g, collision.TileOptions{Layer: p.mask})
		rc.grids = append(rc.grids, g)
	}
	return rc, nil
}

// Grids returns the room's grids, in map-layer order. The slice is the
// RoomCollision's own; do not modify it.
func (rc *RoomCollision) Grids() []*tilemap.CollisionGrid {
	if rc == nil {
		return nil
	}
	return rc.grids
}

// Remove takes the room's grids out of the Space. A nil RoomCollision and a
// second call do nothing.
func (rc *RoomCollision) Remove() {
	if rc == nil {
		return
	}
	for _, g := range rc.grids {
		rc.space.RemoveTiles(g)
	}
	rc.grids = nil
}
