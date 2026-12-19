package scriptgame

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/room"
	"github.com/weakpixel/engine/script"
)

// startWorldAssets is a project with one world of two rooms: hall (the
// default) and attic, each with one object that does not draw.
var startWorldAssets = fstest.MapFS{
	"land/w.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"hall","tileSize":{"x":8,"y":8},
	"layers":[{"id":"main"}],"tilesets":[],
	"rooms":[
		{"id":"hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},"mapLayers":[],
		 "objects":[{"id":"door","components":{"Transform":{"Pos":{"X":1,"Y":1}}}}]},
		{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},"mapLayers":[],
		 "objects":[{"id":"chest","components":{"Transform":{"Pos":{"X":2,"Y":2}}}}]}
	]}`)},
}

// TestStartWorld checks that engine.StartWorld opens the game in a room of
// a native world, through the room director and without it.
func TestStartWorld(t *testing.T) {
	tests := []struct {
		name, main, room string
		director         bool
	}{
		{"default room", `engine.StartWorld("land/w.world.json", "", "")`, "hall", false},
		{"named room", `engine.StartWorld("land/w.world.json", "attic", "")`, "attic", false},
		{"director", "engine.Rooms()\n\tengine.StartWorld(\"land/w.world.json\", \"attic\", \"\")", "attic", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := Load("game.gs", []byte("package main\nfunc main() {\n\t"+tt.main+"\n}\n"))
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
			var l *game.Level
			gametest.StepUntil(t, e, 120, "the room spawns", func() bool {
				for _, lv := range e.Levels() {
					if lv.Spawned() {
						l = lv
						return true
					}
				}
				return false
			})
			if w, id := l.Room(); w != "land/w.world.json" || id != tt.room {
				t.Errorf("Room = %q#%q, want room %q", w, id, tt.room)
			}
			r := ecs.GetResourceOrNil[room.Rooms](e.World())
			if (r != nil) != tt.director {
				t.Fatalf("room director installed = %v, want %v", r != nil, tt.director)
			}
			if r != nil && (r.World() != "land/w.world.json" || r.Room() != "attic" || len(r.Current()) == 0 || r.Current()[0] != l) {
				t.Errorf("director in world %q with levels %v, want the spawned room", r.World(), r.Current())
			}
			if len(errs) > 0 {
				t.Errorf("script errors: %v", errs)
			}
		})
	}
}
