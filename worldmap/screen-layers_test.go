package worldmap

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

func noShader(string) gfx.ShaderHandle { return gfx.ShaderHandle{} }

// TestScreenLayersStayClearOfWorlds: the most screen layers fit into int16 and
// start above the last layer a world can have.
func TestScreenLayersStayClearOfWorlds(t *testing.T) {
	var ids []string
	var layers []ScreenLayer
	for i := range MaxLayers {
		ids = append(ids, fmt.Sprint(i))
	}
	for i := range MaxScreenLayers {
		layers = append(layers, ScreenLayer{ID: fmt.Sprint(i), Effect: &worldfile.Effect{}})
	}
	_, lastOfWorld := bandOf(NewLayerTable(ids...), MaxLayers-1)
	in := InstallScreenLayers(layers, &render.LayerConfig{}, &render.GroupConfig{}, noShader)
	first, _ := bandOf(in.Table(), 0)
	if first != lastOfWorld+1 {
		t.Errorf("screen layers start at %d, worlds end at %d", first, lastOfWorld)
	}
	if end := ScreenBase + MaxScreenLayers*Stride; end > math.MaxInt16 {
		t.Errorf("the last screen layer ends at %d", end)
	}
}

func TestInstallScreenLayers(t *testing.T) {
	cfg, groups := &render.LayerConfig{}, &render.GroupConfig{}
	in := InstallScreenLayers([]ScreenLayer{{ID: "a"}, {ID: "b", Effect: &worldfile.Effect{Params: [4]float32{1}}}}, cfg, groups, noShader)
	if _, ok := in.Group("a"); ok {
		t.Error("a has a group")
	}
	g, ok := in.Group("b")
	if o := groups.Options(g); !ok || o.From != 10100 || o.To != 10199 || o.Params[0] != 1 {
		t.Fatalf("group of b: %+v", o)
	}
	in.SetVisible("b", false)
	if in.Visible("b") || !in.Visible("a") || !cfg.HiddenBy(10199, render.HideGame) || cfg.HiddenBy(100, render.HideGame) {
		t.Error("hiding b hid something else")
	}
	o := groups.Options(g)
	o.Params[0] = 5
	groups.Set(g, o)
	in.Reset()
	if !in.Visible("b") || groups.Options(g).Params[0] != 1 {
		t.Error("Reset did not take the changes back")
	}
}

func TestCheckScreenLayers(t *testing.T) {
	err := CheckScreenLayers([]ScreenLayer{{}, {ID: "a"}, {ID: "a", Effect: &worldfile.Effect{Blend: "x"}}})
	for _, want := range []string{"screen layer 0: the id is missing", `"a": duplicate id`, `"a": effect: blend: unknown blend "x"`} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want %q", err, want)
		}
	}
	if err := CheckScreenLayers(make([]ScreenLayer, MaxScreenLayers+1)); !strings.Contains(err.Error(), "101 screen layers") {
		t.Errorf("error %v", err)
	}
}
