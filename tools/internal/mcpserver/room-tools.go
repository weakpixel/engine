package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/worldmap/worldedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// roomArgs are the arguments of the room, map layer and tileset tools of a
// world; each tool uses some.
type roomArgs struct {
	Path   string `json:"path"`
	Expect string `json:"expect"`
	// Room is the room's id.
	Room string `json:"room"`
	// ID is the map layer or tileset; NewID the id a rename or duplicate
	// gives.
	ID    string `json:"id"`
	NewID string `json:"newId"`
	// Index is where add_map_layer inserts (default: last) and where
	// move_map_layer puts the layer.
	Index *int `json:"index"`
	// Name is the room's display name.
	Name string `json:"name"`
	// X and Y are the duplicate's position.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Layer is the new map layer of add_map_layer; Fields the members
	// set_map_layer changes (null removes one).
	Layer  json.RawMessage            `json:"layer"`
	Fields map[string]json.RawMessage `json:"fields"`
	// Source is a tileset's .tsj asset key.
	Source string `json:"source"`
}

func (t *tools) renameRoom(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.RenameRoom(data, a.Room, a.NewID)
	})
}

func (t *tools) deleteRoom(_ context.Context, a roomArgs) (any, error) {
	var dangling []worldedit.ExitRef
	out, err := t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		next, exits, err := worldedit.DeleteRoom(data, a.Room)
		dangling = exits
		return next, err
	})
	if err != nil {
		return nil, err
	}
	type exitRef struct {
		Room   string `json:"room"`
		Object string `json:"object"`
		Part   string `json:"part,omitempty"`
	}
	list := []exitRef{}
	for _, e := range dangling {
		list = append(list, exitRef{e.Room, e.Object, e.Part})
	}
	out["danglingExits"] = list
	return out, nil
}

func (t *tools) duplicateRoom(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.DuplicateRoom(data, a.Room, a.NewID, worldfile.Vec{X: a.X, Y: a.Y})
	})
}

func (t *tools) setRoomName(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.SetRoomName(data, a.Room, a.Name)
	})
}

func (t *tools) setDefaultRoom(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.SetDefaultRoom(data, a.Room)
	})
}

func (t *tools) addMapLayer(_ context.Context, a roomArgs) (any, error) {
	if len(a.Layer) == 0 {
		return nil, errors.New(`"layer" is required: the map layer {kind, id, layer?, tileset?, image?, ...}`)
	}
	var l worldfile.MapLayer
	if err := json.Unmarshal(a.Layer, &l); err != nil {
		return nil, fmt.Errorf("layer: %w", err)
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		index := -1
		if a.Index != nil {
			index = *a.Index
		} else if _, r, err := worldfile.DecodeRoom(data, a.Room); err == nil {
			index = len(r.MapLayers)
		}
		return worldedit.CreateMapLayer(data, a.Room, l, index)
	})
}

func (t *tools) deleteMapLayer(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.DeleteMapLayer(data, a.Room, a.ID)
	})
}

func (t *tools) renameMapLayer(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.RenameMapLayer(data, a.Room, a.ID, a.NewID)
	})
}

func (t *tools) moveMapLayer(_ context.Context, a roomArgs) (any, error) {
	if a.Index == nil {
		return nil, errors.New(`"index" is required: the new position in the room's map layers, 0 is the first`)
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.MoveMapLayer(data, a.Room, a.ID, *a.Index)
	})
}

func (t *tools) setMapLayer(_ context.Context, a roomArgs) (any, error) {
	if len(a.Fields) == 0 {
		return nil, errors.New(`"fields" is required: the map layer members to change, null removes one`)
	}
	for _, k := range []string{"id", "kind", "cellOrigin", "width", "height", "tiles"} {
		if _, ok := a.Fields[k]; ok {
			return nil, fmt.Errorf("fields: %q is not changed by set_map_layer (rename_map_layer renames it; the level editor paints the tiles)", k)
		}
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		_, r, err := worldfile.DecodeRoom(data, a.Room)
		if err != nil {
			return nil, err
		}
		var cur *worldfile.MapLayer
		for i := range r.MapLayers {
			if r.MapLayers[i].ID == a.ID {
				cur = &r.MapLayers[i]
			}
		}
		if cur == nil {
			return nil, fmt.Errorf("room %q has no map layer %q", a.Room, a.ID)
		}
		l, err := mergeMapLayer(*cur, a.Fields)
		if err != nil {
			return nil, err
		}
		return worldedit.SetMapLayer(data, a.Room, l)
	})
}

