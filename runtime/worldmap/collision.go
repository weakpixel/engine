package worldmap

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// RoomCollision is the collision grids of one spawned room in the World's
// collision.Space. Remove them with [RoomCollision.Remove] when the room
// unloads.
type RoomCollision struct {
	space *collision.Space
	grids []*tilemap.CollisionGrid
}

// oneWays are the sides of worldfile.OneWays; "" is every side.
var oneWays = map[string]collision.OneWay{
	"":      collision.OneWayNone,
	"up":    collision.OneWayUp,
	"down":  collision.OneWayDown,
	"left":  collision.OneWayLeft,
	"right": collision.OneWayRight,
}

// AddCollision builds a collision grid for every tile layer of the world f
// that names a collisionLayer, from a room's Ready map m, placed at pos (the
// room's position, which may be negative), and adds it to
// collision.SpaceOf(w) with that layer and its oneWay. m.Layers[i] is the room's content of
// f.MapLayers()[i].
//
// A world without such layers returns nil and leaves the World alone, so a
// game without collision never gets a Space. Collision layer names resolve
// through collision.LayerNamed (register them with collision.NameLayers
// first); every unknown name is an error naming its JSON path, and then no
// grid is added. Cost: O(cells) per grid, like tilemap.NewCollisionGrid.
//
// It lives here, not in game, because game never imports collision: the
// collision package stays opt-in.
func AddCollision(w *ecs.World, m *tilemap.Map, f *worldfile.File, pos gfx.Vec2) (*RoomCollision, error) {
	type pending struct {
		layer *tilemap.Layer
		opts  collision.TileOptions
	}
	var todo []pending
	var errs []error
	for i, src := range f.MapLayers() {
		if src.CollisionLayer == "" {
			continue
		}
		mask, ok := collision.LayerNamed(src.CollisionLayer)
		if !ok {
			errs = append(errs, fmt.Errorf("layers[%s].collisionLayer: unknown collision layer %q (register it with collision.NameLayers)",
				src.ID, src.CollisionLayer))
			continue
		}
		todo = append(todo, pending{layer: &m.Layers[i], opts: collision.TileOptions{Layer: mask, OneWay: oneWays[src.OneWay]}})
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
		rc.space.AddTiles(g, p.opts)
		rc.grids = append(rc.grids, g)
	}
	return rc, nil
}

// Grids returns the room's grids, in layer order. The slice is the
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
