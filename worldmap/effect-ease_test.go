package worldmap

import (
	"image/color"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestEaseRoom: params and clear color move to the room's within the time,
// follow a setter on the way and turn back from where they are.
func TestEaseRoom(t *testing.T) {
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
	params := [4]float32{4.5}
	room := map[string]worldfile.RoomEffect{"fog": {Params: &params, Clear: "#0000ff80"}}
	red, blue, half := color.RGBA{R: 128, A: 128}, color.RGBA{B: 128, A: 128}, color.RGBA{R: 64, B: 64, A: 128}

	in.EaseRoom(room, 1)
	want("at the start", 0.5, red)
	in.Advance(0.5)
	want("halfway", 2.5, half)
	if v, _ := in.RoomParam("fog", 0); v != 4.5 {
		t.Errorf("RoomParam = %v on the way, want the room's 4.5", v)
	}
	in.SetRoomParam("fog", 0, 8.5)
	want("set on the way", 4.5, half)
	in.SetRoom(room, false)
	in.EaseRoom(nil, 1)
	want("turned back", 4.5, half)
	in.Advance(0.5)
	in.Advance(0.75)
	want("back", 0.5, red)

	in.EaseRoom(room, 1)
	in.Advance(0.5)
	in.SetRoom(room, true)
	want("applied at once", 4.5, blue)
	in.EaseRoom(nil, 1)
	in.Reset()
	want("reset", 0.5, red)

	if n := testing.AllocsPerRun(50, func() { in.EaseRoom(room, 1); in.Advance(0.5); in.EaseRoom(nil, 1); in.Advance(2) }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
}

func TestEaseStep(t *testing.T) {
	shader := loadWorld(t, ownWorld).Effects[2]
	off := look{off: true}
	dark := look{blend: render.BlendMultiply, clear: gfx.RGBA(55, 55, 55, 255)}
	tint := look{clear: gfx.RGBA(200, 0, 0, 100)}
	fog := look{shader: shader, params: [4]float32{1}}
	glows := func(l look, g render.Glow) look { l.glow = g; return l }
	for _, tt := range []struct {
		name           string
		from, to, want look
	}{
		{"glow comes", look{}, glows(look{}, render.Glow{Threshold: 0.5, Strength: 2, Radius: 1}), glows(look{}, render.Glow{Threshold: 0.5, Strength: 1, Radius: 1})},
		{"glow goes with its effect", glows(look{}, render.Glow{Threshold: 0.5, Strength: 2, Radius: 1}), off, glows(look{}, render.Glow{Threshold: 0.5, Strength: 1, Radius: 1})},
		{"glow changes", glows(look{}, render.Glow{Threshold: 0, Strength: 1, Radius: 1}), glows(look{}, render.Glow{Threshold: 1, Strength: 3, Radius: 2}), glows(look{}, render.Glow{Threshold: 0.5, Strength: 2, Radius: 1.5})},
		{"darkness comes", off, dark, look{blend: render.BlendMultiply, clear: gfx.RGBA(155, 155, 155, 255)}},
		{"darkness goes", dark, off, look{blend: render.BlendMultiply, clear: gfx.RGBA(155, 155, 155, 255)}},
		{"tint comes", off, tint, look{clear: gfx.RGBA(200, 0, 0, 50)}},
		{"tint goes", tint, off, look{clear: gfx.RGBA(200, 0, 0, 50)}},
		{"shader comes", off, fog, fog},
		{"shader goes", fog, off, off},
		{"another shader", tint, fog, fog},
		{"another blend", dark, tint, tint},
		{"never", off, off, off},
	} {
		e := ease{from: tt.from, left: 1, total: 2}
		if got := e.step(tt.to); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