// mergeMapLayer returns cur with fields set (a null removes the member).
func mergeMapLayer(cur worldfile.MapLayer, fields map[string]json.RawMessage) (worldfile.MapLayer, error) {
	text, err := json.Marshal(cur)
	if err != nil {
		return cur, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(text, &m); err != nil {
		return cur, err
	}
	for k, v := range fields {
		if string(v) == "null" {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	if text, err = json.Marshal(m); err != nil {
		return cur, err
	}
	var l worldfile.MapLayer
	if err := json.Unmarshal(text, &l); err != nil {
		return cur, fmt.Errorf("fields: %w", err)
	}
	return l, nil
}

func (t *tools) addTileset(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.AddTileset(data, worldfile.Tileset{ID: a.ID, Source: a.Source})
	})
}

func (t *tools) removeTileset(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.RemoveTileset(data, a.ID)
	})
}

func (t *tools) renameTileset(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.RenameTileset(data, a.ID, a.NewID)
	})
}

// worldEditorArgs are set_world_editor's: each member left out keeps its
// value, null removes it.
type worldEditorArgs struct {
	Path         string                     `json:"path"`
	Expect       string                     `json:"expect"`
	WorldGrid    json.RawMessage            `json:"worldGrid"`
	DefaultLayer *string                    `json:"defaultLayer"`
	LayerGrids   map[string]json.RawMessage `json:"layerGrids"`
}

// gridArg decodes a grid argument; null is nil.
func gridArg(name string, raw json.RawMessage) (*worldfile.Grid, error) {
	if string(raw) == "null" {
		return nil, nil
	}
	var g worldfile.Grid
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &g, nil
}

func (t *tools) setWorldEditor(_ context.Context, a worldEditorArgs) (any, error) {
	if len(a.WorldGrid) == 0 && a.DefaultLayer == nil && len(a.LayerGrids) == 0 {
		return nil, errors.New(`give at least one of "worldGrid", "defaultLayer" and "layerGrids"`)
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		next := data
		if len(a.WorldGrid) > 0 {
			g, err := gridArg("worldGrid", a.WorldGrid)
			if err != nil {
				return nil, err
			}
			if next, err = worldedit.SetWorldGrid(next, g); err != nil {
				return nil, err
			}
		}
		if a.DefaultLayer != nil {
			var err error
			if next, err = worldedit.SetDefaultLayer(next, *a.DefaultLayer); err != nil {
				return nil, err
			}
		}
		for layer, raw := range a.LayerGrids {
			g, err := gridArg("layerGrids."+layer, raw)
			if err != nil {
				return nil, err
			}
			if next, err = worldedit.SetLayerGrid(next, layer, g); err != nil {
				return nil, err
			}
		}
		return next, nil
	})
}

// roomProps are the properties every room tool has, plus extra.
func roomProps(extra map[string]*mcp.Schema) map[string]*mcp.Schema {
	props := map[string]*mcp.Schema{
		"path":   mcp.String("asset key of the world (e.g. forest/forest.world.json)"),
		"expect": mcp.String("sha from read_document; the edit is refused if the file changed since"),
	}
	for k, v := range extra {
		props[k] = v
	}
	return props
}

var (
	roomSchema     = mcp.String("the room's id")
	mapLayerSchema = mcp.String("the map layer's id in the room")
	tilesetSchema  = mcp.String("the tileset's id")
	gridSchema     = mcp.Any(`a snap grid {cellSize: {x, y}, origin?: {x, y}} in pixels, cell sides positive; null removes it`)
)

