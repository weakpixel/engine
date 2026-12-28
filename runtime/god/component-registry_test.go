package god

import (
	"slices"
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
