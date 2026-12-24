package scriptgame

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/room"
	"github.com/weakpixel/engine/script"
)

const scrollGame = `package main

func main() {
	engine.Resolution(64, 64)
	engine.Rooms(engine.RoomConfig{
		OnLoad:   engine.Func("global/lib/rooms", "Load"),
		OnUnload: engine.Func("global/lib/rooms", "Unload"),
		OnEnter:  engine.Func("global/lib/rooms", "Enter"),
		OnLeave:  engine.Func("global/lib/rooms", "Leave"),
	})
	engine.Behaviors(engine.Simulate)
	engine.StartWorld("strip/strip.world.json", "", "")
}
`

const scrollRooms = `package rooms

func Load(id string)                 { print("load", id) }
func Unload(id string)               { print("unload", id) }
func Enter(from, to, spawn string)   { print("enter", to) }
func Leave(from, to string)          { print("leave", from) }
`

// scrollHero walks right to x 330 and back to 60.
const scrollHero = `package behavior

var step = 4.0

func Update(self, dt) {
	x := self.Transform.Pos.X
	if x >= 330 {
		step = -4.0
	}
	if step < 0 && x <= 60 {
		if step != 0.0 {
			print("home", room.Current().ID(), room.Of(self) == room.Current(), room.Scrolled())
		}
		step = 0.0
	}
	self.Transform.Pos.X = x + step
}

func RoomEnter(self, from) { print("hero enters", room.Room(), "from", from) }
func RoomLeave(self, to) { print("hero leaves for", to) }
`

const scrollLamp = `package behavior

func RoomEnter(self, from) { print("lamp of", room.Of(self).ID(), "on, from", from) }
func RoomLeave(self, to) { print("lamp off, to", to) }
`

func scrollObject(id string, x int, more string) string {
	return fmt.Sprintf(`{"id":%q,"components":{"Transform":{"Pos":{"X":%d,"Y":32},"Rot":0,"Scale":{"X":1,"Y":1}},%s}}`, id, x, more)
}

func scrollRoom(id string, x int, objects ...string) string {
	return fmt.Sprintf(`{"id":%q,"position":{"x":%d,"y":0},"size":{"x":128,"y":64},"objects":[%s]}`, id, x, strings.Join(objects, ","))
}

// TestScrollThroughRooms is a game of scripts alone whose hero walks through
// three rooms with open borders and back: one hero, no transition, every
// moment once and in order, and the behaviors hear of it.
func TestScrollThroughRooms(t *testing.T) {
	files := fstest.MapFS{
		"global/lib/rooms/rooms.gs": {Data: []byte(scrollRooms)},
		"global/hero.gs":            {Data: []byte(scrollHero)},
		"global/lamp.gs":            {Data: []byte(scrollLamp)},
		"strip/strip.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"a","borders":"open","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[` + strings.Join([]string{
			scrollRoom("a", 0, scrollObject("hero", 60, `"RoomTraveler":{},"CameraTarget":{},"Script":{"File":"global/hero.gs"}`)),
			scrollRoom("b", 128, scrollObject("lamp", 64, `"Script":{"File":"global/lamp.gs"}`)),
			scrollRoom("c", 256),
		}, ",") + `]}`)},
	}
	g, err := Load("game.gs", []byte(scrollGame))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{}, files)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	cfg.OnAssetError = func(err error) { t.Error(err) }
	e := game.New(cfg)
	t.Cleanup(e.Close)
	var out strings.Builder
	g.Setup(e, script.Config{Output: &out, OnError: func(err error) { t.Fatal(err) }})
	g.Start(e)
	rooms := ecs.GetResource[room.Rooms](e.World())
	gametest.StepUntil(t, e, 120, "the first room", func() bool { return rooms.Current() != nil && !rooms.Busy() })
	last, jumped := e.Camera().Pos, float32(0)
	gametest.StepUntil(t, e, 400, "the hero to be home", func() bool {
		if rooms.Busy() {
			t.Fatal("a transition ran")
		}
		d := e.Camera().Pos.Sub(last)
		last, jumped = e.Camera().Pos, max(jumped, d.X, -d.X)
		return strings.Contains(out.String(), "home")
	})
	if jumped > 4.1 {
		t.Errorf("the camera moved %v units in a tick, the hero moves 4", jumped)
	}
	n := 0
	for range ecs.NewView2[gfx.Transform, room.Traveler](e.World()).Each() {
		n++
	}
	if n != 1 {
		t.Errorf("%d heroes", n)
	}
	want := []string{
		"load a", "enter a", "load b", "hero enters a from ",
		"leave a", "enter b", "hero leaves for b", "lamp of b on, from a", "hero enters b from a", "load c",
		"leave b", "enter c", "lamp off, to c", "hero leaves for c", "hero enters c from b",
	}
	got := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, w := range want {
		if !slices.Contains(got, w) && !slices.Contains(got, strings.TrimSpace(w)) {
			t.Errorf("output lacks %q", w)
		}
	}
	if last := got[len(got)-1]; last != "home a true true" {
		t.Errorf("last line %q", last)
	}
	if t.Failed() {
		t.Log(out.String())
	}
}

// TestScrollWithoutRoomsCall is a game whose main does not call engine.Rooms:
// the hero still walks into the next room and the camera follows.
func TestScrollWithoutRoomsCall(t *testing.T) {
	files := fstest.MapFS{
		"global/hero.gs": {Data: []byte("package behavior\n\nfunc Update(self, dt) { self.Transform.Pos.X = self.Transform.Pos.X + 2.0 }\n")},
		"strip/strip.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"a","borders":"open","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[` + strings.Join([]string{
			scrollRoom("a", 0, scrollObject("hero", 60, `"RoomTraveler":{},"CameraTarget":{},"Script":{"File":"global/hero.gs"}`)),
			scrollRoom("b", 128),
			scrollRoom("c", 256),
		}, ",") + `]}`)},
	}
	g, err := Load("game.gs", []byte(`package main

func main() {
	engine.Resolution(64, 64)
	engine.Behaviors(engine.Simulate)
	engine.StartWorld("strip/strip.world.json", "", "")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{}, files)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	cfg.OnAssetError = func(err error) { t.Error(err) }
	e := game.New(cfg)
	t.Cleanup(e.Close)
	g.Setup(e, script.Config{OnError: func(err error) { t.Fatal(err) }})
	g.Start(e)
	rooms := ecs.GetResource[room.Rooms](e.World())
	gametest.StepUntil(t, e, 300, "the hero to reach the next room", func() bool { return rooms.Room() == "b" })
	if x := e.Camera().Pos.X; x < 128 {
		t.Errorf("the camera is at x %v, not with the hero in the next room", x)
	}
}
