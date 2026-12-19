package schema

import (
	"maps"

	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// worldSchema builds the JSON Schema of a native world document
// (*.world.json, doc/guide/engine/worlds.md). Its objects are GOD objects
// with a "layer" field, so it needs the project's components like the level
// schema. Cross references (layer, tileset and room ids, tile counts, the
// sublayer range) are checked by worldfile.Validate, not here.
func worldSchema(comps []god.ComponentSchema) map[string]any {
	entry, defs := objectEntry(comps)
	object := maps.Clone(entry)
	props := maps.Clone(entry["properties"].(map[string]any))
	props["layer"] = strS("Id of the world layer the object draws in; its Sprite (or Text) Layer is a sublayer offset in that band. Required for an object that draws, unless it follows its parent's layer.")
	object["properties"] = props

	vec := objS("", []string{"x", "y"}, map[string]any{"x": numS(""), "y": numS("")})
	point := objS("", []string{"x", "y"}, map[string]any{"x": intS(""), "y": intS("")})
	params := map[string]any{"type": "array", "items": numS(""), "maxItems": 4, "description": "Up to four shader parameters."}
	tile := map[string]any{
		"description": "A tileset tile id, null for no tile, or {id, flip}.",
		"oneOf": []any{
			map[string]any{"type": "null"},
			map[string]any{"type": "integer", "minimum": 0},
			objS("", []string{"id"}, map[string]any{
				"id":   map[string]any{"type": "integer", "minimum": 0},
				"flip": map[string]any{"type": "array", "items": map[string]any{"enum": []any{"horizontal", "vertical", "diagonal"}}},
			}),
		},
	}
	mapLayer := objS("A tile or image layer of a room.", []string{"kind", "id"}, map[string]any{
		"kind":           map[string]any{"enum": []any{"tiles", "image"}},
		"id":             strS("Unique in the room."),
		"name":           strS("Label for editors."),
		"layer":          strS("Id of the world layer it draws in; without one the layer is data only (collision, markers)."),
		"sublayer":       map[string]any{"type": "integer", "minimum": 0, "maximum": worldfile.Sublayers - 1, "description": "Offset inside the layer's band."},
		"offset":         vec,
		"opacity":        map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		"parallax":       vec,
		"visible":        boolS("Default true."),
		"tint":           strS("#rrggbb or #rrggbbaa."),
		"shader":         xAsset(strS("A Kage shader drawn over the layer."), "shader"),
		"shaderParams":   params,
		"tileset":        strS("Id of a world tileset (tiles layers)."),
		"cellOrigin":     point,
		"width":          map[string]any{"type": "integer", "minimum": 0},
		"height":         map[string]any{"type": "integer", "minimum": 0},
		"tiles":          map[string]any{"type": "array", "items": tile, "description": "width*height cells, row by row."},
		"collisionLayer": strS("Collision layer name of the layer's solid tiles."),
		"image":          strS("The image of an image layer, root-relative."),
		"repeatX":        boolS(""),
		"repeatY":        boolS(""),
	})
	room := objS("A room: a part of the world loaded as one level.", []string{"id", "position", "size"}, map[string]any{
		"id":        strS("Unique in the world; the target of exits."),
		"name":      strS("Label for editors."),
		"position":  vec,
		"size":      vec,
		"mapLayers": map[string]any{"type": "array", "items": mapLayer},
		"objects":   map[string]any{"type": "array", "items": object},
	})
	blends := make([]any, 0, len(worldfile.BlendNames))
	for _, b := range worldfile.BlendNames {
		blends = append(blends, b)
	}
	layer := objS("A world layer: a band of render layers, in draw order.", []string{"id"}, map[string]any{
		"id":    strS("Unique in the world."),
		"name":  strS("Label for editors."),
		"ySort": boolS("Draw the band sorted by Y."),
		"effect": objS("Draw the band into its own image and composite it.", nil, map[string]any{
			"shader":      xAsset(strS("A Kage shader for the composite."), "shader"),
			"params":      params,
			"blend":       map[string]any{"enum": blends},
			"clear":       strS("#rrggbb or #rrggbbaa the image starts as."),
			"sampleBelow": boolS("The shader reads what is drawn below the band."),
		}),
	})
	return map[string]any{
		"$schema": jsonSchemaURL, "title": "weakpixel world (*.world.json)",
		"description": "A native world: layers, tilesets and rooms with their map layers and objects.",
		"type":        "object", "additionalProperties": false,
		"required": []string{"defaultRoom", "format", "layers", "rooms", "tileSize", "tilesets", "version"},
		"properties": map[string]any{
			"format":      map[string]any{"const": worldfile.Format},
			"version":     map[string]any{"const": worldfile.Version},
			"name":        strS("Label for editors."),
			"defaultRoom": strS("Id of the room a world opens with."),
			"tileSize":    point,
			"layers":      map[string]any{"type": "array", "items": layer, "maxItems": worldfile.MaxLayers},
			"tilesets": map[string]any{"type": "array", "items": objS("", []string{"id", "source"}, map[string]any{
				"id":     strS("Unique in the world; map layers name it."),
				"source": strS("A Tiled tileset (*.tsj), root-relative."),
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
