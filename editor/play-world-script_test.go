package editor

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

// TestPlayRunsTheWorldScript: Play enters the world, so its script spawns the
// hero; edit mode never runs it, and Stop leaves nothing of it.
func TestPlayRunsTheWorldScript(t *testing.T) {
	var out strings.Builder
	files := worldFiles(t, worldText(startAt, "[0]"))
	files["lib/setup/setup.gs"] = &fstest.MapFile{Data: []byte(`package setup

func Enter(from, spawn) {
	print("enter")
	world.Spawn(comp.Transform{}, comp.RoomTraveler{}, comp.CameraTarget{})
}

func Leave(to) { print("leave") }
`)}
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	onError := func(err error) { t.Error(err) }
	script.Install(f.e, script.Config{Output: &out, OnError: onError})
	room.Install(f.e, room.Config{OnError: onError})
	f.update()
	spawn := `{"id":"door","components":{"Transform":{"Pos":{"X":4,"Y":20}},"SpawnPoint":{"Name":"door"}}}`
	f.open(strings.Replace(rowText(spawn), `"tileSize"`, `"script":"lib/setup","tileSize"`, 1))
	f.settleRooms()
	f.updates(5)
	w := f.e.World()
	if out.Len() > 0 || heroes(w) != 0 {
		t.Fatalf("edit mode ran the script: %q, %d heroes", out.String(), heroes(w))
	}
	entities := countEntities(w)
	for range 2 {
		out.Reset()
		f.s.Play()
		f.updates(8)
		if out.String() != "enter\n" || heroes(w) != 1 {
			t.Fatalf("Play printed %q, %d heroes", out.String(), heroes(w))
		}
		for _, c := range ecs.NewView2[gfx.Transform, room.Traveler](w).Each() {
			if tr, _ := c.Unpack(); tr.Pos != (gfx.Vec2{X: -60, Y: 20}) {
				t.Errorf("the hero stands at %v, want the first spawn point", tr.Pos)
			}
		}
		f.s.Stop()
		f.updates(2)
		f.settleRooms()
		f.update()
		if n := countEntities(w); n != entities || heroes(w) != 0 {
			t.Fatalf("after Stop: %d entities, %d heroes, want %d and 0", n, heroes(w), entities)
		}
	}
}

// TestStopRestoresScriptResources: every Play starts from the same values of
// the resources that script libraries declare, those that init wrote too.
func TestStopRestoresScriptResources(t *testing.T) {
	var out strings.Builder
	files := worldFiles(t, worldText(startAt, "[0]"))
	files["lib/session/session.gs"] = &fstest.MapFile{Data: []byte(`package session

// +game:resource
type Session struct {
	// +game:default=3
	Lives int
	Coins int
}

func init() { res.Session.Coins = 10 }

type Drain struct{}

func (d *Drain) Update(dt) {
	print(res.Session.Lives, res.Session.Coins)
	res.Session.Lives--
	res.Session.Coins++
}
`)}
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	script.Install(f.e, script.Config{Output: &out, OnError: func(err error) { t.Error(err) }})
	f.e.AddRunner(game.StageSimulate, "drain", script.System("lib/session", "Drain"))
	f.update()
	f.open(rowText(""))
	f.updates(3)
	for i := range 2 {
		out.Reset()
		f.s.Play()
		f.updates(4)
		if !strings.HasPrefix(out.String(), "3 10\n2 11\n") {
			t.Fatalf("Play %d printed %q, want it to start at 3 10", i+1, out.String())
		}
		f.s.Stop()
		f.updates(2)
	}
}
