package schema

import (
	"maps"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/god"
)

// worldSchema builds the JSON Schema of a native world document
// (*.world.json, doc/guide/engine/worlds.md). Its objects are GOD objects
// with a "layer" field, so it needs the project's components like the prefab
// schema. Cross references (layer, tileset and room ids, layer kinds, tile
// counts) are checked by worldfile.Validate, not here.
func worldSchema(comps []god.ComponentSchema) map[string]any {
	entry, defs := objectEntry(comps)
	object := maps.Clone(entry)
	props := maps.Clone(entry["properties"].(map[string]any))
	props["layer"] = strS("Id of the objects layer the object draws in; its Sprite (or Text) Layer is a sublayer offset in that band. Required for an object that draws, unless it follows its parent's layer.")
	object["properties"] = props

	vec := objS("", []string{"x", "y"}, map[string]any{"x": numS(""), "y": numS("")})
	point := objS("", []string{"x", "y"}, map[string]any{"x": intS(""), "y": intS("")})
	amount := func(desc string, most float64) map[string]any {
		return map[string]any{"type": "number", "minimum": 0, "maximum": most, "description": desc}
	}
	glow := objS("The bright parts of the layer shine over what is around them; layers in front cover the glow.", nil, map[string]any{
		"threshold": amount("Brightness above which a pixel glows. Default 0.7.", 1),
		"strength":  amount("Scales the glow; 0 is none. Default 1.", worldfile.MaxGlowStrength),
		"radius":    amount("How far it reaches: 1 is about 8 pixels. Default 1.", worldfile.MaxGlowRadius),
	})
	params := map[string]any{"type": "array", "items": numS(""), "maxItems": 4, "description": "Up to four shader parameters."}
	tile := map[string]any{
		"description": "A tile id of the layer's first tileset, null for no tile, or {set?, id, flip?} for a tile of another of its tilesets or a flipped one.",
		"oneOf": []any{
			map[string]any{"type": "null"},
			map[string]any{"type": "integer", "minimum": 0},
			objS("", []string{"id"}, map[string]any{
				"set":  strS("Id of one of the layer's tilesets; absent is its first."),
				"id":   map[string]any{"type": "integer", "minimum": 0},
				"flip": map[string]any{"type": "array", "items": map[string]any{"enum": []any{"horizontal", "vertical", "diagonal"}}},
			}),
		},
	}
	custom := map[string]any{"type": "object", "additionalProperties": map[string]any{"type": []any{"string", "number", "boolean"}},
		"description": "Custom properties the game reads. A room inherits the world's, name by name."}
	camera := map[string]any{"type": "object", "description": "Camera settings of the room; a room's go over the world's field by field."}
	borders := map[string]any{"type": "string", "enum": []any{worldfile.BordersOpen, worldfile.BordersSlide, worldfile.BordersClosed},
		"description": "open: the hero walks across the room's edges into the open rooms beside it, without a transition. slide: the same, but the view stays in the room and slides to the next one. A room's goes over the world's; absent is closed."}
	blends := make([]any, 0, len(worldfile.BlendNames))
	for _, b := range worldfile.BlendNames {
		blends = append(blends, b)
	}
	oneWays := make([]any, 0, len(worldfile.OneWays))
	for _, side := range worldfile.OneWays {
		oneWays = append(oneWays, side)
	}
	content := objS("A room's content of a tile layer (cells) or an image layer (picture).", nil, map[string]any{
		"cellOrigin": point,
		"width":      map[string]any{"type": "integer", "minimum": 0},
		"height":     map[string]any{"type": "integer", "minimum": 0},
		"tiles":      map[string]any{"type": "array", "items": tile, "description": "width*height cells, row by row."},
		"image":      xAsset(strS("The room's picture of an image layer, root-relative; absent shows the layer's."), "sprite"),
	})
	room := objS("A room: a part of the world that a game loads as one.", []string{"id", "position", "size"}, map[string]any{
		"id":       strS("Unique in the world; the target of exits."),
		"name":     strS("Label for editors."),
		"position": vec,
		"size":     vec,
		"camera":   camera,
		"borders":  borders,
		"props":    custom,
		"layers": map[string]any{"type": "object", "additionalProperties": content,
			"description": "The room's content of the world's tile and image layers, by layer id; a layer without an entry is empty."},
		"effects": map[string]any{"type": "object",
			"additionalProperties": objS("The room's own effect of a layer, over the world's; an absent field is the world's.", nil, map[string]any{
				"off":         map[string]any{"type": "boolean", "description": "No effect in this room; without other fields."},
				"shader":      xAsset(strS("Kage shader, root-relative; empty for none. Without params beside it they are zero."), "shader"),
				"params":      params,
				"blend":       map[string]any{"type": "string", "enum": blends},
				"clear":       strS("#rrggbb or #rrggbbaa the layer's image starts as."),
				"sampleBelow": map[string]any{"type": "boolean"},
				"glow":        glow,
			}),
			"description": "The room's own effects of the world's layers, by layer id; the world need not give the layer an effect."},
		"objects": map[string]any{"type": "array", "items": object},
	})
	kinds := make([]any, 0, len(worldfile.Kinds))
	for _, k := range worldfile.Kinds {
		kinds = append(kinds, k)
	}
	layer := objS("A world layer, defined once for every room: its kind and settings, and a band of render layers, in draw order.", []string{"id", "kind"}, map[string]any{
		"id":     strS("Unique in the world."),
		"kind":   map[string]any{"enum": kinds, "description": "tiles: cells of its tilesets; image: a picture; objects: the objects whose layer names it."},
		"name":   strS("Label for editors."),
		"props":  custom,
		"ySort":  boolS("Objects layers: draw the band sorted by Y."),
		"screen": boolS("Objects layers: what is placed on it is fixed to the screen and ignores the camera, such as a status display or a menu; positions in a room are screen positions."),
		"effect": objS("Draw the band into its own image and composite it.", nil, map[string]any{
			"shader":      xAsset(strS("A Kage shader for the composite."), "shader"),
			"params":      params,
			"blend":       map[string]any{"enum": blends},
			"clear":       strS("#rrggbb or #rrggbbaa the image starts as."),
			"sampleBelow": boolS("The shader reads what is drawn below the band."),
			"glow":        glow,
		}),
		"offset":            vec,
		"opacity":           map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		"parallax":          vec,
		"visible":           boolS("Default true."),
		"tint":              strS("#rrggbb or #rrggbbaa."),
		"shader":            xAsset(strS("A Kage shader drawn over the layer."), "shader"),
		"shaderParams":      params,
		"tilesets":          map[string]any{"type": "array", "items": strS(""), "minItems": 1, "description": "Tile layers: ids of world tilesets its cells use; the first is a cell's default."},
		"collisionCategory": strS("Tile layers: collision category name of the layer's solid tiles."),
		"effectFrom":        strS("The lowest layer that the effect covers: it, this layer and all between them are drawn as one picture. A covered layer has no effect of its own. Absent: this layer alone."),
		"oneWay":            map[string]any{"type": "string", "enum": oneWays, "description": "Tile layers with a collisionCategory: the only side the solid tiles block from; up is a platform one jumps through from below. Absent: every side."},
		"chunked":           boolS("Tile layers: draw in pre-rendered chunks. Default true; false draws tile by tile, for a shader that works on each tile by itself."),
		"dataOnly":          boolS("Tile layers: in each room's map (queries, collision) but never drawn."),
		"image":             xAsset(strS("Image layers: the picture of rooms that set none, root-relative."), "sprite"),
		"repeatX":           boolS(""),
		"repeatY":           boolS(""),
		"scroll":            vec,
	})
	return map[string]any{
		"$schema": jsonSchemaURL, "title": "weakpixel world (*.world.json)",
		"description": "A native world: its layers, tilesets and rooms, which fill the layers with cells, pictures and objects.",
		"type":        "object", "additionalProperties": false,
		"required": []string{"defaultRoom", "format", "layers", "rooms", "tileSize", "tilesets", "version"},
		"properties": map[string]any{
			"format":      map[string]any{"const": worldfile.Format},
			"version":     map[string]any{"const": worldfile.Version},
			"name":        strS("Label for editors."),
			"defaultRoom": strS("Id of the room a world opens with."),
			"tileSize":    point,
			"camera":      camera,
			"borders":     borders,
			"script":      strS("The script library that builds what is in the world, by its folder: <package>/lib/<name>. Its Enter(from, spawn) runs when the world is entered, its Leave(to) when it is left."),
			"props":       custom,
			"layers":      map[string]any{"type": "array", "items": layer, "maxItems": worldfile.MaxLayers},
			"tilesets": map[string]any{"type": "array", "items": objS("", []string{"id", "source"}, map[string]any{
				"id":     strS("Unique in the world; tile layers name it."),
				"source": strS("A Tiled tileset (*.tsj or *.tsx), root-relative."),
			})},
			"editor": map[string]any{"type": "object", "description": "Editor state; the engine ignores it."},
			"rooms":  map[string]any{"type": "array", "items": room},
		},
		"definitions": defs,
	}
}

func objS(desc string, required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "additionalProperties": false, "properties": props}
	if desc != "" {
		s["description"] = desc
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strS(desc string) map[string]any  { return withDesc("string", desc) }
func boolS(desc string) map[string]any { return withDesc("boolean", desc) }
func numS(desc string) map[string]any  { return withDesc("number", desc) }
func intS(desc string) map[string]any  { return withDesc("integer", desc) }

func withDesc(typ, desc string) map[string]any {
	s := map[string]any{"type": typ}
	if desc != "" {
		s["description"] = desc
	}
	return s
}

// xAsset marks a string as an asset key of a registered asset kind
// (assetkind), as GOD component fields are, so editors offer a picker.
func xAsset(s map[string]any, kind string) map[string]any {
	s["x-asset"] = kind
	return s
}
