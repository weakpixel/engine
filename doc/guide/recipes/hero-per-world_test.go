package recipes_test

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

const progressLibrary = `package progress

// Health is what the hero has left, in every world.
var Health = 3
`

const landScript = `package setup

func Enter(from, spawn) {
	prefab.Spawn("land/walker.prefab.json")
}

func Leave(to) {
	print("off to", to)
}
`

const cavesScript = `package setup

import "global/lib/progress"

func Enter(from, spawn) {
	progress.Health--
	prefab.Spawn("caves/diver.prefab.json")
}
`

const landWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "shore",
  "script": "land/lib/setup",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "actors", "kind": "objects" }],
  "tilesets": [],
  "rooms": [
    { "id": "shore", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "components": {
            "Transform": { "Pos": { "X": 40, "Y": 100 } },
            "SpawnPoint": { "Name": "start" } } },
        { "id": "door", "components": {
            "Transform": { "Pos": { "X": 200, "Y": 90 } },
            "RoomExit": { "World": "caves/caves.world.json", "Target": "", "Spawn": "entry",
                          "Size": { "X": 16, "Y": 32 }, "Trigger": 0, "Action": "", "Transition": "fade" } } }
      ] }
  ]
}`

const walkerPrefab = `{
  "objects": [
    { "id": "walker", "components": {
        "Transform": {}, "RoomTraveler": {},
        "Label": { "Text": "walker" } } }
  ]
}`

const cavesWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "pool",
  "script": "caves/lib/setup",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "water", "kind": "objects" }],
  "tilesets": [],
  "rooms": [
    { "id": "pool", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "entry", "components": {
            "Transform": { "Pos": { "X": 20, "Y": 30 } },
            "SpawnPoint": { "Name": "entry" } } },
        { "id": "light", "layer": "water", "components": {
            "Transform": { "Pos": { "X": 160, "Y": 10 } }, "Label": { "Text": "light" } } }
      ] }
  ]
}`

const diverPrefab = `{
  "objects": [
    { "id": "diver", "components": {
        "Transform": {}, "RoomTraveler": {},
        "Label": { "Text": "diver" } } }
  ]
}`

// probeLibrary lets the test read the health.
const probeLibrary = `package probe

import "global/lib/progress"

func Health() { print("health", progress.Health) }
`

func TestHeroPerWorld(t *testing.T) {
	files := fstest.MapFS{}
	for name, text := range map[string]string{
		"global/lib/progress/progress.gs": progressLibrary,
		"global/lib/probe/probe.gs":       probeLibrary,
		"land/land.world.json":            landWorld,
		"land/walker.prefab.json":         walkerPrefab,
		"land/lib/setup/setup.gs":         landScript,
		"caves/caves.world.json":          cavesWorld,
		"caves/diver.prefab.json":         diverPrefab,
		"caves/lib/setup/setup.gs":        cavesScript,
	} {
		files[name] = &fstest.MapFile{Data: []byte(text)}
	}
	g, err := scriptgame.Load(scriptgame.Source{Name: "game.gs",
		Text: []byte("package main\n\nfunc main() { engine.StartWorld(\"land/land.world.json\", \"\", \"start\") }\n")})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{}, files)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	e := game.New(cfg)
	t.Cleanup(e.Close)
	var out lines
	g.Setup(e, script.Config{Output: &out, OnError: func(err error) { t.Error(err) }})
	g.Start(e)
	rooms := ecs.GetResource[room.Rooms](e.World())
	// The walker walks to the right, into the door, once walk is set.
	walk := false
	travelers := ecs.NewView2[gfx.Transform, room.Traveler](e.World())
	e.AddSystem(game.StageSimulate, "walk", func(*game.Context) {
		for en := range travelers.Each() {
			if walk && rooms.Room() == "shore" {
				ecs.GetComp[gfx.Transform](e.World(), en).Pos.X += 4
			}
		}
	})
	// hero returns the text and the position of the one traveler.
	hero := func() (string, gfx.Vec2) {
		var text string
		var pos gfx.Vec2
		n := 0
		for en := range ecs.NewView2[gfx.Label, room.Traveler](e.World()).Each() {
			n++
			text, pos = ecs.GetComp[gfx.Label](e.World(), en).Text, ecs.GetComp[gfx.Transform](e.World(), en).Pos
		}
		if n != 1 {
			t.Fatalf("%d heroes, want 1", n)
		}
		return text, pos
	}

	tickUntil(t, e, "the land", func() bool { return rooms.Room() == "shore" && !rooms.Busy() })
	if text, pos := hero(); text != "walker" || pos != (gfx.Vec2{X: 40, Y: 100}) {
		t.Fatalf("hero %q at %v in the land", text, pos)
	}

	walk = true
	tickUntil(t, e, "the caves", func() bool { return rooms.Room() == "pool" && !rooms.Busy() })
	if text, pos := hero(); text != "diver" || pos != (gfx.Vec2{X: 20, Y: 30}) {
		t.Fatalf("hero %q at %v in the caves", text, pos)
	}
	if err := script.Of(e.World()).CallFunc("global/lib/probe", "Health"); err != nil {
		t.Fatal(err)
	}
	if want := "off to caves/caves.world.json\nhealth 2\n"; string(out) != want {
		t.Errorf("scripts printed %q, want %q", out, want)
	}
}

// lines collects what scripts print.
type lines []byte

func (l *lines) Write(p []byte) (int, error) {
	*l = append(*l, p...)
	return len(p), nil
}
