package god

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", r, want)
		}
	}()
	f()
}

type testPos struct{ X, Y int }

type testTag struct{ Name string }

// testComponent registers T as the component type group.name, with a
// schema that takes any object, and returns it. A key must always name the
// same T across the package's tests.
func testComponent[T any](group, name string) ComponentSchema {
	c := ComponentSchema{
		Group: group, Name: name, GoType: reflect.TypeFor[T]().String(),
		RuntimeID: ecs.RegisterComp[T](),
		Schema:    &TypeSchema{Type: "object", PreserveUnknownFields: true},
		Decode:    DecodeFunc[T](),
	}
	RegisterComponent(c)
	return c
}

func TestWithoutDescriptions(t *testing.T) {
	s := &TypeSchema{
		Type: "object", Description: "root",
		Properties: map[string]*TypeSchema{
			"A": {Type: "array", Description: "a", Items: &TypeSchema{Type: "string", Description: "item"}},
			"B": {Type: "object", AdditionalProperties: &TypeSchema{Type: "integer", Description: "v"}},
			"C": {Type: "integer", XEnum: []EnumValue{{Value: 0, Name: "Zero", Doc: "none"}}},
			"D": {Type: "string", XValues: []StringValue{{Value: "calm", Doc: "still"}}},
		},
	}
	got, _ := json.Marshal(s.WithoutDescriptions())
	want := `{"type":"object","properties":{"A":{"type":"array","items":{"type":"string"}},"B":{"type":"object","additionalProperties":{"type":"integer"}},"C":{"type":"integer","x-enum":[{"value":0,"name":"Zero"}]},"D":{"type":"string","x-values":[{"value":"calm"}]}}}`
	if string(got) != want {
		t.Fatalf("got %s", got)
	}
	if s.Description != "root" || s.Properties["A"].Description != "a" || s.Properties["C"].XEnum[0].Doc != "none" || s.Properties["D"].XValues[0].Doc != "still" {
		t.Fatal("receiver was modified")
	}
	if (*TypeSchema)(nil).WithoutDescriptions() != nil {
		t.Fatal("nil must stay nil")
	}
}

// docPos, docTag and docName are the types of doc.Pos, doc.Tag and
// doc.Name, used by no other key: Serialize writes every key of a type.
type (
	docPos  struct{ X, Y int }
	docTag  struct{ Name string }
	docName struct{ Name string }
)

// registerDocComponents registers doc.Pos, doc.Tag and doc.Name.
func registerDocComponents() (pos, tag, name ComponentSchema) {
	return testComponent[docPos]("doc", "Pos"), testComponent[docTag]("doc", "Tag"), testComponent[docName]("doc", "Name")
}

func TestCheckComponents(t *testing.T) {
	registerDocComponents()
	registerPrefabSchema()
	raw := func(names ...string) map[string]json.RawMessage {
		m := map[string]json.RawMessage{}
		for _, n := range names {
			m[n] = json.RawMessage(`{}`)
		}
		return m
	}

	if err := CheckComponents(raw("doc.Pos", "doc.Name")); err != nil {
		t.Fatalf("valid object rejected: %v", err)
	}
	if err := CheckComponents(nil); err != nil {
		t.Fatalf("empty object rejected: %v", err)
	}

	err := CheckComponents(map[string]json.RawMessage{"Zed": nil, "Alpha": nil, "t.Pos": json.RawMessage(`{"X":"a","Y":0}`)})
	if err == nil {
		t.Fatal("expected errors")
	}
	want := []string{
		"component Alpha is not registered",
		"component Zed is not registered",
		"component t.Pos: $.X: expected number",
	}
	last := -1
	for _, w := range want {
		i := strings.Index(err.Error(), w)
		if i <= last {
			t.Fatalf("error %q lacks %q in order", err, w)
		}
		last = i
	}
}

