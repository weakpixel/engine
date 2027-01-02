package god

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
)

// valueTypes maps the shape of a value type's schema (see valueShape) to the
// Go type registered for it with RegisterValueType.
var valueTypes = struct {
	sync.RWMutex
	byShape map[string]reflect.Type
}{byShape: map[string]reflect.Type{}}

// RegisterValueType records that values of schema s are values of the Go
// type T, so that [SchemaType] gives a property of that schema the type T
// instead of a struct of its own. Engine packages register their value
// types (gfx.Vec2, gfx.Color) from init with the schema the generator
// writes for them, so a component built from a GOD file has fields that
// tweens and scripts accept as they accept the engine's own.
//
// Two schemas match when they are equal after dropping what does not
// change the wire shape: descriptions, defaults, editor hints, x-order and
// x-runtime, and the top-level nullable (a nullable property becomes *T).
// Registering the same T for the same shape again is a no-op.
//
// It panics with "god: value type <T>: nil schema" for a nil s and with
// "god: value type <T>: schema already registered for <U>" when another
// type took the shape. It is safe for concurrent use.
func RegisterValueType[T any](s *TypeSchema) {
	t := reflect.TypeFor[T]()
	if s == nil {
		panic(fmt.Sprintf("god: value type %s: nil schema", t))
	}
	shape := valueShape(s)
	valueTypes.Lock()
	defer valueTypes.Unlock()
	if prev, ok := valueTypes.byShape[shape]; ok && prev != t {
		panic(fmt.Sprintf("god: value type %s: schema already registered for %s", t, prev))
	}
	valueTypes.byShape[shape] = t
}

// valueTypeOf returns the registered value type of schema s, if any.
func valueTypeOf(s *TypeSchema) (reflect.Type, bool) {
	shape := valueShape(s)
	valueTypes.RLock()
	defer valueTypes.RUnlock()
	t, ok := valueTypes.byShape[shape]
	return t, ok
}

// valueShape is the canonical JSON of s without the parts that do not
// change the Go type a value decodes into (see RegisterValueType).
// encoding/json sorts map keys, so equal shapes give equal strings.
func valueShape(s *TypeSchema) string {
	out := shapeOf(s)
	out.Nullable = false
	data, err := json.Marshal(out)
	if err != nil {
		panic("god: value shape: " + err.Error()) // a TypeSchema always marshals
	}
	return string(data)
}

func shapeOf(s *TypeSchema) *TypeSchema {
	if s == nil {
		return nil
	}
	out := *s.WithoutDescriptions()
	out.Default, out.XEditor, out.XOrder, out.XRuntime = nil, nil, nil, false
	out.XEnum = nil // enum names are tool data; the wire value stays the integer
	out.XValues = nil
	if s.Properties != nil {
		out.Properties = make(map[string]*TypeSchema, len(s.Properties))
		for name, p := range s.Properties {
			out.Properties[name] = shapeOf(p)
		}
	}
	out.Items = shapeOf(s.Items)
	out.AdditionalProperties = shapeOf(s.AdditionalProperties)
	return &out
}
