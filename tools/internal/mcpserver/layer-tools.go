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

// worldLayerArgs are the arguments of the world layer tools; each tool uses some.
type worldLayerArgs struct {
	Path   string `json:"path"`
	Expect string `json:"expect"`
	// ID is the layer; NewID the id rename_world_layer gives it, or that of
	// the copy duplicate_world_layer makes.
	ID    string `json:"id"`
	NewID string `json:"newId"`
	// Content also copies what the rooms have on the layer.
	Content bool `json:"content"`
	// Index is the position in the world's layers: where add_world_layer
	// inserts (default: the front), where move_world_layer puts the layer.
	Index *int    `json:"index"`
	Kind  string  `json:"kind"`
	Name  *string `json:"name"`
	YSort *bool   `json:"ySort"`
	// Effect is the layer's group effect; null removes it, absent keeps it.
	Effect json.RawMessage `json:"effect"`
	// Fields are the layer's other members (tilesets, image, opacity, ...);
	// null removes one, absent keeps it.
	Fields map[string]json.RawMessage `json:"fields"`
}

// layerOf is the layer a set or add call describes, starting from cur.
func (a worldLayerArgs) layerOf(cur worldfile.Layer) (worldfile.Layer, error) {
	for _, k := range []string{"id", "kind"} {
		if _, ok := a.Fields[k]; ok {
			return cur, fmt.Errorf("fields: %q is not set here (rename_world_layer renames; a kind never changes)", k)
		}
	}
	if _, ok := a.Fields["props"]; ok {
		return cur, errors.New(`fields: "props" is not set here (set_world_property sets custom properties)`)
	}
	l, err := mergeLayer(cur, a.Fields)
	if err != nil {
		return cur, err
	}
	if a.Name != nil {
		l.Name = *a.Name
	}
	if a.YSort != nil {
		l.YSort = *a.YSort
	}
	switch {
	case len(a.Effect) == 0:
	case string(a.Effect) == "null":
		l.Effect = nil
	default:
		var fx worldfile.Effect
		if err := json.Unmarshal(a.Effect, &fx); err != nil {
			return l, fmt.Errorf("effect: %w", err)
		}
		l.Effect = &fx
	}
	return l, nil
}

func (t *tools) addWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		l, err := a.layerOf(worldfile.Layer{ID: a.ID, Kind: a.Kind})
		if err != nil {
			return nil, err
		}
		index := -1
		if a.Index != nil {
			index = *a.Index
		} else if f, err := worldfile.Decode(data); err == nil {
			index = len(f.Layers)
		}
		return worldedit.CreateLayer(data, l, index)
	})
}

func (t *tools) deleteWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	var removed worldedit.Removed
	out, err := t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		next, r, err := worldedit.DeleteLayer(data, a.ID)
		removed = r
		return next, err
	})
	if err != nil {
		return nil, err
	}
	type roomRemoved struct {
		Room    string   `json:"room"`
		Objects []string `json:"objects"`
		Content bool     `json:"content"`
		Effect  bool     `json:"effect"`
	}
	list := []roomRemoved{}
	for _, r := range removed.Rooms {
		list = append(list, roomRemoved{r.Room, nonNil(r.Objects), r.Content, r.Effect})
	}
	out["removed"] = list
	return out, nil
}

func (t *tools) renameWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.RenameLayer(data, a.ID, a.NewID)
	})
}

func (t *tools) duplicateWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.DuplicateLayer(data, a.ID, a.NewID, a.Content)
	})
}

func (t *tools) moveWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	if a.Index == nil {
		return nil, errors.New(`"index" is required: the new position in the world's layers, 0 is the back`)
	}
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		return worldedit.MoveLayer(data, a.ID, *a.Index)
	})
}

func (t *tools) setWorldLayer(_ context.Context, a worldLayerArgs) (any, error) {
	return t.editWorld(a.Path, a.Expect, func(data []byte) ([]byte, error) {
		f, err := worldfile.Decode(data)
		if err != nil {
			return nil, err
		}
		i, ok := f.LayerIndex(a.ID)
		if !ok {
			return nil, fmt.Errorf("the world has no layer %q", a.ID)
		}
		l, err := a.layerOf(f.Layers[i])
		if err != nil {
			return nil, err
		}
		return worldedit.SetLayer(data, l)
	})
}

// layerProps are the properties every layer tool has, plus extra.
func layerProps(extra map[string]*mcp.Schema) map[string]*mcp.Schema {
	props := map[string]*mcp.Schema{
		"path":   mcp.String("asset key of the world (e.g. forest/forest.world.json)"),
		"id":     mcp.String("the layer's id"),
		"expect": mcp.String("sha from read_document; the edit is refused if the file changed since"),
	}
	for k, v := range extra {
		props[k] = v
	}
	return props
}

// mergeLayer returns cur with fields set (a null removes the member).
func mergeLayer(cur worldfile.Layer, fields map[string]json.RawMessage) (worldfile.Layer, error) {
	if len(fields) == 0 {
		return cur, nil
	}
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
	var l worldfile.Layer
	if err := json.Unmarshal(text, &l); err != nil {
		return cur, fmt.Errorf("fields: %w", err)
	}
	return l, nil
}

