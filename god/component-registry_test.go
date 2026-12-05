package god

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// testComponentSchema registers nothing; its RuntimeID is T's real one,
// because Serialize writes every registered component an entity has.
func testComponentSchema[T any](group, name string) ComponentSchema {
	return ComponentSchema{
		Group: group, Name: name, GoType: "example.com/t." + name,
		RuntimeID: ecs.RegisterComp[T](),
		Schema:    &TypeSchema{Type: "object", PreserveUnknownFields: true},
		Decode:    DecodeFunc[T](),
	}
}

func TestRegisterComponent(t *testing.T) {
	c := testComponentSchema[testPos]("creg", "Pos")
	RegisterComponent(c)
	RegisterComponent(c) // identical: accepted

	documented := c
	documented.Doc = "Where it is."
	documented.Schema = &TypeSchema{Type: "object", PreserveUnknownFields: true, Description: "A position."}
	RegisterComponent(documented) // docs are not compared

	got, ok := LookupComponent("creg", "Pos")
	if !ok || got.Key() != "creg.Pos" || got.GoType != c.GoType {
		t.Fatalf("LookupComponent = %+v, %v", got, ok)
	}
	if _, ok := LookupComponent("creg", "Nope"); ok {
		t.Fatal("LookupComponent found an unregistered component")
	}

	RegisterComponent(testComponentSchema[testTag]("creg", "Tag"))
	var keys []string
	for c := range Components() {
		keys = append(keys, c.Key())
	}
	if !slices.Contains(keys, "creg.Pos") || !slices.Contains(keys, "creg.Tag") || !slices.IsSorted(keys) {
		t.Fatalf("Components() = %v", keys)
	}

	other := testComponentSchema[testTag]("creg", "Pos")
	mustPanic(t, `god: component "creg.Pos" registered twice with different definitions`, func() { RegisterComponent(other) })
}

func TestRegisterComponentValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(*ComponentSchema)
		want string
	}{
		{"bad group", func(c *ComponentSchema) { c.Group = "my_lib" }, `god: component "my_lib.X": group "my_lib" must be a lower-case word`},
		{"empty name", func(c *ComponentSchema) { c.Name = "" }, `god: component "cval.": name "" must be an identifier that starts upper case`},
		{"lower-case name", func(c *ComponentSchema) { c.Name = "x" }, `name "x" must be an identifier that starts upper case`},
		{"colon", func(c *ComponentSchema) { c.Name = "a:b" }, `god: component "cval.a:b": name "a:b" must be an identifier that starts upper case`},
		{"no schema", func(c *ComponentSchema) { c.Schema = nil }, `god: component "cval.X" has no schema`},
		{"no decoder", func(c *ComponentSchema) { c.Decode = nil }, `god: component "cval.X" has no decoder`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := testComponentSchema[testPos]("cval", "X")
			tc.edit(&c)
			mustPanic(t, tc.want, func() { RegisterComponent(c) })
		})
	}
}

func TestComponentJSON(t *testing.T) {
	c := Component{Name: "Transform", Field: "Pos", Optional: true, EmbeddedVia: []string{"Common"}}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"component":"Transform","field":"Pos","optional":true,"embeddedVia":["Common"]}`
	if string(data) != want {
		t.Fatalf("Marshal = %s, want %s", data, want)
	}
	var back Component
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Key() != "Transform" || back.Field != "Pos" || !back.Optional || len(back.EmbeddedVia) != 1 {
		t.Fatalf("Unmarshal = %+v", back)
	}
	for key, want := range map[string]string{
		"mylib.Health":  "",
		"my_lib.Health": `group "my_lib" must be a lower-case word`,
		"transform":     `name "transform" must be an identifier that starts upper case`,
		"a:B":           `name "a:B" must be`,
	} {
		err := json.Unmarshal([]byte(`{"component":"`+key+`"}`), &back)
		switch {
		case want == "" && err != nil:
			t.Errorf("Unmarshal %s: %v", key, err)
		case want == "" && (back.Group != "mylib" || back.Name != "Health"):
			t.Errorf("Unmarshal %s = %+v", key, back)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("Unmarshal %s: error %v, want %q", key, err, want)
		}
	}
}
