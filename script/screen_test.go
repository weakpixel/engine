package script

import (
	"image/color"
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/worldmap"
	"github.com/weakpixel/engine/formats/worldfile"
)

// TestScreenNamespace: scripts find a screen layer by its name, and change
// its effect and visibility without allocating.
func TestScreenNamespace(t *testing.T) {
	te := newTestEngineConfig(t, nil, func(cfg *game.Config) {
		cfg.ScreenLayers = []worldmap.ScreenLayer{{ID: "map"}, {ID: "menus", Effect: &worldfile.Effect{Params: [4]float32{0.5}}}}
	})
	m := te.load(t, `
func layer(id) { return screen.Layer(id) }
func get(id, i) { return screen.LayerParam(id, i) }
func grow() {
	screen.SetLayerParam("menus", 0, screen.LayerParam("menus", 0) + 0.25)
	screen.SetLayerClear("menus", rgba(200, 100, 0, 128))
	screen.SetLayerGlow("menus", 2)
	screen.SetLayerVisible("map", false)
}
func shown() { return screen.LayerVisible("map"), screen.LayerVisible("menus"), screen.LayerVisible("nope") }
func hideUnknown() { screen.SetLayerVisible("nope", false) }
func clear() { return screen.LayerClear("menus") == rgba(200, 100, 0, 128) && screen.LayerGlow("menus") == 2 }
func reset() { screen.ResetLayer("menus"); screen.ResetLayer("map") }
func resetUnknown() { screen.ResetLayer("nope") }
func clearNone() { screen.SetLayerClear("map", rgba(1, 2, 3, 4)) }
`)
	if res, err := te.call(t, m, "layer", goscript.String("menus")); err != nil || format(res) != "10100" {
		t.Errorf("layer = %q, %v", format(res), err)
	}
	if _, err := te.call(t, m, "grow"); err != nil {
		t.Fatal(err)
	}
	g, _ := te.e.ScreenLayerGroup("menus")
	if o := te.e.Groups().Options(g); o.Params[0] != 0.75 || o.Clear != (color.RGBA{R: 100, G: 50, A: 128}) {
		t.Errorf("group %+v", o)
	}
	if res, err := te.call(t, m, "shown"); err != nil || format(res) != "false true false" {
		t.Errorf("shown = %q, %v", format(res), err)
	}
	if res, err := te.call(t, m, "clear"); err != nil || format(res) != "true" {
		t.Errorf("LayerClear is what was set: %q, %v", format(res), err)
	}
	if _, err := te.call(t, m, "reset"); err != nil {
		t.Fatal(err)
	}
	if o := te.e.Groups().Options(g); o.Params[0] != 0.5 || o.Clear != (color.RGBA{}) || !te.e.ScreenLayerVisible("map") {
		t.Errorf("after ResetLayer: group %+v", o)
	}
	tests := []struct {
		fn   string
		args []goscript.Value
		want string
	}{
		{"layer", []goscript.Value{goscript.String("nope")}, `screen.Layer: the game has no screen layer "nope"`},
		{"get", []goscript.Value{goscript.String("map"), goscript.Int(0)}, `screen.LayerParam: screen layer "map" has no effect`},
		{"get", []goscript.Value{goscript.String("menus"), goscript.Int(4)}, "screen.LayerParam: param 4 is not in 0..3"},
		{"hideUnknown", nil, `screen.SetLayerVisible: the game has no screen layer "nope"`},
		{"resetUnknown", nil, `screen.ResetLayer: the game has no screen layer "nope"`},
		{"clearNone", nil, `screen.SetLayerClear: screen layer "map" has no effect`},
	}
	for _, tt := range tests {
		if _, err := te.call(t, m, tt.fn, tt.args...); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.fn, err, tt.want)
		}
	}
	ctx, f := te.ctx(), m.Func("grow")
	run := func() {
		te.rt.begin(ctx)
		_, err := f.Call(nil, nil)
		te.rt.end()
		if err != nil {
			t.Fatal(err)
		}
	}
	run()
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocs per call, want 0", n)
	}
}

// TestScreenPost: scripts switch and change the post effects by name.
func TestScreenPost(t *testing.T) {
	te := newTestEngineConfig(t, nil, func(cfg *game.Config) {
		cfg.Post = []game.PostEffect{{Name: "bloom", Bloom: &render.BloomOptions{Strength: 0.5}}}
	})
	m := te.load(t, `
func change() {
	screen.SetPostParam("bloom", 1, screen.PostParam("bloom", 1) + 1)
	screen.SetPost("bloom", !screen.PostOn("bloom"))
}
func unknown() { screen.SetPost("crt", true) }
func param() { return screen.PostParam("bloom", 4) }
`)
	if _, err := te.call(t, m, "change"); err != nil {
		t.Fatal(err)
	}
	if te.e.PostOn("bloom") || te.e.PostParam("bloom", 1) != 1.5 {
		t.Errorf("on %v, strength %v", te.e.PostOn("bloom"), te.e.PostParam("bloom", 1))
	}
	for fn, want := range map[string]string{
		"unknown": `screen.SetPost: the game has no post effect "crt"`,
		"param":   "screen.PostParam: param 4 is not in 0..3",
	} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", fn, err, want)
		}
	}
}
