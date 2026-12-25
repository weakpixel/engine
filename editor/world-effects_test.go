package editor

import (
	"strings"
	"testing"
)

// TestWorldRoomEffects: the open room shows its own effect values, an edit of
// them shows without a new spawn, and the neighbors and the overview keep the
// world's.
func TestWorldRoomEffects(t *testing.T) {
	text := strings.Replace(worldText(startAt, "[0]"), `{"id":"actors","kind":"objects"}`,
		`{"id":"actors","kind":"objects","effect":{"clear":"#ffffff"}}`, 1)
	// The neighbor always has values of its own.
	text = strings.Replace(text, `{"id":"loft",`, `{"id":"loft","effects":{"actors":{"clear":"#400000"}},`, 1)
	with := func(clear string) string {
		return strings.Replace(text, `{"id":"start",`, `{"id":"start","effects":{"actors":{"clear":"`+clear+`"}},`, 1)
	}
	red := func(f *fixture) uint8 {
		t.Helper()
		g, ok := f.e.WorldLayerGroup("actors")
		if !ok {
			t.Fatal("actors has no group")
		}
		return f.e.Groups().Options(g).Clear.R
	}
	want := func(f *fixture, when string, r uint8) {
		t.Helper()
		if got := red(f); got != r {
			t.Errorf("%s: clear.R = %#x, want %#x", when, got, r)
		}
	}

	f := worldFixture(t, "w.world.json#start", with("#100000"))
	want(f, "opened", 0x10)
	spawned := f.s.world.maps["start"].room
	f.apply(with("#200000"))
	f.settleRooms()
	f.update()
	want(f, "another color", 0x20)
	f.apply(text)
	f.settleRooms()
	f.update()
	want(f, "removed", 0xff)
	f.apply(with("#100000"))
	f.settleRooms()
	f.update()
	if f.s.world.maps["start"].room != spawned {
		t.Error("an edit of the values spawned the map again")
	}

	// Painting spawns or reloads the open room: a neighbor does not take over.
	f.apply(strings.Replace(with("#100000"), `"width":2,"height":1,"tiles":[0,1]`, `"width":1,"height":1,"tiles":[0]`, 1))
	f.settleRooms()
	f.update()
	want(f, "the open room spawned again", 0x10)

	f.s.Play()
	f.update()
	want(f, "Play", 0x10)
	f.e.ApplyRoomEffects(f.s.world.maps["loft"].room)
	want(f, "the game picked the loft", 0x40)
	f.s.Stop()
	f.settleRooms()
	f.update()
	want(f, "Stop", 0x10)

	want(worldFixture(t, "w.world.json", with("#100000")), "overview", 0xff)
}

// TestWorldRoomOnlyEffect: an effect that only the open room has comes and
// goes with an edit, and Stop takes back what a script changed.
func TestWorldRoomOnlyEffect(t *testing.T) {
	text := worldText(startAt, "[0]")
	own := strings.Replace(text, `{"id":"start",`, `{"id":"start","effects":{"actors":{"params":[1,0,0,0]}},`, 1)
	f := worldFixture(t, "w.world.json#start", text)
	set := func(text string) {
		f.apply(text)
		f.settleRooms()
		f.update()
	}
	if f.e.RoomLayerEffect("actors") {
		t.Fatal("an effect before the edit")
	}
	set(own)
	if !f.e.RoomLayerEffect("actors") || f.e.RoomLayerParam("actors", 0) != 1 {
		t.Fatal("the open room does not show its effect")
	}
	f.s.Play()
	f.update()
	f.e.SetRoomLayerParam("actors", 0, 9)
	f.s.Stop()
	f.settleRooms()
	f.update()
	if got := f.e.RoomLayerParam("actors", 0); got != 1 {
		t.Errorf("param %v after Stop, want 1", got)
	}
	set(text)
	if f.e.RoomLayerEffect("actors") {
		t.Error("the effect stays after it was removed")
	}
}
