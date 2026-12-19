package schema

import "github.com/weakpixel/engine/god"

// documentSchema builds the JSON Schema of a serialized GOD document (a
// level, or with prefab set a prefab file) from the project's components
// (doc/guide/god/game-object-definition.md#3-serialized-god).
//
// Every component key is a property of "components"; unknown keys are errors,
// as in god.Deserialize. The value shapes sit in if/else on "prefab", so a
// property's own shape is either the full component or its override. No
// component is required: an object is the set of components it has.
func documentSchema(prefab bool, comps []god.ComponentSchema) map[string]any {
	entry, defs := objectEntry(comps)
	objectsS := map[string]any{"type": "array", "items": entry}
	title, desc := "weakpixel level (*.level.json)", "A serialized GOD document: the objects of a level."
	if prefab {
		objectsS["minItems"], objectsS["maxItems"] = 1, 1
		title, desc = "weakpixel prefab (*.prefab.json)", "A serialized GOD document with exactly one object."
	}
	return map[string]any{
		"$schema": jsonSchemaURL, "title": title, "description": desc,
		"type": "object", "additionalProperties": false, "required": []string{"objects"},
		"properties": map[string]any{
			"name":    map[string]any{"type": "string", "description": "Label for editors; never used for lookups."},
			"objects": objectsS,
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
			"if":   map[string]any{"required": []string{"prefab"}},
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
			"prefab": map[string]any{"type": "string", "description": "Key of a prefab; the object is an instance and components holds overrides.", "x-asset": "prefab"},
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
