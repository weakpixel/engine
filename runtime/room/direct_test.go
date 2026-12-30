package room

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

const townKey = "town/town.world.json"

// directHero is a traveler record at (x, y) on the layer actors.
func directHero(x, y float32) string {
	return `{"id":"hero","layer":"actors","components":{` + transform(x, y) + `,"RoomTraveler":{}}}`
}

// directFiles is a town whose hero is placed in square, its default room, and
// the caves of worldFiles, which have no hero at all.
func directFiles() fstest.MapFS {
	files := worldFiles()
	files[townKey] = worldDoc(`[{"id":"back","kind":"objects"},{"id":"actors","kind":"objects"}]`, "square",
		worldRoom("square", 0, 0, 64, 64, directHero(20, 20), spawnDoc(8, 8, "gate")),
		worldRoom("inn", 200, 0, 64, 64, spawnDoc(10, 30, "door"), spawnDoc(40, 30, "bed")),
		worldRoom("well", 400, 0, 64, 32),
		worldRoom("keep", 600, 0, 64, 64, directHero(9, 9), spawnDoc(10, 30, "door")))
	return files
}

func TestStartDirect(t *testing.T) {
	town := func(room string) Place { return Place{townKey, room} }
	caves := func(room string) Place { return Place{cavesKey, room} }
	tests := []struct {
		name   string
		to     Place
		spawn  string
		room   string
		at     gfx.Vec2
		heroes int
		err    string
	}{
		{name: "hero in the room", to: town("keep"), room: "keep", at: gfx.Vec2{X: 609, Y: 9}, heroes: 1},
		{name: "hero in the default room", to: town(""), room: "square", at: gfx.Vec2{X: 20, Y: 20}, heroes: 1},
		{name: "first spawn", to: town("inn"), room: "inn", at: gfx.Vec2{X: 210, Y: 30}, heroes: 1},
		{name: "named spawn", to: town("inn"), spawn: "bed", room: "inn", at: gfx.Vec2{X: 240, Y: 30}, heroes: 1},
		{name: "middle", to: town("well"), room: "well", at: gfx.Vec2{X: 432, Y: 16}, heroes: 1},
		{name: "unknown spawn", to: town("inn"), spawn: "attic", room: "inn", at: gfx.Vec2{X: 210, Y: 30}, heroes: 1, err: `has no spawn "attic"`},
		{name: "no hero anywhere", to: caves("hall"), room: "hall"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var moments []string
			en := newEnvFiles(t, Config{
				OnLoad:   func(l *game.Room) { moments = append(moments, "load "+l.ID()) },
				OnUnload: func(l *game.Room) { moments = append(moments, "unload "+l.ID()) },
				OnEnter:  func(ev Entered) { moments = append(moments, "enter "+ev.To) },
				OnLeave:  func(ev Left) { moments = append(moments, "leave "+ev.From) },
			}, directFiles())
			en.e.World().DeleteEntity(en.hero)
			if !en.rooms.StartDirect(tt.to, tt.spawn) {
				t.Fatal("StartDirect refused")
			}
			en.tickUntil(t, "the start", func() bool {
				if en.rooms.Busy() && en.e.Post().Fade != gfx.Black && len(en.e.Rooms()) > 0 && en.rooms.Phase() != In {
					t.Error("the screen is not covered while rooms load")
				}
				return !en.rooms.Busy()
			})
			if en.rooms.Room() != tt.room || len(en.e.Rooms()) != 1 {
				t.Errorf("room %q, %d rooms loaded", en.rooms.Room(), len(en.e.Rooms()))
			}
			if got := strings.Join(moments, ", "); got != "load "+tt.room+", enter "+tt.room {
				t.Errorf("moments: %s", got)
			}
			n := 0
			for _, c := range ecs.NewView2[gfx.Transform, Traveler](en.e.World()).Each() {
				tr, _ := c.Unpack()
				if n++; tr.Pos != tt.at {
					t.Errorf("hero at %v, want %v", tr.Pos, tt.at)
				}
			}
			if n != tt.heroes {
				t.Errorf("%d heroes, want %d", n, tt.heroes)
			}
			if tt.err == "" && len(en.errs) > 0 || tt.err != "" && (len(en.errs) != 1 || !strings.Contains(en.errs[0].Error(), tt.err)) {
				t.Errorf("errors %v, want %q", en.errs, tt.err)
			}
		})
	}
}

// TestHeroFound enters a world without a transition into a room that has no
// hero, from another world and as the first room, and walks home: it is the
// one hero of the world.
func TestHeroFound(t *testing.T) {
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprintf("first %v", first), func(t *testing.T) {
			en := newEnvFiles(t, Config{}, directFiles())
			en.e.World().DeleteEntity(en.hero)
			if !first {
				en.rooms.Start(townKey, "keep", "")
				en.idle(t)
				en.rooms.Start(cavesKey, "hall", "")
				en.idle(t)
				if n := count(en.rooms.travelers); n != 0 {
					t.Fatalf("%d heroes in the caves, which have none", n)
				}
			}
			en.rooms.Start(townKey, "inn", "bed")
			en.idle(t)
			if n := count(en.rooms.travelers); n != 1 || len(en.e.Rooms()) != 1 {
				t.Fatalf("%d heroes, %d rooms in the inn", n, len(en.e.Rooms()))
			}
			for hero, c := range en.rooms.travelers.Each() {
				if tr, _ := c.Unpack(); tr.Pos != (gfx.Vec2{X: 240, Y: 30}) {
					t.Errorf("hero at %v", tr.Pos)
				}
				en.hero = hero
			}
			en.rooms.GoTo("square", "gate", Seconds(0, 0))
			en.idle(t)
			if n := count(en.rooms.travelers); n != 1 || !en.e.World().IsAlive(en.hero) {
				t.Errorf("%d heroes at home, the found one alive: %v", n, en.e.World().IsAlive(en.hero))
			}
			for _, err := range en.errs {
				t.Error(err)
			}
		})
	}
}

// TestStartDirectRefuses checks that a running transition wins, and that a
// room that does not exist is an error.
func TestStartDirectRefuses(t *testing.T) {
	en := newEnvFiles(t, Config{}, directFiles())
	if !en.rooms.StartDirect(Place{townKey, "nowhere"}, "") {
		t.Fatal("StartDirect refused")
	}
	if en.rooms.StartDirect(Place{townKey, "inn"}, "") {
		t.Error("StartDirect ran during a transition")
	}
	en.tickUntil(t, "the end", func() bool { return !en.rooms.Busy() })
	if len(en.errs) != 1 || !strings.Contains(en.errs[0].Error(), "nowhere") {
		t.Errorf("errors %v", en.errs)
	}
}
