package tilemap

import (
	"encoding/json"

	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
)

// SpawnOptions configures [Spawn].
type SpawnOptions struct {
	// Pos is the world position of the map's top-left corner.
	Pos gfx.Vec2
	// BaseLayer is the render layer of the map's bottom drawable layer.
	BaseLayer int16
	// LayerFor, if set, decides for each tile and image layer of map m
	// whether to spawn it and on which render layer. drawIndex counts the
	// drawable layers bottom to top from 0; the default render layer is
	// BaseLayer + drawIndex.
	LayerFor func(m *Map, l *Layer, drawIndex int) (layer int16, spawn bool)
	// NoObjects loads a room without its Game Objects and their prefabs, for
	// an editor that spawns the objects itself. Read by game.Engine.LoadRoom;
	// [Spawn] ignores it.
	NoObjects bool
	// KeepCamera loads a room beside the current one: it spawns without
	// giving the camera its settings and bounds, and without a snap. Read by
	// game.Engine.LoadRoom; [Spawn] ignores it.
	KeepCamera bool
	// KeepEffects loads a room beside the current one: its own values of the
	// layer effects do not show until game.Engine.ApplyRoomEffects picks the
	// room. Read by game.Engine.LoadRoom; [Spawn] ignores it.
	KeepEffects bool
	// Gradual loads a room while the game goes on: reading its objects takes
	// at most game.Config.CommitBudget of a tick, so it takes more ticks. The
	// room still spawns whole, in one tick. game.Room.Hurry ends it. Read by
	// game.Engine.LoadRoom; [Spawn] ignores it.
	Gradual bool
	// Complete holds the room back until every asset it names is loaded or
	// has failed, so that it spawns with its pictures instead of ticks before
	// them. An asset of a component that also refers to an entity is only
	// found when the room spawns, and may still load then: game.Room.Done
	// tells. Read by game.Engine.LoadRoom; [Spawn] ignores it.
	Complete bool
	// BeforeSpawn, if set, runs each tick once the room could spawn, until it
	// returns true: then the room spawns at once. The layers of the world
	// before are still installed while it runs. world is the decoded document
	// of the room's world, read-only. The room may still fail to spawn
	// afterwards, on a layer or a collision category that does not fit. Read by
	// game.Engine.LoadRoom; [Spawn] ignores it.
	BeforeSpawn func(world *worldfile.File) bool
	// Fresh spawns every object of the room, also those that an earlier load
	// of the room gave away and that are still alive (game.Room.TakeObjects).
	// Read by game.Engine.LoadRoom; [Spawn] ignores it.
	Fresh bool
	// Saved, if set, returns what the objects of the room with the given id
	// were like when the room was last unloaded, by object id; the room
	// spawns them so. It is called once, when the world is loaded, and the
	// result is only read. Read by game.Engine.LoadRoom; [Spawn] ignores it.
	Saved func(room string) map[string]SavedObject
}

// SavedObject is what a room remembers of an object (SpawnOptions.Saved).
type SavedObject struct {
	// Gone is set for an object that was deleted and does not spawn: the ids
	// of the object and of the parts of its prefab. A reference of another
	// object to one of them is the zero entity.
	Gone []string `json:"gone,omitempty"`
	// Components are merged over those of the object's record, by key.
	Components map[string]json.RawMessage `json:"components,omitempty"`
}

// Spawn creates one entity per layer of map h, in draw order
// ([Layer.DataOnly] layers excepted), each with a gfx.Transform at opts.Pos
// and a [TileLayer]. A layer that is not visible spawns Hidden, and a tile
// layer draws in chunks unless its world layer turns that off ([Layer.Chunked]).
//
// The map must be Ready: Spawn returns an error, and creates nothing, for a
// map that is loading, failed, zero or stale. Deleting the entities is the
// caller's job (game.Engine.UnloadRoom does it for the rooms it loaded).
func Spawn(w *ecs.World, maps MapStore, h MapHandle, opts SpawnOptions) ([]ecs.Entity, error) {
	m, state := maps.Lookup(h)
	if state != asset.Ready {
		return nil, notReady(maps.Key(h), state, maps.Err(h))
	}
	return spawnMap(w, m, h, opts), nil
}

// spawnMap creates the layer entities of m.
func spawnMap(w *ecs.World, m *Map, h MapHandle, opts SpawnOptions) []ecs.Entity {
	var out []ecs.Entity
	drawIndex := 0
	for i := range m.Layers {
		l := &m.Layers[i]
		if l.DataOnly {
			continue
		}
		layer, spawn := opts.BaseLayer+int16(drawIndex), true
		if opts.LayerFor != nil {
			layer, spawn = opts.LayerFor(m, l, drawIndex)
		}
		drawIndex++
		if !spawn {
			continue
		}
		e := ecs.NewEntity2(w,
			gfx.Transform{Pos: opts.Pos},
			TileLayer{Map: h, Index: int32(i), Layer: layer, Hidden: !l.Visible, Tint: withOpacity(l.Tint, l.Opacity),
				Shader: l.Shader, Params: l.Params, Chunked: l.Chunked,
				follow: true, srcShader: l.Shader, srcParams: l.Params, srcChunked: l.Chunked})
		out = append(out, e)
	}
	return out
}

func notReady(key asset.Key, state asset.State, err error) error {
	if err != nil {
		return fmt.Errorf("tilemap: map %s failed: %w", key, err)
	}
	return fmt.Errorf("tilemap: map %q is not ready (%s)", key.String(), state)
}
