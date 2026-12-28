package god

import (
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// withAssetHandles installs a hook that knows the kind "sprite" as
// fakeHandle and "text" as a non-struct type, for one test.
func withAssetHandles(t *testing.T) {
	t.Helper()
	SetAssetHandleTypes(func(kind string) reflect.Type {
		switch kind {
		case "sprite":
			return reflect.TypeFor[fakeHandle]()
		case "text":
			return reflect.TypeFor[string]()
		}
		return nil
	})
	t.Cleanup(func() { SetAssetHandleTypes(nil) })
}

func assetSchema() *TypeSchema {
	return &TypeSchema{Type: "object", Properties: map[string]*TypeSchema{
		"Icon":  {Type: "string", Format: "asset", XAsset: "sprite"},
		"Other": {Type: "string", Format: "asset", XAsset: "unknown"},
		"Note":  {Type: "string", Format: "asset", XAsset: "text"},
		"Maybe": {Type: "string", Format: "asset", XAsset: "sprite", Nullable: true},
		"Inner": {Type: "object", Properties: map[string]*TypeSchema{
			"Icon": {Type: "string", Format: "asset", XAsset: "sprite"},
		}},
	}}
}

func TestSchemaComponentAssetHandles(t *testing.T) {
	withAssetHandles(t)
	typ, err := SchemaComponentType("at.Icons", assetSchema())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		field string
		typ   reflect.Type
		tag   string
	}{
		{"Icon", reflect.TypeFor[fakeHandle](), `json:"-"`},
		{"Other", reflect.TypeFor[string](), `json:"Other"`},
		{"Note", reflect.TypeFor[string](), `json:"Note"`},
		{"Maybe", reflect.TypeFor[*string](), `json:"Maybe"`},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			f, ok := typ.FieldByName(tt.field)
			if !ok || f.Type != tt.typ || string(f.Tag) != tt.tag {
				t.Fatalf("field %s = %v %q, want %v %q", tt.field, f.Type, f.Tag, tt.typ, tt.tag)
			}
		})
	}
	inner, _ := typ.FieldByName("Inner")
	if f, _ := inner.Type.FieldByName("Icon"); f.Type != reflect.TypeFor[string]() {
		t.Errorf("nested asset property = %v, want a string key", f.Type)
	}
}

func TestSchemaComponentAssetRoundTrip(t *testing.T) {
	withAssetHandles(t)
	c := ComponentSchema{Group: "at", Name: "Badge", Schema: &TypeSchema{Type: "object", Properties: map[string]*TypeSchema{
		"Icon":  {Type: "string", Format: "asset", XAsset: "sprite"},
		"Level": {Type: "integer", Format: "int64"},
	}}}
	if err := RegisterSchemaComponent(c); err != nil {
		t.Fatal(err)
	}
	world := ecs.NewWorld()
	res := &fakeResolver{}
	SetAssetResolver(world, res)
	doc := `{"objects":[{"id":"a","components":{"at.Badge":{"Icon":"ui/star.png","Level":2}}}]}`
	objs, err := Deserialize(world, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	badge, _ := LookupComponent("at", "Badge")
	v := reflect.ValueOf(world.GetCompOrNil(objs[0].Entity, badge.RuntimeID)).Elem()
	if got := v.FieldByName("Icon").Interface(); got != (fakeHandle{1, 1}) {
		t.Fatalf("Icon = %#v, want the resolved handle", got)
	}
	var buf strings.Builder
	if err := Serialize(world, &buf, objs...); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); !jsonSame(got, doc) {
		t.Fatalf("Serialize =\n%s\nwant\n%s", got, doc)
	}
}

func TestRegisterSchemaComponentTwice(t *testing.T) {
	schema := func(prop string) *TypeSchema {
		return &TypeSchema{Type: "object", Properties: map[string]*TypeSchema{prop: {Type: "number"}}}
	}
	first := ComponentSchema{Group: "at", Name: "Twice", Schema: schema("Speed")}
	if err := RegisterSchemaComponent(first); err != nil {
		t.Fatal(err)
	}
	if err := RegisterSchemaComponent(first); err != nil {
		t.Fatalf("same schema again: %v, want a no-op", err)
	}
	err := RegisterSchemaComponent(ComponentSchema{Group: "at", Name: "Twice", Schema: schema("Rate")})
	if err == nil || !strings.Contains(err.Error(), `component "at.Twice" is already registered with another type`) {
		t.Fatalf("other schema: error = %v", err)
	}
	err = RegisterSchemaComponent(ComponentSchema{Group: "At", Name: "Bad", Schema: schema("X")})
	if err == nil || !strings.Contains(err.Error(), `component "At.Bad"`) {
		t.Fatalf("bad key: error = %v", err)
	}
}
