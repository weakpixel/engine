package god

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// scVec is a value type registered for the tests of SchemaType.
type scVec struct{ U, V float32 }

const scVecSchema = `{"type":"object","properties":{"U":{"type":"number","format":"float"},"V":{"type":"number","format":"float"}}}`

func init() { RegisterValueType[scVec](MustParseSchema(scVecSchema)) }

func TestSchemaTypeMapping(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		want   reflect.Type
	}{
		{"bool", `{"type":"boolean"}`, reflect.TypeFor[bool]()},
		{"string", `{"type":"string"}`, reflect.TypeFor[string]()},
		{"asset", `{"type":"string","format":"asset","x-asset":"sprite"}`, reflect.TypeFor[string]()},
		{"bytes", `{"type":"string","format":"byte","nullable":true}`, reflect.TypeFor[[]byte]()},
		{"float", `{"type":"number","format":"float"}`, reflect.TypeFor[float32]()},
		{"double", `{"type":"number","format":"double"}`, reflect.TypeFor[float64]()},
		{"number", `{"type":"number"}`, reflect.TypeFor[float64]()},
		{"int32", `{"type":"integer","format":"int32","minimum":-2147483648,"maximum":2147483647}`, reflect.TypeFor[int32]()},
		{"int8", `{"type":"integer","format":"int32","minimum":-128,"maximum":127}`, reflect.TypeFor[int8]()},
		{"uint8 enum", `{"type":"integer","format":"int32","minimum":0,"maximum":255,"x-enum":[{"value":0,"name":"A"}]}`, reflect.TypeFor[uint8]()},
		{"int16", `{"type":"integer","format":"int32","minimum":-32768,"maximum":32767}`, reflect.TypeFor[int16]()},
		{"uint16", `{"type":"integer","format":"int32","minimum":0,"maximum":65535}`, reflect.TypeFor[uint16]()},
		{"uint32", `{"type":"integer","format":"int32","minimum":0,"maximum":4294967295}`, reflect.TypeFor[uint32]()},
		{"int64", `{"type":"integer","format":"int64"}`, reflect.TypeFor[int64]()},
		{"uint64", `{"type":"integer","format":"int64","minimum":0}`, reflect.TypeFor[uint64]()},
		{"nullable float", `{"type":"number","format":"float","nullable":true}`, reflect.TypeFor[*float32]()},
		{"entity", `{"type":"string","format":"entity","nullable":true}`, reflect.TypeFor[ecs.Entity]()},
		{"slice", `{"type":"array","nullable":true,"items":{"type":"string"}}`, reflect.TypeFor[[]string]()},
		{"array", `{"type":"array","items":{"type":"number","format":"float"},"minItems":4,"maxItems":4}`, reflect.TypeFor[[4]float32]()},
		{"map", `{"type":"object","nullable":true,"additionalProperties":{"type":"boolean"}}`, reflect.TypeFor[map[string]bool]()},
		{"map of entities", `{"type":"object","additionalProperties":{"type":"string","format":"entity","nullable":true}}`, reflect.TypeFor[map[string]ecs.Entity]()},
		{"preserve", `{"x-preserve-unknown-fields":true}`, reflect.TypeFor[json.RawMessage]()},
		{"go type", `{"x-go-type":"time.Time"}`, reflect.TypeFor[json.RawMessage]()},
		{"untyped", `{}`, reflect.TypeFor[json.RawMessage]()},
		{"empty object", `{"type":"object"}`, reflect.TypeFor[struct{}]()},
		{"value type", scVecSchema, reflect.TypeFor[scVec]()},
		{"value type with editor data", `{"type":"object","description":"d","x-order":["V","U"],"x-runtime":true,"properties":{"U":{"type":"number","format":"float","default":1},"V":{"type":"number","format":"float","x-editor":{"step":1}}}}`, reflect.TypeFor[scVec]()},
		{"nullable value type", `{"type":"object","nullable":true,"properties":{"U":{"type":"number","format":"float"},"V":{"type":"number","format":"float"}}}`, reflect.TypeFor[*scVec]()},
		{"struct in x-order", `{"type":"object","properties":{"b":{"type":"boolean"},"A":{"type":"string"},"C":{"type":"string"}},"x-order":["C","b"]}`, reflect.TypeOf(struct {
			C string `json:"C"`
			B bool   `json:"b"`
			A string `json:"A"`
		}{})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SchemaType(MustParseSchema(tt.schema))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("SchemaType = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSchemaTypeErrors(t *testing.T) {
	tests := []struct {
		name, schema, want string
	}{
		{"not an identifier", `{"type":"object","properties":{"my-field":{"type":"string"}}}`, `$.my-field: property name is not a Go identifier`},
		{"no upper case", `{"type":"object","properties":{"_x":{"type":"string"}}}`, `$._x: property name is not a Go identifier`},
		{"clash", `{"type":"object","properties":{"hp":{"type":"integer"},"Hp":{"type":"integer"}}}`, `$.hp: field name Hp is also the field of property Hp`},
		{"unknown type", `{"type":"object","properties":{"A":{"type":"array","items":{"type":"date"}}}}`, `$.A[]: unknown type "date"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := SchemaType(MustParseSchema(tt.schema))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSchemaComponentTypeIsPerKey(t *testing.T) {
	s := MustParseSchema(`{"type":"object","properties":{"Value":{"type":"integer","format":"int32","minimum":-2147483648,"maximum":2147483647}}}`)
	a, err := SchemaComponentType("Armor", s)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := SchemaComponentType("Shield", s)
	again, _ := SchemaComponentType("Armor", s)
	tagA, _ := SchemaComponentType("Enemy", MustParseSchema(`{"type":"object"}`))
	tagB, _ := SchemaComponentType("Friend", MustParseSchema(`{"type":"object"}`))
	if a == b || tagA == tagB {
		t.Fatalf("equal schemas of two keys share a type: %s, %s", a, tagA)
	}
	if a != again {
		t.Fatalf("the same key and schema built two types")
	}
	if a.Size() != 4 || tagA.Size() != 0 {
		t.Fatalf("sizes %d and %d: the key field must take no space", a.Size(), tagA.Size())
	}
	if f, ok := a.FieldByName("Value"); !ok || f.Type != reflect.TypeFor[int32]() {
		t.Fatalf("no Value int32 field in %s", a)
	}
	if _, err := SchemaComponentType("X", MustParseSchema(`{"type":"string"}`)); err == nil {
		t.Fatal("a string schema built a component type")
	}
}

func TestRegisterValueTypePanics(t *testing.T) {
	mustPanic(t, "god: value type god.scOther: schema already registered for god.scVec", func() {
		RegisterValueType[scOther](MustParseSchema(scVecSchema))
	})
	mustPanic(t, "god: value type god.scOther: nil schema", func() { RegisterValueType[scOther](nil) })
	RegisterValueType[scVec](MustParseSchema(scVecSchema)) // again: no-op
}

type scOther struct{ U, V float32 }
