package worldmap

import (
	"image/color"
	"strings"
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

	in.SetRoom(dark, true)
	want("the room's clear", 0.5, blue)
	in.SetParam("fog", 0, 2)
	in.SetClear("fog", gfx.RGBA(0, 255, 0, 255))
	want("set in the room", 2, blue)
	if c, ok := in.Clear("fog"); !ok || c != gfx.RGBA(0, 255, 0, 255) {
		t.Errorf("Clear = %v, %v, want the world's", c, ok)
	}
	in.SetRoom(nil, true)
	want("left the room", 2, green)

	params := [4]float32{7}
	in.SetRoom(map[string]worldfile.RoomEffect{"fog": {Params: &params}, "back": {Clear: "#000000"}, "nope": {}}, true)
	want("the room's params", 7, green)
	if v, _ := in.Param("fog", 0); v != 2 {
		t.Errorf("Param = %v, want the world's 2", v)
	}
	in.Reset()
	want("reset in the room", 7, red)
	in.SetRoom(nil, true)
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
		in.SetRoom(dark, true)
		in.SetParam("fog", 1, 3)
		in.SetClear("fog", gfx.RGBA(0, 255, 0, 255))
		in.SetRoom(nil, true)
		in.ResetLayer("fog")
	}); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
	in.Uninstall()
	in.SetRoom(dark, true) // nothing left to show it on
}

// ownWorld is world with rooms that have effects of their own: b gives the
// layer actors one and turns fog's off, c gives fog another shader.
var ownWorld = strings.Replace(world, `"rooms":[`, `"rooms":[
	{"id":"b","position":{"x":8,"y":0},"size":{"x":8,"y":8},"objects":[],"effects":{
		"actors":{"shader":"fx/fog.kage","params":[3,0,0,0],"blend":"additive","sampleBelow":true},"fog":{"off":true}}},
	{"id":"c","position":{"x":16,"y":0},"size":{"x":8,"y":8},"objects":[],"effects":{"fog":{"shader":"fx/fog.kage","blend":"normal"}}},
	{"id":"d","position":{"x":24,"y":0},"size":{"x":8,"y":8},"objects":[],"effects":{"back":{"off":true},"fog":{"shader":""}}},`, 1)

// installOwn installs ownWorld and returns how to enter a room of it.
func installOwn(t *testing.T) (in *Installed, groups *render.GroupConfig, w *World, enter func(room string, entered bool)) {
	t.Helper()
	w, groups = loadWorld(t, ownWorld), &render.GroupConfig{}
	in, err := Install(w, &render.LayerConfig{}, groups)
	if err != nil {
		t.Fatal(err)
	}
	return in, groups, w, func(room string, entered bool) {
		t.Helper()
		r, err := w.File.Room(room)
		if err != nil {
			t.Fatal(err)
		}
		in.SetRoom(r.Effects, entered)
	}
}

