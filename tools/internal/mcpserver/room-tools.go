package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/worldedit"
	"github.com/weakpixel/engine/tools/internal/mcp"
)

// roomArgs are the arguments of the room, room content and tileset tools of
// a world; each tool uses some.
type roomArgs struct {
	Path   string `json:"path"`
	Expect string `json:"expect"`
	// Room is the room's id.
	Room string `json:"room"`
	// ID is the tileset; NewID the id a rename or duplicate gives.
	ID    string `json:"id"`
	NewID string `json:"newId"`
	// Name is the room's display name.
	Name string `json:"name"`
	// Borders is what set_borders sets.
	Borders string `json:"borders"`
	// Script is what set_world_script sets.
	Script string `json:"script"`
	// X and Y are the duplicate's position.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Layer is a world layer id and Image the picture set_room_image sets.
	Layer string `json:"layer"`
	Image string `json:"image"`
	// Effect is what set_room_effect sets, nil to remove it.
	Effect *worldfile.RoomEffect `json:"effect"`
	// Source is a tileset's .tsj or .tsx asset key.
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

// setBorders sets the borders of a room, or of the world without one.
func (t *tools) setBorders(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		if a.Room == "" {
			return worldedit.SetWorldBorders(data, a.Borders)
		}
		return worldedit.SetRoomBorders(data, a.Room, a.Borders)
	})
}

func (t *tools) setWorldScript(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.SetWorldScript(data, a.Script)
	})
}

func (t *tools) setRoomImage(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.SetRoomImage(data, a.Room, a.Layer, a.Image)
	})
}

func (t *tools) setRoomEffect(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.SetRoomEffect(data, a.Room, a.Layer, a.Effect)
	})
}

func (t *tools) clearRoomLayer(_ context.Context, a roomArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.ClearRoomLayer(data, a.Room, a.Layer)
	})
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
	roomSchema    = mcp.String("the room's id")
	tilesetSchema = mcp.String("the tileset's id")
	gridSchema    = mcp.Any(`a snap grid {cellSize: {x, y}, origin?: {x, y}} in pixels, cell sides positive; null removes it`)
)

// roomTools are the tools that edit a world's rooms, their content of the
// world's layers, tilesets and editor block. Each is worldmap/worldedit calls on the whole world, one
// change to the file.
func (t *tools) roomTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("rename_room", "Rename a world room",
			"Renames a room of a world and rewrites defaultRoom and the Target of every RoomExit of the world that goes to it (World empty). Exits from other worlds are not changed. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "newId": mcp.String("the new id")}), "path", "room", "newId"),
			editable, t.renameRoom),
		tool("delete_room", "Delete a world room",
			"Deletes a room of a world with its content and objects; the last room is not deleted. defaultRoom moves to the first room left when it named the room. "+
				"The answer's danglingExits lists the exits of other rooms that still go to it (they are left as they are). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema}), "path", "room"),
			destructive, t.deleteRoom),
		tool("duplicate_room", "Duplicate a world room",
			"Appends a copy of a room as newId at (x, y), its top-left corner in world pixels (whole tiles in a world with a tile layer); its content, objects and their ids are copied as they are. Writes the world's file.",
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
		tool("set_borders", "Set whether a world's rooms connect",
			"Sets the borders of a world, the default of its rooms, or of one room: with \"open\" the hero walks across an edge that two open rooms share, without an exit or a transition; \"slide\" is the same, but the view stays inside the room and slides to the next one while the game holds; \"closed\" is the default. An empty value removes the setting (the room then inherits the world's). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room":    mcp.String("the room's id; leave out for the world's default"),
				"borders": mcp.Enum("open, slide or closed, empty removes the setting", "open", "slide", "closed", ""),
			}), "path", "borders"),
			editable, t.setBorders),
		tool("set_world_script", "Set the script of a world",
			"Sets the script library that builds what is in a world: the engine calls its Enter(from, spawn) when the game enters the world, to spawn the player, a status display and so on, and its Leave(to) before everything of the world is deleted, to save data in variables of a library. A world without one places its hero in its default room. An empty value removes it. Create the library's .gs file yourself. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"script": mcp.String("the library's folder, <package>/lib/<name>, such as caves/lib/setup; empty removes it"),
			}), "path", "script"),
			editable, t.setWorldScript),
		tool("set_room_image", "Set a world room's picture of an image layer",
			"Sets the picture (a png asset key) an image layer of the world shows in one room; an empty image removes the room's picture, so the layer's own shows. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room": roomSchema, "layer": mcp.String("the image layer's id"), "image": mcp.String("png asset key, empty for the layer's own"),
			}), "path", "room", "layer", "image"),
			editable, t.setRoomImage),
		tool("set_room_effect", "Set a world room's own effect of a layer",
			"Sets the effect a layer of the world has in one room, while the room is the active one. The fields are those of the layer's effect: shader, params (four numbers, all replaced), blend, clear (\"#rrggbb\" or \"#rrggbbaa\", the color the layer starts as, such as the ambient light of a light map), sampleBelow and glow ({threshold, strength, radius}, strength 0 for none); {\"off\": true} shows no effect in the room. "+
				"It replaces the room's whole entry: what is left out is the world's, except params beside a shader, which are zero then. The layer needs no effect in the world. null removes the entry. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"room": roomSchema, "layer": mcp.String("the layer's id"),
				"effect": mcp.Any(`{"shader"?: "fx/fog.kage", "params"?: [0, 0, 0, 0], "blend"?: "normal", "clear"?: "#101030", "sampleBelow"?: true}, {"off": true}, or null`),
			}), "path", "room", "layer", "effect"),
			editable, t.setRoomEffect),
		tool("clear_room_layer", "Clear a world room's tiles or picture of a layer",
			"Removes a room's content of a tile or image layer of the world: its painted cells, or its picture. Other rooms keep theirs. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"room": roomSchema, "layer": mcp.String("the tile or image layer's id")}), "path", "room", "layer"),
			destructive, t.clearRoomLayer),
		tool("add_tileset", "Add a tileset to a world",
			"Adds a tileset to a world: id is the name tile layers use, source the asset key of a .tsj or .tsx tileset. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema, "source": mcp.String("asset key of a .tsj or .tsx tileset")}), "path", "id", "source"),
			editable, t.addTileset),
		tool("remove_tileset", "Remove a tileset from a world",
			"Removes a tileset of a world; refused while a tile layer lists it (the error names each layer). Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema}), "path", "id"),
			destructive, t.removeTileset),
		tool("rename_tileset", "Rename a tileset of a world",
			"Changes the id of a tileset of a world, in every tile layer that lists it and every cell that names it. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{"id": tilesetSchema, "newId": mcp.String("the new id")}), "path", "id", "newId"),
			editable, t.renameTileset),
		tool("set_world_editor", "Set a world's editor grids and default layer",
			"Sets the editor block of a world: worldGrid (the overview's grid for rooms), defaultLayer (the objects layer new objects go to) and layerGrids (a room view's snap grid per layer). "+
				"Members left out keep their value; null (or an empty defaultLayer) removes one. Writes the world's file.",
			mcp.Object(roomProps(map[string]*mcp.Schema{
				"worldGrid":    gridSchema,
				"defaultLayer": mcp.String("an objects layer id, empty removes it"),
				"layerGrids":   mcp.Any(`grids by layer id, e.g. {"actors": {"cellSize": {"x": 8, "y": 8}}, "back": null}`),
			}), "path"),
			editable, t.setWorldEditor),
	}
}
