package decl

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/god"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestParseGolden(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "combat.gs"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse("combat.gs", src)
	if err != nil {
		t.Fatal(err)
	}
	if f.Package != "combat" {
		t.Errorf("Package = %q, want combat", f.Package)
	}
	var schemas []god.ComponentSchema
	for _, c := range f.Components {
		schemas = append(schemas, c.Schema)
	}
	got, err := json.MarshalIndent(schemas, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "combat.golden.json")
	if *update {
		if err := os.WriteFile(golden, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Fatalf("schemas differ from %s (run with -update):\n%s", golden, got)
	}
	for _, c := range f.Components {
		if _, err := god.SchemaComponentType(c.Schema.Key(), c.Schema.Schema); err != nil {
			t.Errorf("%s: SchemaComponentType: %v", c.Schema.Key(), err)
		}
	}
}

func TestStripKeepsPositions(t *testing.T) {
	src := []byte("package combat\n\n// Doc.\n// +game:component\ntype Health struct {\n\tCurrent int\n}\n\nfunc F() {}\n")
	f, err := Parse("c.gs", src)
	if err != nil {
		t.Fatal(err)
	}
	out := Strip(src, f.Components)
	if len(out) != len(src) || strings.Count(string(out), "\n") != strings.Count(string(src), "\n") {
		t.Fatalf("Strip changed the layout:\n%q", out)
	}
	if strings.Contains(string(out), "Health") || strings.Contains(string(out), "Doc.") {
		t.Fatalf("Strip left the declaration:\n%s", out)
	}
	if !strings.HasSuffix(string(out), "func F() {}\n") || !strings.HasPrefix(string(out), "package combat\n") {
		t.Fatalf("Strip changed the rest:\n%s", out)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"any field", "type A struct { X any }", "c.gs:4:19: A.X: any is not a component field type"},
		{"list field", "type A struct { X list }", "A.X: list is not a component field type"},
		{"uint", "type A struct { X uint }", "A.X: uint has no fixed size in a file"},
		{"pointer", "type A struct { X *int }", "A.X: a component field has a type of its own: *int is not one"},
		{"no type", "type A struct { X Thing }", "A.X: Thing is not a component field type"},
		{"lower field", "type A struct { x int }", "A.x: a component field starts upper case"},
		{"embedded", "type B struct{}\n// +game:component\ntype A struct { B }", "A: embedded fields are not supported"},
		{"not struct", "type A int", "component A: a component is a struct type"},
		{"bad name", "type a struct{}", `component a: +game:component name "a" must be an identifier that starts upper case`},
		{"method", "type A struct{}\nfunc (a A) Hit() {}", "method Hit of component A: components have no methods yet"},
		{"default on asset", "type A struct {\n// +game:default=\"x\"\nIcon Sprite }", "A.Icon: +game:default is not allowed on an asset field"},
		{"default type", "type A struct {\n// +game:default=\"x\"\nN int }", `A.N: +game:default: "x" cannot be used as an integer`},
		{"default path", "type A struct {\n// +game:default:Z=1\nP Vec2 }", "A.P: +game:default:Z: cannot select Z"},
		{"editor min on string", "type A struct {\n// +game:editor:min=1\nS string }", "A.S: +game:editor min, max, step and unit=deg need a number"},
		{"showIf unknown", "type A struct {\n// +game:editor:showIf=Nope\nS string }", `A.S: +game:editor showIf "Nope": "Nope" is not another property`},
		{"unknown marker", "type A struct {\n// +game:asset:kind=sprite\nS string }", "game:asset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "package combat\n\n// +game:component\n" + tt.src + "\n"
			_, err := Parse("c.gs", []byte(src))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
	t.Run("group", func(t *testing.T) {
		_, err := Parse("c.gs", []byte("package combat\n// +game:component:group=Gear\ntype A struct{}\n"))
		if err == nil || !strings.Contains(err.Error(), `+game:component group "Gear" must be a lower-case word`) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("field marker on plain struct", func(t *testing.T) {
		_, err := Parse("c.gs", []byte("package combat\ntype A struct {\n// +game:default=1\nN int }\n"))
		if err == nil || !strings.Contains(err.Error(), "A: field markers need +game:component on the type") {
			t.Fatalf("error = %v", err)
		}
	})
}
