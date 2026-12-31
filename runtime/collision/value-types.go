package collision

import "github.com/weakpixel/engine/runtime/god"

// categoriesSchema is what the generator writes for a field of type
// [Categories].
const categoriesSchema = `{"type": "array", "format": "collision-categories", "items": {"type": "string"}}`

// Registered so that a component built from a GOD file has a field of type
// Categories too (see god.RegisterValueType).
func init() {
	god.RegisterValueType[Categories](god.MustParseSchema(categoriesSchema))
}
