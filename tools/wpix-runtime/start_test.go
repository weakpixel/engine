package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/runtime/room"
)

func TestCheckStart(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	const world = "start/start.world.json"
	tests := []struct {
		name  string
		start scriptgame.Start
		want  string // "" for no error
	}{
		{"none", scriptgame.Start{}, ""},
		{"default room", scriptgame.Start{World: world}, ""},
		{"runtime/room", scriptgame.Start{World: world, Room: "cave", Spawn: "x"}, ""},
		{"room alone", scriptgame.Start{Room: "cave"}, "--room and --spawn need --world"},
		{"spawn alone", scriptgame.Start{Spawn: "cave"}, "--room and --spawn need --world"},
		{"no world", scriptgame.Start{World: "start/a.png"}, `"start/a.png" is not a *.world.json file`},
		{"missing world", scriptgame.Start{World: "a.world.json"}, "want an asset key, relative to"},
		{"unknown room", scriptgame.Start{World: world, Room: "attic"}, `--room "attic": start/start.world.json has the rooms start, cave`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkStartFlags(tt.start)
			if err == nil {
				err = checkStart(l, tt.start)
			}
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestPlayerKeepsStart checks that a chosen room stays the first one after
// game.gs changed, and that it shows no startup screen.
func TestPlayerKeepsStart(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p, err := newPlayer(l, scriptgame.Start{World: "start/start.world.json", Room: "cave"}, &out, headless, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	inCave := func() {
		t.Helper()
		if p.engine.StartupActive() {
			t.Error("the startup screen shows")
		}
		for range 200 {
			update(t, p, 1)
			if r := ecs.GetResource[room.Rooms](p.engine.World()); r.Room() != "" && !r.Busy() {
				if r.Room() != "cave" {
					t.Errorf("in room %q", r.Room())
				}
				return
			}
		}
		t.Fatalf("no room after 200 ticks:\n%s", out.String())
	}
	inCave()
	first := p.engine
	good, _ := os.ReadFile(l.GameFile)
	write(t, l.GameFile, string(good)+"\n", time.Minute)
	update(t, p, 1)
	if p.engine == first {
		t.Fatal("no restart")
	}
	inCave()
}
