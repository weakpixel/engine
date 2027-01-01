package scriptgame

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

// startWorldAssets is a project with one world of two rooms: hall (the
// default) and attic, each with one object that does not draw.
var startWorldAssets = fstest.MapFS{
	"land/w.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"hall","tileSize":{"x":8,"y":8},
	"layers":[{"id":"main","kind":"objects"}],"tilesets":[],
	"rooms":[
		{"id":"hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},
		 "objects":[{"id":"door","components":{"Transform":{"Pos":{"X":1,"Y":1}}}}]},
		{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},
		 "objects":[{"id":"chest","components":{"Transform":{"Pos":{"X":2,"Y":2}}}}]}
	]}`)},
}

// TestStartWorld checks that engine.StartWorld opens the game in a room of
// a native world through the room director, with and without engine.Rooms.
func TestStartWorld(t *testing.T) {
	tests := []struct {
		name, main, room string
	}{
		{"default room", `engine.StartWorld("land/w.world.json", "", "")`, "hall"},
		{"named room", `engine.StartWorld("land/w.world.json", "attic", "")`, "attic"},
		{"with engine.Rooms", "engine.Rooms()\n\tengine.StartWorld(\"land/w.world.json\", \"attic\", \"\")", "attic"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := loadText([]byte("package main\nfunc main() {\n\t" + tt.main + "\n}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if key, _ := g.FirstWorld(); key != "land/w.world.json" {
				t.Fatalf("FirstWorld key = %q", key)
			}
			cfg, err := g.Config(game.Config{}, startWorldAssets)
			if err != nil {
				t.Fatal(err)
			}
			cfg, _ = gametest.Config(cfg)
			e := game.New(cfg)
			t.Cleanup(e.Close)
			var errs []error
			g.Setup(e, script.Config{OnError: func(err error) { errs = append(errs, err) }})
			g.Start(e)
			var l *game.Room
			gametest.StepUntil(t, e, 120, "the room spawns", func() bool {
				for _, lv := range e.Rooms() {
					if lv.Spawned() {
						l = lv
						return true
					}
				}
				return false
			})
			if w, id := l.World(), l.ID(); w != "land/w.world.json" || id != tt.room {
				t.Errorf("Room = %q#%q, want room %q", w, id, tt.room)
			}
			r := ecs.GetResource[room.Rooms](e.World())
			if r.World() != "land/w.world.json" || r.Room() != tt.room || r.Current() != l {
				t.Errorf("director in world %q with room %v, want the spawned room", r.World(), r.Current())
			}
			if len(errs) > 0 {
				t.Errorf("script errors: %v", errs)
			}
		})
	}
}

// TestDirectRun checks that a chosen start wins over game.gs, which need not
// name one, that main can ask for it, and that the hero of the game's own
// world does not come along.
func TestDirectRun(t *testing.T) {
	assets := fstest.MapFS{
		"land/w.world.json": startWorldAssets["land/w.world.json"],
		"home/h.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"home","tileSize":{"x":8,"y":8},
		"layers":[{"id":"main","kind":"objects"}],"tilesets":[],
		"rooms":[{"id":"home","position":{"x":0,"y":0},"size":{"x":8,"y":8},
			"objects":[{"id":"hero","components":{"Transform":{"Pos":{"X":1,"Y":1}},"RoomTraveler":{}}}]}]}`)},
	}
	const main = "package main\nfunc main() {\n\tif engine.DirectRun() {\n\t\tengine.Title(\"direct\")\n\t}\n\t%s\n}\n"
	attic := Start{World: "land/w.world.json", Room: "attic"}
	tests := []struct {
		name   string
		call   string
		start  Start
		direct bool
		title  string
		room   string
		heroes int
	}{
		{"own start", `engine.StartWorld("home/h.world.json", "", "")`, Start{}, false, DefaultTitle, "home", 1},
		{"editor", `engine.StartWorld("home/h.world.json", "", "")`, Start{}, true, "direct", "home", 1},
		{"chosen", `engine.StartWorld("home/h.world.json", "", "")`, attic, false, "direct", "attic", 0},
		{"chosen without StartWorld", "", attic, false, "direct", "attic", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := Load(Source{Name: "game.gs", Text: fmt.Appendf(nil, main, tt.call), Start: tt.start, Direct: tt.direct})
			if err != nil {
				t.Fatal(err)
			}
			if g.Title() != tt.title || g.UseStartup() != (tt.start == Start{}) {
				t.Errorf("title %q, startup screen %v", g.Title(), g.UseStartup())
			}
			cfg, err := g.Config(game.Config{}, assets)
			if err != nil {
				t.Fatal(err)
			}
			cfg, _ = gametest.Config(cfg)
			e := game.New(cfg)
			t.Cleanup(e.Close)
			g.Setup(e, script.Config{OnError: func(err error) { t.Error(err) }})
			g.Start(e)
			r := ecs.GetResource[room.Rooms](e.World())
			gametest.StepUntil(t, e, 120, "the first room", func() bool { return r.Room() != "" && !r.Busy() })
			n := 0
			for range ecs.NewView1[room.Traveler](e.World()).Each() {
				n++
			}
			if r.Room() != tt.room || n != tt.heroes {
				t.Errorf("room %q with %d heroes, want %q with %d", r.Room(), n, tt.room, tt.heroes)
			}
		})
	}
}

// TestTestsInLibrary: a game has the files of its tests only when it is
// loaded for them, for an editor or for a direct run of one of their worlds.
func TestTestsInLibrary(t *testing.T) {
	assets := fstest.MapFS{"start/a.txt": {}, "tests/a.world.json": {Data: []byte("{}")}}
	for _, tt := range []struct {
		name string
		src  Source
		want bool
	}{
		{"player", Source{}, false},
		{"tests", Source{Tests: true}, true},
		{"world of the tests", Source{Start: Start{World: "tests/a.world.json"}}, true},
		{"other world", Source{Start: Start{World: "start/a.world.json"}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.src
			src.Name, src.Text = "game.gs", []byte("package main\n\nfunc main() { engine.StartWorld(\"start/a.world.json\", \"\", \"\") }\n")
			g, err := Load(src)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := g.Config(game.Config{}, assets)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.Library.HasPackage("tests"); got != tt.want {
				t.Errorf("the library has the tests: %v, want %v", got, tt.want)
			}
		})
	}
}
