package gen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script/decl"
)

// TestScriptDeclMatchesGenerator checks that a script library's components
// get the schemas the generator writes for the equivalent Go structs, so a
// component means the same in a GOD file whichever language declared it.
func TestScriptDeclMatchesGenerator(t *testing.T) {
	dir := filepath.Join("testdata", "scriptdecl")
	outputs, err := generate(dir, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 1 {
		t.Fatalf("generate() returned %d outputs, want 1", len(outputs))
	}
	var file struct {
		Components []god.ComponentSchema `json:"components"`
	}
	if err := json.Unmarshal(outputs[0].JSON, &file); err != nil {
		t.Fatal(err)
	}
	fromGo := map[string]god.ComponentSchema{}
	for _, c := range file.Components {
		fromGo[c.Key()] = c
	}

	src, err := os.ReadFile(filepath.Join(dir, "combat.gs"))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := decl.Parse("combat.gs", src)
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Components) != len(fromGo) {
		t.Fatalf("script declares %d components, Go %d", len(lib.Components), len(fromGo))
	}
	for _, c := range lib.Components {
		t.Run(c.Schema.Key(), func(t *testing.T) {
			g, ok := fromGo[c.Schema.Key()]
			if !ok {
				t.Fatalf("no Go component %s", c.Schema.Key())
			}
			if g.Doc != c.Schema.Doc || g.Internal != c.Schema.Internal {
				t.Errorf("doc %q internal %v, Go has %q %v", c.Schema.Doc, c.Schema.Internal, g.Doc, g.Internal)
			}
			got, _ := json.MarshalIndent(c.Schema.Schema, "", "  ")
			want, _ := json.MarshalIndent(g.Schema, "", "  ")
			if string(got) != string(want) {
				t.Errorf("schema differs\n--- script ---\n%s\n--- Go ---\n%s", got, want)
			}
		})
	}
}
