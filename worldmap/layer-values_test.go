package worldmap

import (
	"image/color"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestInstalledRoomValues: a room's values win field by field, setters change
// the world's value below them, and leaving the room shows that.
func TestInstalledRoomValues(t *testing.T) {
	var layers render.LayerConfig
	var groups render.GroupConfig
	in, err := Install(loadWorld(t, world), &layers, &groups) // fog: params 0.5, clear #ff000080
	if err != nil {
		t.Fatal(err)
	}
	fog, _ := in.Group("fog")
	want := func(when string, param float32, clear color.RGBA) {
		t.Helper()
		if o := groups.Options(fog); o.Params[0] != param || o.Clear != clear {
			t.Errorf("%s: param %v, clear %v, want %v and %v", when, o.Params[0], o.Clear, param, clear)
		}
	}
	red, blue, green := color.RGBA{R: 128, A: 128}, color.RGBA{B: 255, A: 255}, color.RGBA{G: 255, A: 255}
	dark := map[string]worldfile.RoomEffect{"fog": {Clear: "#0000ff"}}

	in.SetRoom(dark)
	want("the room's clear", 0.5, blue)
	in.SetParam("fog", 0, 2)
	in.SetClear("fog", gfx.RGBA(0, 255, 0, 255))
	want("set in the room", 2, blue)
	if c, ok := in.Clear("fog"); !ok || c != gfx.RGBA(0, 255, 0, 255) {
		t.Errorf("Clear = %v, %v, want the world's", c, ok)
	}
	in.SetRoom(nil)
	want("left the room", 2, green)

	params := [4]float32{7}
	in.SetRoom(map[string]worldfile.RoomEffect{"fog": {Params: &params}, "back": {Clear: "#000000"}, "nope": {}})
	want("the room's params", 7, green)
	if v, _ := in.Param("fog", 0); v != 2 {
		t.Errorf("Param = %v, want the world's 2", v)
	}
	in.Reset()
	want("reset in the room", 7, red)
	in.SetRoom(nil)
	want("reset, then left", 0.5, red)

	// ResetLayer takes back what a game wrote into the group, too.
	o := groups.Options(fog)
	o.Params[0], o.Blend = 9, render.BlendNormal
	groups.Set(fog, o)
	in.SetVisible("fog", false)
	if !in.ResetLayer("fog") || !in.Visible("fog") || groups.Options(fog).Blend != render.BlendMultiply {
		t.Error("ResetLayer kept a change")
	}
	want("ResetLayer", 0.5, red)

	// A setter writes over what a game wrote into the group, also with the
	// value the world has already.
	o = groups.Options(fog)
	o.Params[0] = 9
	groups.Set(fog, o)
	in.SetParam("fog", 0, 0.5)
	want("set over the group", 0.5, red)

	for _, id := range []string{"back", "nope"} {
		_, param := in.Param(id, 0)
		_, clear := in.Clear(id)
		if param || clear || in.SetParam(id, 0, 1) || in.SetClear(id, 0) {
			t.Errorf("%s has an effect", id)
		}
	}
	if in.ResetLayer("nope") || !in.ResetLayer("back") {
		t.Error("ResetLayer: want false for an unknown layer only")
	}

	if n := testing.AllocsPerRun(50, func() {
		in.SetRoom(dark)
		in.SetParam("fog", 1, 3)
		in.SetClear("fog", gfx.RGBA(0, 255, 0, 255))
		in.SetRoom(nil)
		in.ResetLayer("fog")
	}); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
	in.Uninstall()
	in.SetRoom(dark) // nothing left to show it on
}
