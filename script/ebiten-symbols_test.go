package script

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

func TestEbitenSymbolsMatchRegistration(t *testing.T) {
	syms := EbitenSymbols()
	var got []string
	for _, s := range syms {
		got = append(got, strings.TrimPrefix(s.Name, "ebiten."))
	}
	if !slices.IsSorted(got) {
		t.Errorf("symbols are not sorted by name")
	}
	if c := slices.Compact(slices.Clone(got)); len(c) != len(got) {
		t.Errorf("a name is listed twice")
	}
	// Every registered name but the type names is a symbol, and nothing else.
	types := map[string]bool{strings.TrimPrefix(monitorType.Name, "ebiten."): true}
	for _, e := range []*enum{keyEnum, mouseEnum, padEnum, axisEnum, cursorEnum, shapeEnum, resizingEnum} {
		types[strings.TrimPrefix(e.t.Name, "ebiten.")] = true
	}
	var want []string
	for _, n := range ebitenScriptNames() {
		if !types[n] {
			want = append(want, n)
		}
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("symbols differ from the registered names:\n got %d: %v\nwant %d: %v", len(got), got, len(want), want)
	}
	for _, s := range syms {
		if s.Doc == "" {
			t.Errorf("%s has no doc", s.Name)
		}
		switch s.Kind {
		case goscript.SymbolFunc:
			if s.Type != "" || !strings.HasPrefix(s.Signature, strings.TrimPrefix(s.Name, "ebiten.")+"(") {
				t.Errorf("function %s: signature %q, type %q", s.Name, s.Signature, s.Type)
			}
		case goscript.SymbolConst:
			if s.Signature != "" || !types[strings.TrimPrefix(s.Type, "ebiten.")] {
				t.Errorf("constant %s: signature %q, type %q", s.Name, s.Signature, s.Type)
			}
		default:
			t.Errorf("%s: kind %d", s.Name, s.Kind)
		}
	}
}

func TestEbitenSymbolsDetails(t *testing.T) {
	byName := map[string]goscript.Symbol{}
	for _, s := range EbitenSymbols() {
		byName[s.Name] = s
	}
	tests := []struct {
		name, signature, typ string
	}{
		{"ebiten.IsKeyPressed", "IsKeyPressed(ebiten.Key) bool", ""},
		{"ebiten.WindowSize", "WindowSize() (int, int)", ""},
		{"ebiten.SetWindowSizeLimits", "SetWindowSizeLimits(int, int, int, int)", ""},
		{"ebiten.SetCursorMode", "SetCursorMode(ebiten.CursorModeType)", ""},
		{"ebiten.AppendPressedKeys", "AppendPressedKeys(list) list", ""},
		{"ebiten.Monitor", "Monitor() ebiten.MonitorType", ""},
		{"ebiten.Quit", "Quit()", ""},
		{"ebiten.KeyA", "", "ebiten.Key"},
		{"ebiten.KeyShift", "", "ebiten.Key"},
		{"ebiten.MouseButtonLeft", "", "ebiten.MouseButton"},
		{"ebiten.StandardGamepadAxisLeftStickVertical", "", "ebiten.StandardGamepadAxis"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := byName[tt.name]
			if !ok {
				t.Fatalf("missing")
			}
			if s.Signature != tt.signature || s.Type != tt.typ {
				t.Errorf("got signature %q type %q, want %q %q", s.Signature, s.Type, tt.signature, tt.typ)
			}
		})
	}
}

// TestEbitenSymbolsCompile checks that each symbol is a name a running
// game's scripts can use.
func TestEbitenSymbolsCompile(t *testing.T) {
	r := newEbitenRig(t)
	var b strings.Builder
	for _, s := range EbitenSymbols() {
		b.WriteString("\t_ = " + s.Name + "\n")
	}
	if _, err := goscript.Compile("t.gs", testScript("t.gs", "func f() {\n"+b.String()+"}"), r.rt.Env()); err != nil {
		t.Fatal(err)
	}
}

func TestEbitenSymbolsAreCopies(t *testing.T) {
	a := EbitenSymbols()
	first := a[0].Name
	a[0].Name = "changed"
	if b := EbitenSymbols(); b[0].Name != first {
		t.Errorf("changing a result changed the next one: %q", b[0].Name)
	}
}
