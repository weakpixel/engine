package editor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// Points inside the rooms of worldText and outside of every room.
var (
	inStart = gfx.Vec2{X: -32, Y: 48}
	inLoft  = gfx.Vec2{X: 16, Y: 16}
	noRoom  = gfx.Vec2{X: 100, Y: 100}
)

// multiFixture is the overview of worldText with several rooms selectable.
func multiFixture(t *testing.T) *fixture {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.s.SetRoomMultiSelect(true)
	f.update()
	f.unzoom()
	return f
}

func (f *fixture) wantRooms(rooms ...string) {
	f.t.Helper()
	if got := f.s.world.selectedRooms; !slices.Equal(got, rooms) {
		f.t.Fatalf("selected rooms %q, want %q", got, rooms)
	}
	evs := eventsOf[RoomSelection](f)
	if len(evs) == 0 {
		f.t.Fatal("no RoomSelection")
	}
	last, single := evs[len(evs)-1], ""
	if len(rooms) == 1 {
		single = rooms[0]
	}
	if !slices.Equal(last.Rooms, rooms) || last.Room != single {
		f.t.Fatalf("reported %+v, want %q", last, rooms)
	}
}

func TestRoomMultiSelect(t *testing.T) {
	for _, mod := range []input.Key{input.KeyShiftLeft, input.KeyControlLeft, input.KeyMetaLeft} {
		t.Run(fmt.Sprint("modifier ", mod), func(t *testing.T) {
			f := multiFixture(t)
			f.clickWorld(inStart)
			f.keys(mod)
			f.clickWorld(inLoft)
			f.wantRooms("start", "loft")
			f.clickWorld(noRoom) // keeps the selection
			f.wantRooms("start", "loft")
			f.clickWorld(inStart)
			f.wantRooms("loft")
			f.clickWorld(inStart) // two clicks with a modifier open no room
			f.wantRooms("loft", "start")
			if o := eventsOf[RoomOpen](f); len(o) != 0 {
				t.Errorf("opened %v", o)
			}
		})
	}
	t.Run("a click selects one of the selected rooms", func(t *testing.T) {
		f := multiFixture(t)
		f.dragWorld(noRoom, gfx.Vec2{X: -10, Y: 10})
		f.wantRooms("start", "loft")
		f.clickWorld(inLoft)
		f.wantRooms("loft")
		f.clickWorld(noRoom)
		f.wantRooms()
	})
	t.Run("box", func(t *testing.T) {
		f := multiFixture(t)
		f.dragWorld(noRoom, gfx.Vec2{X: 10, Y: 10})
		f.wantRooms("loft")
		f.keys(input.KeyShiftLeft)
		f.dragWorld(gfx.Vec2{X: -80, Y: 100}, gfx.Vec2{X: -40, Y: 40})
		f.wantRooms("loft", "start")
	})
	t.Run("a text without a selected room", func(t *testing.T) {
		f := multiFixture(t)
		f.dragWorld(noRoom, gfx.Vec2{X: -10, Y: 10})
		f.apply(strings.Replace(worldText(startAt, "[0]"), `"id":"loft"`, `"id":"attic"`, 1))
		f.wantRooms("start")
	})
	t.Run("off", func(t *testing.T) {
		f := multiFixture(t)
		f.dragWorld(noRoom, gfx.Vec2{X: -10, Y: 10})
		f.s.SetRoomMultiSelect(false)
		f.wantRooms("loft")
		f.keys(input.KeyShiftLeft)
		f.clickWorld(inStart)
		f.wantRooms("start")
	})
	t.Run("only a single room has handles", func(t *testing.T) {
		f := multiFixture(t)
		f.clickWorld(inStart)
		edge := f.s.windowRect(f.s.Rooms()[0].Rect()).Min
		if _, _, ok := f.s.roomHandleAt(edge); !ok {
			t.Error("a single selected room has no handle")
		}
		f.keys(input.KeyShiftLeft)
		f.clickWorld(inLoft)
		if _, _, ok := f.s.roomHandleAt(edge); ok {
			t.Error("one of two selected rooms has a handle")
		}
	})
}

func TestMoveSelectedRooms(t *testing.T) {
	f := multiFixture(t)
	f.dragWorld(noRoom, gfx.Vec2{X: -10, Y: 10})
	f.dragWorld(inStart, inStart.Add(gfx.Vec2{X: 17, Y: -9})) // snaps to 16, -8
	want := RoomsMove{Moves: []RoomMove{{Room: "start", X: -48, Y: 24}, {Room: "loft", X: 16, Y: -8}}}
	got := eventsOf[RoomsMove](f)
	if len(got) != 1 || !slices.Equal(got[0].Moves, want.Moves) || len(eventsOf[RoomMove](f)) != 0 {
		t.Fatalf("moves %v and %v, want one %v", got, eventsOf[RoomMove](f), want)
	}
	for _, m := range want.Moves {
		if p := f.mapPos(m.Room); p != (gfx.Vec2{X: m.X, Y: m.Y}) {
			t.Errorf("the map of %s is at %v", m.Room, p)
		}
	}
	f.wantRooms("start", "loft")
}

// TestGroupFreePlace: the closest place of a group whose rooms keep their
// distance to each other.
func TestGroupFreePlace(t *testing.T) {
	room := func(id string, x, y float32) Room {
		return Room{ID: id, Position: gfx.Vec2{X: x, Y: y}, Size: gfx.Vec2{X: 10, Y: 10}}
	}
	group := []Room{room("a", 0, 0), room("b", 20, 0)}
	for _, tc := range []struct {
		name       string
		others     []Room
		want, free gfx.Vec2
	}{
		{"over its own old places", nil, gfx.Vec2{X: 15}, gfx.Vec2{X: 15}},
		{"the grabbed room is stopped", []Room{room("o", 0, 50)}, gfx.Vec2{Y: 42}, gfx.Vec2{Y: 40}},
		{"another room is stopped", []Room{room("o", 20, 50)}, gfx.Vec2{Y: 42}, gfx.Vec2{Y: 40}},
		{"a room fits between the two", []Room{room("o", 10, 50)}, gfx.Vec2{Y: 50}, gfx.Vec2{Y: 50}},
		{"the other room fits beside too", []Room{room("o", 0, 50), room("p", 20, 40)}, gfx.Vec2{Y: 42}, gfx.Vec2{X: -10, Y: 42}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &worldView{rooms: append(slices.Clone(group), tc.others...)}
			if got := w.freePlace(group, tc.want); got != tc.free {
				t.Errorf("free place %v, want %v", got, tc.free)
			}
		})
	}
}

// BenchmarkGroupFreePlace is one tick of a drag of half of 200 rooms over the
// others, whose borders do not line up.
func BenchmarkGroupFreePlace(b *testing.B) {
	w := &worldView{}
	for i := range 200 {
		w.rooms = append(w.rooms, Room{ID: fmt.Sprint(i),
			Position: gfx.Vec2{X: float32(i%20*100 + i*7%13), Y: float32(i/20*100 + i*5%11)}, Size: gfx.Vec2{X: 80, Y: 80}})
	}
	for b.Loop() {
		w.freePlace(w.rooms[:100], gfx.Vec2{X: 130, Y: 530})
	}
}
