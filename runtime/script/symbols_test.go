package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

// undocumentedByDesign reports whether a name may lack a doc: components
// and resources are documented by the GOD files tools read them from, and
// the fields of a resource are those of its Go type.
func undocumentedByDesign(s goscript.Symbol) bool {
	if strings.HasPrefix(s.Name, "comp.") {
		return true
	}
	for _, p := range []string{"res.", "Resources."} {
		if rest, ok := strings.CutPrefix(s.Name, p); ok && rest != "ScriptData" {
			return true
		}
	}
	return false
}

// TestSymbolsAreDocumented keeps every name the engine gives scripts
// documented: a registration without a doc (Env.Doc, apiDocs or a doc
// comment of an export) fails here.
func TestSymbolsAreDocumented(t *testing.T) {
	syms := Symbols()
	var missing []string
	for _, s := range syms {
		if s.Doc == "" && !undocumentedByDesign(s) {
			missing = append(missing, s.Name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d of %d names have no doc:\n%s", len(missing), len(syms), strings.Join(missing, "\n"))
	}
}

// TestAPIDocsNameRegisteredNames keeps apiDocs from documenting a name
// that is gone.
func TestAPIDocsNameRegisteredNames(t *testing.T) {
	names := map[string]bool{}
	for _, s := range Symbols() {
		names[s.Name] = true
	}
	for name := range apiDocs {
		if !names[name] {
			t.Errorf("apiDocs documents %s, which is not registered", name)
		}
	}
}

func TestSymbolsDetails(t *testing.T) {
	byName := map[string]goscript.Symbol{}
	for _, s := range Symbols() {
		byName[s.Name] = s
	}
	tests := []struct {
		name      string
		kind      goscript.SymbolKind
		signature string
		typ       string
	}{
		{"camera.Follow", goscript.SymbolFunc, "Follow(Entity)", ""},
		{"vec2", goscript.SymbolFunc, "vec2(float, float) Vec2", ""},
		{"world", goscript.SymbolVar, "", "World"},
		{"world.Query", goscript.SymbolMethod, "Query(...any) Query", ""},
		{"res.ScriptData", goscript.SymbolField, "", "dict"},
		{"math.Pi", goscript.SymbolConst, "", "float"},
		{"tween.OutBack", goscript.SymbolConst, "", "Ease"},
		{"ebiten.KeyA", goscript.SymbolConst, "", "ebiten.Key"},
		{"Vec2.Len", goscript.SymbolMethod, "", ""},
		{"comp.Transform", goscript.SymbolType, "", ""},
		{"comp.Transform.Teleport", goscript.SymbolMethod, "Teleport(Vec2)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := byName[tt.name]
			if !ok {
				t.Fatal("missing")
			}
			if s.Kind != tt.kind || (tt.signature != "" && s.Signature != tt.signature) || s.Type != tt.typ {
				t.Errorf("got %+v", s)
			}
		})
	}
	for name := range byName {
		if strings.HasPrefix(name, "Entity.") {
			t.Errorf("%s: Entity fields are left out", name)
		}
	}
}

func TestSymbolsAreCopies(t *testing.T) {
	a := Symbols()
	first := a[0].Name
	a[0].Name = "changed"
	if b := Symbols(); b[0].Name != first {
		t.Errorf("changing a result changed the next one: %q", b[0].Name)
	}
}