func TestSerializeDeserializeRoundTrip(t *testing.T) {
	_, tag, _ := registerDocComponents()

	world := ecs.NewWorld()
	doc := `{"objects":[{"components":{"doc.Pos":{"X":1,"Y":2},"doc.Name":{"Name":"a"}}}]}`
	objs, err := Deserialize(world, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 1 || objs[0].ID != "" || objs[0].Prefab != "" {
		t.Fatalf("Deserialize objects = %+v", objs)
	}
	if world.GetCompOrNil(objs[0].Entity, tag.RuntimeID) != nil {
		t.Fatal("absent component was created")
	}

	out, err := SerializeComponents(world, objs[0].Entity)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), `{"doc.Name":{"Name":"a"},"doc.Pos":{"X":1,"Y":2}}`; got != want {
		t.Fatalf("SerializeComponents = %s, want %s", got, want)
	}

	var buf strings.Builder
	if err := Serialize(world, &buf, objs...); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), `{"objects":[{"components":{"doc.Name":{"Name":"a"},"doc.Pos":{"X":1,"Y":2}}}]}`; got != want {
		t.Fatalf("Serialize = %s, want %s", got, want)
	}

	// Serialize never changes the world: deserializing its own output
	// round-trips to the same entity shape.
	again, err := Deserialize(world, strings.NewReader(buf.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 {
		t.Fatalf("round trip produced %d objects, want 1", len(again))
	}

	// Serialize is all-or-nothing on the buffer: an error on one object
	// (here a duplicate id) writes nothing to w.
	var errBuf strings.Builder
	dup := []Object{{ID: "a", Entity: objs[0].Entity}, {ID: "a", Entity: again[0].Entity}}
	if err := Serialize(world, &errBuf, dup...); err == nil || !strings.Contains(err.Error(), `objects[1]: duplicate id "a"`) {
		t.Fatalf("Serialize error = %v", err)
	}
	if errBuf.Len() != 0 {
		t.Fatalf("Serialize wrote %q to w on error", errBuf.String())
	}
}

// TestDeserializeRejectsClass: a file written before classes were removed
// fails with a message that says what to do.
func TestDeserializeRejectsClass(t *testing.T) {
	registerDocComponents()
	for _, doc := range []string{
		`{"objects":[{"class":"Visual","components":{"doc.Pos":{}}}]}`,
		`{"objects":[{"group":"g","components":{"doc.Pos":{}}}]}`,
	} {
		_, err := Deserialize(ecs.NewWorld(), strings.NewReader(doc))
		if err == nil || !strings.Contains(err.Error(), "objects[0]: "+errClass) {
			t.Errorf("Deserialize(%s) error = %v", doc, err)
		}
	}
	if _, err := ParsePrefab("p", []byte(`{"objects":[{"class":"Visual","components":{}}]}`), nil); err == nil || !strings.Contains(err.Error(), errClass) {
		t.Errorf("ParsePrefab error = %v", err)
	}
}

// testRuntime is a registered internal component type, testECSOnly an ECS
// component type god does not know.
type (
	testRuntime struct{ N int }
	testECSOnly struct{ N int }
)

// TestObjects: entities with an authored component are objects, entities
// with only internal or unregistered components are not; a save writes the
// internal components of objects too.
func TestObjects(t *testing.T) {
	registerDocComponents()
	rt := ComponentSchema{Group: "doc", Name: "Runtime", GoType: "god.testRuntime", Internal: true,
		RuntimeID: ecs.RegisterComp[testRuntime](), Schema: &TypeSchema{Type: "object", PreserveUnknownFields: true}, Decode: DecodeFunc[testRuntime]()}
	RegisterComponent(rt)

	w := ecs.NewWorld()
	obj := w.NewEntity(docPos{X: 1}, testRuntime{N: 3})
	w.NewEntity(testRuntime{N: 4}) // internal only
	ecs.RegisterComp[testECSOnly]()
	w.NewEntity(testECSOnly{}) // unregistered only

	got := slices.Collect(Objects(w))
	if len(got) != 1 || got[0].Entity != obj {
		t.Fatalf("Objects = %+v, want only %v", got, obj)
	}
	var buf strings.Builder
	if err := Serialize(w, &buf, got...); err != nil {
		t.Fatal(err)
	}
	if want := `{"objects":[{"components":{"doc.Pos":{"X":1,"Y":0},"doc.Runtime":{"N":3}}}]}`; buf.String() != want {
		t.Fatalf("Serialize = %s, want %s", buf.String(), want)
	}
}

func TestObjectComponents(t *testing.T) {
	registerPrefabSchema()
	var keys []string
	for _, c := range ObjectComponents(slices.Values([]string{"x.Loot", "x.Nope", "t.Pos", "x.Buff", "x.Loot"})) {
		keys = append(keys, c.Key())
	}
	if want := []string{"t.Pos", "x.Buff", "x.Loot"}; !slices.Equal(keys, want) {
		t.Fatalf("ObjectComponents = %v, want %v", keys, want)
	}
}
