package god_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/motion"
	"github.com/weakpixel/engine/runtime/physics"
)

// The packages whose components are compared with their real types.
var (
	_ = collision.Collider{}
	_ = hierarchy.Parent{}
	_ = motion.Tween{}
	_ = physics.Velocity{}
)

// TestSchemaTypesOfEngineComponents builds a type from every component
// schema of godspecs/ and checks that its JSON round-trips the schema's
// initial value (entity references aside, which the codec maps) and, for the component types linked into this test,
// writes what the engine's own type writes for it.
func TestSchemaTypesOfEngineComponents(t *testing.T) {
	files, err := filepath.Glob("../../godspecs/*.god.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no GOD files: %v", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var spec struct {
			Components []god.ComponentSchema `json:"components"`
		}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatal(err)
		}
		for _, c := range spec.Components {
			t.Run(c.Key(), func(t *testing.T) {
				typ, err := god.SchemaComponentType(c.Key(), c.Schema)
				if c.Schema.GoType != "" {
					if err == nil {
						t.Fatal("a component of custom JSON built a type; it must stay data only")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				initial, err := c.Schema.Fill(c.Schema.InitialValue())
				if err != nil {
					t.Fatal(err)
				}
				got := roundTrip(t, typ, initial)
				for k, v := range jsonMap(t, initial) {
					if c.Schema.Properties[k].Format == god.FormatEntity {
						continue // the codec maps ids, see the engine type's check below
					}
					if !jsonEqual(v, got[k]) {
						t.Errorf("%s: wrote %s, want %s", k, got[k], v)
					}
				}
				real, ok := god.LookupComponent(c.Group, c.Name)
				if !ok {
					return
				}
				v, err := real.Decode(initial)
				if err != nil {
					t.Fatal(err)
				}
				want, _ := json.Marshal(v)
				for k, v := range jsonMap(t, want) {
					if !jsonEqual(v, got[k]) {
						t.Errorf("%s: wrote %s, the engine type writes %s", k, got[k], v)
					}
				}
			})
		}
	}
}

func TestSchemaTypesUseEngineValueTypes(t *testing.T) {
	c, ok := god.LookupComponent("", "Sprite")
	if !ok {
		t.Fatal("Sprite is not registered")
	}
	typ, err := god.SchemaComponentType("Sprite", c.Schema)
	if err != nil {
		t.Fatal(err)
	}
	tr, _ := god.LookupComponent("", "Transform")
	ttyp, err := god.SchemaComponentType("Transform", tr.Schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		typ  reflect.Type
		name string
		want reflect.Type
	}{
		{typ, "Tint", reflect.TypeFor[gfx.Color]()},
		{typ, "Origin", reflect.TypeFor[gfx.Vec2]()},
		{ttyp, "Pos", reflect.TypeFor[gfx.Vec2]()},
		{ttyp, "Scale", reflect.TypeFor[gfx.Vec2]()},
		{ttyp, "Rot", reflect.TypeFor[float32]()},
	} {
		sf, ok := f.typ.FieldByName(f.name)
		if !ok || sf.Type != f.want {
			t.Errorf("%s.%s: got %v, want %s", f.typ, f.name, sf.Type, f.want)
		}
	}
}

func roundTrip(t *testing.T, typ reflect.Type, data []byte) map[string]json.RawMessage {
	t.Helper()
	p := reflect.New(typ)
	if err := json.Unmarshal(data, p.Interface()); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	out, err := json.Marshal(p.Interface())
	if err != nil {
		t.Fatal(err)
	}
	return jsonMap(t, out)
}

func jsonMap(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", data, err)
	}
	return m
}

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