const layerFields = `the layer's other members by kind: tiles {tilesets: [tileset ids, first is a cell's default], collisionCategory, oneWay: up|down|left|right (blocks from that side only), dataOnly, chunked: false draws tile by tile instead of in pre-rendered chunks}, ` +
	`objects {screen: true fixes what is on the layer to the screen, for a status display or a menu; its positions are screen pixels}, ` +
	`image {image: png key shown in rooms that set none, repeatX, repeatY, scroll: {x, y} in pixels per second, repeats on that axis}, tiles and image {offset, opacity, parallax, visible, tint, shader, shaderParams}, any kind {effectFrom: the lowest layer id that the effect covers together with this one and all between; they have no effect of their own}`

var effectSchema = mcp.Any(`the layer's group effect {shader?, params?: [4 numbers], blend?: normal|additive|multiply|screen|subtract|lighten|erase, clear?: "#rrggbb[aa]", sampleBelow?, glow?: {threshold: 0..1 brightness that glows, strength, radius} for lights and neon}; null removes it, absent keeps it`)

// layerTools are the tools that edit a world's draw layers. Each is one
// worldmap/worldedit call on the whole world, one change to the file.
func (t *tools) layerTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("add_world_layer", "Add a layer to a world",
			"Adds a layer of a kind to a world (*.world.json) at index (default: the front): tiles (cells of its tilesets, painted per room), image (a picture per room) or objects (the objects whose layer names it). "+
				"Every room has every layer; the new one is empty in each. A tile layer needs fields.tilesets. A world has at most 100 layers. Writes the world's file.",
			mcp.Object(layerProps(map[string]*mcp.Schema{
				"kind":   mcp.Enum("tiles, image or objects; it never changes", worldfile.Kinds...),
				"index":  mcp.Integer("position in the layers, 0 is the back (default: the front)", 0, worldfile.MaxLayers),
				"name":   mcp.String("display name"),
				"ySort":  mcp.Boolean("objects layers: sort the layer's sprites by Y"),
				"effect": effectSchema,
				"fields": mcp.Any(layerFields),
			}), "path", "id", "kind"),
			editable, t.addWorldLayer),
		tool("delete_world_layer", "Delete a world layer and its content",
			"Deletes a layer of a world and its content in every room: the cells or picture of a tile or image layer; the objects of an objects layer, with every object attached to a removed object through its Parent. "+
				"Also removes the layer's editor.defaultLayer and editor.layerGrids entries. The answer's removed lists what went per room. Writes the world's file.",
			mcp.Object(layerProps(nil), "path", "id"),
			destructive, t.deleteWorldLayer),
		tool("rename_world_layer", "Rename a world layer",
			"Renames a layer of a world and rewrites every reference to it: the layer of objects and the rooms' content of it, editor.defaultLayer and editor.layerGrids. Writes the world's file.",
			mcp.Object(layerProps(map[string]*mcp.Schema{
				"newId": mcp.String("the new id"),
			}), "path", "id", "newId"),
			editable, t.renameWorldLayer),
		tool("duplicate_world_layer", "Duplicate a world layer",
			"Copies a layer of a world with its settings, directly in front of the original; the copy has no display name. With content, the rooms' cells or picture and own effect values of the layer are copied too. "+
				"Objects are never copied: the copy of an objects layer is empty. Writes the world's file.",
			mcp.Object(layerProps(map[string]*mcp.Schema{
				"newId":   mcp.String("the id of the copy"),
				"content": mcp.Boolean("also copy the rooms' cells or picture and own effect values (default false)"),
			}), "path", "id", "newId"),
			editable, t.duplicateWorldLayer),
		tool("move_world_layer", "Reorder a world layer",
			"Moves a layer of a world to another position in the layers (0 is the back). The layers between shift one band, so what they draw changes order; rooms are not touched. Writes the world's file.",
			mcp.Object(layerProps(map[string]*mcp.Schema{
				"index": mcp.Integer("the new position, 0 is the back", 0, worldfile.MaxLayers),
			}), "path", "id", "index"),
			editable, t.moveWorldLayer),
		tool("set_world_layer", "Change a world layer's settings",
			"Changes the settings of a layer of a world for every room: name, ySort, effect and the members in fields; the arguments left out keep their value. "+
				"An empty name, false ySort or null removes the field. The kind never changes. A tile layer's tilesets may grow and be reordered (cells keep their tiles); a tileset its cells use is not removed. Writes the world's file.",
			mcp.Object(layerProps(map[string]*mcp.Schema{
				"name":   mcp.String("display name, empty removes it"),
				"ySort":  mcp.Boolean("objects layers: sort the layer's sprites by Y"),
				"effect": effectSchema,
				"fields": mcp.Any(layerFields + `; e.g. {"opacity":0.5,"visible":null}`),
			}), "path", "id"),
			editable, t.setWorldLayer),
	}
}