// roomTools are the tools that edit a world's rooms, map layers, tilesets
// and editor block. Each is worldmap/worldedit calls on the whole world, one
// change to the file.
func (t *tools) roomTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("rename_room", "Rename a world room",
			"Renames a room of a world and rewrites defaultRoom and the Target of every RoomExit of the world that goes to it (World empty). Exits from other worlds are not changed. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "newId": mcp.String("the new id")}), "path", "room", "newId"),
			editable, t.renameRoom),
		tool("delete_room", "Delete a world room",
			"Deletes a room of a world with its map layers and objects; the last room is not deleted. defaultRoom moves to the first room left when it named the room. "+
				"The answer's danglingExits lists the exits of other rooms that still go to it (they are left as they are). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema}), "path", "room"),
			destructive, t.deleteRoom),
		tool("duplicate_room", "Duplicate a world room",
			"Appends a copy of a room as newId at (x, y), its top-left corner in world pixels; its map layers, objects and their ids are copied as they are. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room": roomSchema, "newId": mcp.String("the copy's id"),
				"x": mcp.Number("the copy's left edge in world pixels"), "y": mcp.Number("the copy's top edge in world pixels"),
			}), "path", "room", "newId", "x", "y"),
			editable, t.duplicateRoom),
		tool("set_room_name", "Set a world room's display name",
			"Sets the display name of a room of a world; an empty name removes it. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "name": mcp.String("display name, empty removes it")}), "path", "room", "name"),
			editable, t.setRoomName),
		tool("set_default_room", "Set a world's default room",
			"Makes a room the world's defaultRoom, the room a game enters when it names none. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema}), "path", "room"),
			editable, t.setDefaultRoom),
		tool("add_map_layer", "Add a tile or image layer to a world room",
			"Adds a map layer to a room of a world at index (default: last). layer is the map layer as the world document writes it: "+
				`{"kind":"tiles","id":"ground","layer":"<draw layer>","tileset":"<tileset id>"} starts an empty tile layer that painting grows; `+
				`{"kind":"image","id":"sky","layer":"<draw layer>","image":"<png key>","repeatX":true} an image layer. Writes the world's file.`,
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room":  roomSchema,
				"layer": mcp.Any("the map layer: kind (tiles|image), id, and its other fields (worlds.md, Map layers)"),
				"index": mcp.Integer("position in the room's map layers, 0 is the first (default: last)", 0, 1000),
			}), "path", "room", "layer"),
			editable, t.addMapLayer),
		tool("delete_map_layer", "Delete a map layer of a world room",
			"Deletes a tile or image layer of a room of a world, with its tiles. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "id": mapLayerSchema}), "path", "room", "id"),
			destructive, t.deleteMapLayer),
		tool("rename_map_layer", "Rename a map layer of a world room",
			"Changes the id of a map layer of a room; map layer ids are per room. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "id": mapLayerSchema, "newId": mcp.String("the new id")}), "path", "room", "id", "newId"),
			editable, t.renameMapLayer),
		tool("move_map_layer", "Reorder a map layer of a world room",
			"Moves a map layer of a room to another position in the room's map layers (0 is the first). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room": roomSchema, "id": mapLayerSchema, "index": mcp.Integer("the new position, 0 is the first", 0, 1000),
			}), "path", "room", "id", "index"),
			editable, t.moveMapLayer),
		tool("set_map_layer", "Change a map layer of a world room",
			"Changes members of a map layer of a room: name, layer (the draw layer), sublayer, offset, opacity, parallax, visible, tint, shader, shaderParams, tileset, collisionLayer, image, repeatX, repeatY. "+
				"Members left out keep their value; null removes one. id, kind and the tile data are not changed here. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room": roomSchema, "id": mapLayerSchema,
				"fields": mcp.Any(`the members to change, e.g. {"opacity":0.5,"visible":null}`),
			}), "path", "room", "id", "fields"),
			editable, t.setMapLayer),
		tool("add_tileset", "Add a tileset to a world",
			"Adds a tileset to a world: id is the name tile layers use, source the asset key of a .tsj tileset. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema, "source": mcp.String("asset key of a .tsj tileset")}), "path", "id", "source"),
			editable, t.addTileset),
		tool("remove_tileset", "Remove a tileset from a world",
			"Removes a tileset of a world; refused while a tile layer uses it (the error names each room/layer). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema}), "path", "id"),
			destructive, t.removeTileset),
		tool("rename_tileset", "Rename a tileset of a world",
			"Changes the id of a tileset of a world and the tileset of every tile layer that uses it. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema, "newId": mcp.String("the new id")}), "path", "id", "newId"),
			editable, t.renameTileset),
		tool("set_world_editor", "Set a world's editor grids and default layer",
			"Sets the editor block of a world: worldGrid (the overview's grid for rooms), defaultLayer (the draw layer new objects go to) and layerGrids (a room view's snap grid per draw layer). "+
				"Members left out keep their value; null (or an empty defaultLayer) removes one. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"worldGrid":    gridSchema,
				"defaultLayer": mcp.String("a draw layer id, empty removes it"),
				"layerGrids":   mcp.Any(`grids by draw layer id, e.g. {"actors": {"cellSize": {"x": 8, "y": 8}}, "back": null}`),
			}), "path"),
			editable, t.setWorldEditor),
	}
}
