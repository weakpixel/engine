package gfx

import "github.com/weakpixel/engine/runtime/god"

// The schemas the generator writes for the value types of this package. A
// component that an editor builds from its GOD schema
// (god.SchemaComponentType) gets these Go types for such properties, so
// tweens and scripts treat its fields like those of the engine's
// components.
const (
	vec2Schema  = `{"type":"object","properties":{"X":{"type":"number","format":"float"},"Y":{"type":"number","format":"float"}},"x-order":["X","Y"]}`
	rectSchema  = `{"type":"object","properties":{"Max":` + vec2Schema + `,"Min":` + vec2Schema + `},"x-order":["Min","Max"]}`
	colorSchema = `{"type":"string","format":"color"}`
)

func init() {
	god.RegisterValueType[Vec2](god.MustParseSchema(vec2Schema))
	god.RegisterValueType[Rect](god.MustParseSchema(rectSchema))
	god.RegisterValueType[Color](god.MustParseSchema(colorSchema))
}
