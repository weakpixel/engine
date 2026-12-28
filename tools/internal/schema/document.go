package schema

import "github.com/weakpixel/engine/runtime/god"

// prefabSchema builds the JSON Schema of a prefab file, a serialized GOD
// document with one object, from the project's components
// (doc/guide/god/game-object-definition.md#3-serialized-god).
//
// Every component key is a property of "components"; unknown keys are errors,
// as in god.Deserialize. The value shapes sit in if/else on "runtime/prefab", so a
// property's own shape is either the full component or its override. No
// component is required: an object is the set of components it has.
func prefabSchema(comps []god.ComponentSchema) map[string]any {
	entry, defs := objectEntry(comps)
	return map[string]any{
		"$schema": jsonSchemaURL, "title": "weakpixel prefab (*.prefab.json)",
		"description": "A serialized GOD document with exactly one object.",
		"type":        "object", "additionalProperties": false, "required": []string{"objects"},
		"properties": map[string]any{
			"name":    map[string]any{"type": "string", "description": "Label for editors; never used for lookups."},
			"layer":   map[string]any{"type": "string", "description": "The screen layer (screenLayers of game.json) all its objects are drawn on; their own Layer, 0 to 99, orders them within it."},
			"objects": map[string]any{"type": "array", "items": entry, "minItems": 1, "maxItems": 1},
		},
		"definitions": defs,
	}
}

// objectEntry returns the schema of one object of a GOD document and the
// component definitions it refers to (under "#/definitions/").
func objectEntry(comps []god.ComponentSchema) (entry, defs map[string]any) {
	defs = map[string]any{}
	names, full, patch := map[string]any{}, map[string]any{}, map[string]any{}
	for _, c := range comps {
		key := c.Key()
		defs["component."+key] = withDoc(toJSONSchema(c.Schema, false), c.Doc)
		defs["override."+key] = withDoc(toJSONSchema(c.Schema, true), c.Doc)
		names[key] = map[string]any{}
		full[key] = ref("component." + key)
		patch[key] = ref("override." + key)
	}

	rules := []any{
		map[string]any{
			"if":   map[string]any{"required": []string{"runtime/prefab"}},
			"then": map[string]any{"properties": map[string]any{"components": map[string]any{"properties": patch}}},
			"else": map[string]any{
				"required":   []string{"components"},
				"properties": map[string]any{"components": map[string]any{"properties": full}},
			},
		},
	}
	entry = map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"id":     map[string]any{"type": "string", "description": "Unique in the document; the target of entity references."},
			"runtime/prefab": map[string]any{"type": "string", "description": "Key of a prefab; the object is an instance and components holds overrides.", "x-asset": "runtime/prefab"},
			"components": map[string]any{
				"type": "object", "additionalProperties": false, "properties": names,
				"description": "Component values by component key.",
			},
		},
		"allOf": rules,
	}
	return entry, defs
}

func ref(name string) map[string]any { return map[string]any{"$ref": "#/definitions/" + name} }

// withDoc adds the Go doc comment of a component as its description unless
// the schema has one.
func withDoc(s map[string]any, doc string) map[string]any {
	if _, ok := s["description"]; !ok && doc != "" {
		s["description"] = doc
	}
	return s
}