// TestInstalledRoomEffects: a room gives a layer an effect the world has not,
// turns the world's off, or shows another shader, and the next room shows the
// world's again.
func TestInstalledRoomEffects(t *testing.T) {
	in, groups, w, enter := installOwn(t)
	if groups.Len() != 2 || !groups.Free(0, 99) || groups.Free(100, 199) {
		t.Fatalf("%d groups, want those of actors and fog", groups.Len())
	}
	actors := func() render.GroupOptions { return groups.Options(in.anyEffect("actors").id) }
	fog := func() render.GroupOptions { return groups.Options(in.anyEffect("fog").id) }
	atStart := fog()
	if !actors().Off || atStart.Off {
		t.Fatalf("at the start: actors %+v, fog %+v", actors(), atStart)
	}
	if _, ok := in.Group("actors"); ok || in.SetParam("actors", 0, 1) {
		t.Error("an effect that only rooms have is the world's")
	}

	enter("b", true)
	want := render.GroupOptions{From: 100, To: 199, Shader: w.Effects[2], Params: [4]float32{3}, Blend: render.BlendAdditive, SampleBelow: true, ShadeEmpty: true}
	if want.Shader.IsZero() || actors() != want || !fog().Off {
		t.Errorf("in b: actors %+v, want %+v; fog off %v", actors(), want, fog().Off)
	}

	// The world's params are for the world's shader.
	in.SetParam("fog", 1, 2)
	enter("c", true)
	if o := fog(); !actors().Off || o.Off || o.Shader.IsZero() || o.Params != [4]float32{} || o.Blend != render.BlendNormal || o.Clear != atStart.Clear {
		t.Errorf("in c: actors off %v, fog %+v", actors().Off, o)
	}
	enter("d", true)
	if o := fog(); !o.Shader.IsZero() || o.Blend != render.BlendMultiply {
		t.Errorf("in d: fog %+v, want no shader", o)
	}
	enter("a", true)
	atStart.Params[1] = 2
	if fog() != atStart || !actors().Off {
		t.Errorf("in a: fog %+v, want %+v", fog(), atStart)
	}

	if n := testing.AllocsPerRun(50, func() { in.SetRoom(w.File.Rooms[0].Effects, true); in.SetRoom(nil, true) }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
}

// TestInstalledRoomParams: a change in the active room shows over the room's
// and the world's effect, leaves the world's value alone and ends with the
// room.
func TestInstalledRoomParams(t *testing.T) {
	in, groups, _, enter := installOwn(t)
	param := func(id string) float32 { return groups.Options(in.anyEffect(id).id).Params[0] }

	if in.SetRoomParam("actors", 0, 1) || in.SetRoomClear("nope", 0) || in.SetRoomParam("back", 0, 1) {
		t.Error("changed a layer without an effect")
	}
	// Over the world's effect.
	if !in.SetRoomParam("fog", 0, 4) || param("fog") != 4 {
		t.Errorf("fog shows %v, want 4", param("fog"))
	}
	if v, _ := in.Param("fog", 0); v != 0.5 {
		t.Errorf("the world's value is %v, want 0.5", v)
	}
	blue := gfx.RGBA(0, 0, 255, 255)
	in.SetRoomClear("fog", blue)
	if c, ok := in.RoomClear("fog"); !ok || c != blue {
		t.Errorf("RoomClear %v, %v", c, ok)
	}

	// Over the room's own.
	enter("b", true)
	if in.SetRoomParam("fog", 0, 1) {
		t.Error("changed an effect that the room turned off")
	}
	in.SetRoomParam("actors", 1, 7)
	if v, _ := in.RoomParam("actors", 0); v != 3 || groups.Options(in.anyEffect("actors").id).Params != [4]float32{3, 7} {
		t.Errorf("Params.x %v, want the room's 3 kept", v)
	}
	enter("b", false) // shown again, not entered
	if v, _ := in.RoomParam("actors", 1); v != 7 {
		t.Errorf("Params.y %v after the room was shown again, want 7", v)
	}
	in.ResetLayer("actors")
	if v, _ := in.RoomParam("actors", 1); v != 0 {
		t.Errorf("Params.y %v after ResetLayer, want 0", v)
	}
	in.SetRoomParam("actors", 1, 7)
	enter("b", true)
	if v, _ := in.RoomParam("actors", 1); v != 0 {
		t.Errorf("Params.y %v after entering again, want 0", v)
	}

	enter("a", true)
	if param("fog") != 0.5 {
		t.Errorf("fog shows %v in the next room, want 0.5", param("fog"))
	}
	if n := testing.AllocsPerRun(50, func() { in.SetRoomParam("fog", 0, 4); in.SetRoomClear("fog", blue); in.RoomParam("fog", 0) }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
}

// TestUpdateRoomEffects: a reload adds and removes the groups that only rooms
// need.
func TestUpdateRoomEffects(t *testing.T) {
	var groups render.GroupConfig
	in, err := Install(loadWorld(t, world), nil, &groups)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		doc    string
		groups int
	}{{ownWorld, 2}, {world, 1}} {
		if ok, err := in.Update(loadWorld(t, step.doc)); !ok || err != nil || groups.Len() != step.groups {
			t.Errorf("Update = %v, %v; %d groups, want %d", ok, err, groups.Len(), step.groups)
		}
	}
}

// TestUpdateEffectRange: a reload gives an effect the layers from its
// effectFrom on, also those another effect had before, and a group of the
// game on one of them is an error that changes nothing.
func TestUpdateEffectRange(t *testing.T) {
	const fogLayer, actors = `{"id":"fog",`, `{"id":"actors","kind":"objects","ySort":true}`
	over := strings.Replace(world, fogLayer, fogLayer+`"effectFrom":"back",`, 1)
	single := strings.Replace(world, actors, `{"id":"actors","kind":"objects","effectFrom":"back","effect":{}}`, 1)
	var groups render.GroupConfig
	in, err := Install(loadWorld(t, single), nil, &groups)
	if err != nil {
		t.Fatal(err)
	}
	want := func(when, id string, from, to int16, n int) {
		t.Helper()
		g, ok := in.Group(id)
		if o := groups.Options(g); !ok || o.From != from || o.To != to || groups.Len() != n {
			t.Errorf("%s: %s covers %d..%d, %d groups; want %d..%d and %d", when, id, o.From, o.To, groups.Len(), from, to, n)
		}
	}
	want("installed", "actors", 0, 199, 2)
	update := func(doc string) error {
		ok, err := in.Update(loadWorld(t, doc))
		if ok != (err == nil) {
			t.Errorf("Update = %v, %v", ok, err)
		}
		return err
	}
	if err := update(over); err != nil {
		t.Fatal(err)
	}
	want("another layer takes them", "fog", 0, 299, 1)
	if err := update(world); err != nil {
		t.Fatal(err)
	}
	want("alone again", "fog", 200, 299, 1)

	groups.Add(render.GroupOptions{From: 50, To: 60})
	if err := update(over); err == nil || !strings.Contains(err.Error(), "layers[fog].effect: band 0..299 overlaps a layer group of the game") {
		t.Errorf("over a group of the game: %v", err)
	}
	want("refused", "fog", 200, 299, 2)
}
