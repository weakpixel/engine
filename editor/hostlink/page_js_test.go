//go:build js && wasm

package hostlink_test

import (
	"syscall/js"
	"testing"

	"github.com/weakpixel/engine/editor/hostlink"
)

// TestPageGameTexts checks that the page's gameScript and gameConfig texts reach
// the game, and that a page without it, or with another type, gives "".
func TestPageGameTexts(t *testing.T) {
	g := js.Global()
	defer g.Delete("weakpixelHost")
	tests := []struct {
		name string
		host func() js.Value
		want string
	}{
		{"no host", func() js.Value { return js.Undefined() }, ""},
		{"no field", func() js.Value { return g.Get("Object").New() }, ""},
		{"not a string", func() js.Value {
			o := g.Get("Object").New()
			o.Set("gameScript", 7)
			o.Set("gameConfig", 7)
			return o
		}, ""},
		{"text", func() js.Value {
			o := g.Get("Object").New()
			o.Set("gameScript", "package main\n")
			o.Set("gameConfig", "package main\n")
			return o
		}, "package main\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if v := tt.host(); v.IsUndefined() {
				g.Delete("weakpixelHost")
			} else {
				g.Set("weakpixelHost", v)
			}
			if got := hostlink.GameScript(); got != tt.want {
				t.Errorf("GameScript = %q, want %q", got, tt.want)
			}
			if got := hostlink.GameConfig(); got != tt.want {
				t.Errorf("GameConfig = %q, want %q", got, tt.want)
			}
		})
	}
}
