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
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

// scriptedWorld is a world with a script, of the rooms hall (the default, with
// a spawn point "door" at (1, 1)) and attic.
func scriptedWorld(script string) string {
	return fmt.Sprintf(`{"format":"weakpixel.world","version":0,"defaultRoom":"hall","script":%q,"tileSize":{"x":8,"y":8},
	"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[
		{"id":"hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[{"id":"door","components":{"Transform":{"Pos":{"X":1,"Y":1}},"SpawnPoint":{"Name":"door"}}}]},
		{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`, script)
}

// heroPrefab is a traveler with a label and a hat attached to it.
func heroPrefab(name string) string {
	return `{"objects":[{"id":"` + name + `","components":{"Transform":{},"RoomTraveler":{},"Label":{"Text":"` + name + `"}}},
		{"id":"hat","components":{"Transform":{},"Parent":{"Entity":"` + name + `"}}}]}`
}

// worldScriptFiles are two worlds, each with a script that spawns a hero of
// its own, and a library that keeps the health across them.
func worldScriptFiles() map[string]string {
	return map[string]string{
		"global/lib/state/state.gs": `package state

var health = 3

func Health() { return health }
func Hurt() { health -= 1 }
`,
		"global/lib/menu/menu.gs": `package menu

type Title struct{}

func (t *Title) Update(dt) { room.GoToWorld("land/w.world.json", "", "door") }

func Again() { room.RestartWorld("", "door") }
`,
		"land/w.world.json":       scriptedWorld("land/lib/setup"),
		"land/walker.prefab.json": heroPrefab("walker"),
		"land/lib/setup/setup.gs": `package setup

import "global/lib/state"

func Enter(from, spawn) {
	print("enter land from", from, "on", spawn, "health", state.Health())
	prefab.Spawn("land/walker.prefab.json")
}

func Leave(to) {
	state.Hurt()
	print("leave land to", to)
}
`,
		"caves/c.world.json":      scriptedWorld("caves/lib/setup"),
		"caves/diver.prefab.json": heroPrefab("diver"),
		"caves/lib/setup/setup.gs": `package setup

import "global/lib/state"

func Enter(from, spawn) {
	print("enter caves from", from, "on", spawn, "health", state.Health())
	prefab.Spawn("caves/diver.prefab.json")
	world.Spawn(comp.Transform{}, comp.Label{Text: "bubbles"})
}
`,
	}
}

// worldScriptGame runs a game of files until its first room is up.
type worldScriptGame struct {
	e     *game.Engine
	rooms *room.Rooms
	out   strings.Builder
	errs  []error
}

func startWorldScripts(t *testing.T, files map[string]string) *worldScriptGame {
	t.Helper()
	g, err := loadText([]byte(`package main

func main() {
	title := engine.Scene("title", engine.SceneOptions{DrawBelow: true, PauseTime: true})
	title.System(engine.Input, "title", "global/lib/menu", "Title")
	engine.Rooms(engine.RoomConfig{Out: -1, In: -1})
	engine.StartWorld("land/w.world.json", "", "door")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	cfg, err := g.Config(game.Config{}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	w := &worldScriptGame{e: game.New(cfg)}
	t.Cleanup(w.e.Close)
	g.Setup(w.e, script.Config{Output: &w.out, OnError: func(err error) { w.errs = append(w.errs, err) }})
	g.Start(w.e)
	w.rooms = ecs.GetResource[room.Rooms](w.e.World())
	w.settle(t)
	return w
}

func (w *worldScriptGame) settle(t *testing.T) {
	t.Helper()
	gametest.StepUntil(t, w.e, 240, "the room change ends", func() bool { return w.rooms.Room() != "" && !w.rooms.Busy() })
}

// goTo changes to another world and returns what the scripts printed.
func (w *worldScriptGame) goTo(t *testing.T, world, id, spawn string) string {
	t.Helper()
	w.out.Reset()
	if !w.rooms.GoTo(id, spawn, room.InWorld(world)) {
		t.Fatal("GoTo refused")
	}
	w.settle(t)
	return w.out.String()
}

// labels are the texts of the labels in the World, sorted.
func (w *worldScriptGame) labels() string {
	var out []string
	for _, l := range ecs.NewView1[gfx.Label](w.e.World()).Each() {
		out = append(out, l.Text)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (w *worldScriptGame) check(t *testing.T, got, want, labels string) {
	t.Helper()
	if got != want {
		t.Errorf("scripts printed\n%swant\n%s", got, want)
	}
	if l := w.labels(); l != labels {
		t.Errorf("labels %q, want %q", l, labels)
	}
	if len(w.errs) > 0 {
		t.Errorf("errors: %v", w.errs)
	}
}

// TestWorldScripts: each world's script spawns the hero of that world, only
// variables of libraries cross, and a room change runs no script.
func TestWorldScripts(t *testing.T) {
	w := startWorldScripts(t, worldScriptFiles())
	w.check(t, w.out.String(), "enter land from  on door health 3\n", "walker")
	for tr := range ecs.NewView2[gfx.Transform, room.Traveler](w.e.World()).Each() {
		if p := ecs.GetComp[gfx.Transform](w.e.World(), tr).Pos; p != (gfx.Vec2{X: 1, Y: 1}) {
			t.Errorf("the hero stands at %v, want the spawn point", p)
		}
	}

	w.check(t, w.goTo(t, "land/w.world.json", "attic", ""), "", "walker")
	w.check(t, w.goTo(t, "caves/c.world.json", "", "door"),
		"leave land to caves/c.world.json\nenter caves from land/w.world.json on door health 2\n", "bubbles diver")
	w.check(t, w.goTo(t, "land/w.world.json", "", "door"),
		"enter land from caves/c.world.json on door health 2\n", "walker")

	w.out.Reset()
	if err := script.Of(w.e.World()).CallFunc("global/lib/menu", "Again"); err != nil {
		t.Fatal(err)
	}
	w.settle(t)
	w.check(t, w.out.String(), "leave land to land/w.world.json\nenter land from land/w.world.json on door health 1\n", "walker")
}

// TestWorldScriptsResource: a resource of a library crosses a world change
// like a variable.
func TestWorldScriptsResource(t *testing.T) {
	files := worldScriptFiles()
	files["global/lib/state/state.gs"] = `package state

// +game:resource
type Hero struct {
	// +game:default=3
	Health int
}

func Health() { return res.Hero.Health }
func Hurt() { res.Hero.Health -= 1 }
`
	w := startWorldScripts(t, files)
	w.check(t, w.out.String(), "enter land from  on door health 3\n", "walker")
	w.check(t, w.goTo(t, "caves/c.world.json", "", "door"),
		"leave land to caves/c.world.json\nenter caves from land/w.world.json on door health 2\n", "bubbles diver")
}

// TestWorldChangeFromScene: a scene that freezes the game closes when it
// changes the world.
func TestWorldChangeFromScene(t *testing.T) {
	w := startWorldScripts(t, worldScriptFiles())
	w.goTo(t, "caves/c.world.json", "", "door")
	w.e.Push(w.e.Scene("title"))
	gametest.StepUntil(t, w.e, 240, "the land", func() bool { return w.rooms.World() == "land/w.world.json" && !w.rooms.Busy() })
	if top := w.e.Top(); top != w.e.Root() {
		t.Errorf("scene %q is still open", top.Name())
	}
	if l := w.labels(); l != "walker" || len(w.errs) > 0 {
		t.Errorf("labels %q, errors %v", l, w.errs)
	}
}

// TestWorldScriptErrors: a script that is missing or fails is reported once
// with its world, and the world opens all the same.
func TestWorldScriptErrors(t *testing.T) {
	tests := []struct{ name, setup, want string }{
		{"missing", "", "script of world caves/c.world.json: library caves/lib/setup is not loaded"},
		{"fails", "package setup\n\nfunc Enter(from, spawn) { prefab.Spawn(\"caves/no.prefab.json\") }\n", "script of world caves/c.world.json: Enter: "},
		{"parameters", "package setup\n\nfunc Enter() {}\n", "script of world caves/c.world.json: Enter: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := worldScriptFiles()
			delete(files, "caves/lib/setup/setup.gs")
			if tt.setup != "" {
				files["caves/lib/setup/setup.gs"] = tt.setup
			}
			w := startWorldScripts(t, files)
			w.goTo(t, "caves/c.world.json", "", "")
			w.goTo(t, "land/w.world.json", "", "")
			n := 0
			for _, err := range w.errs {
				if strings.Contains(err.Error(), tt.want) {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%d errors with %q, want 1: %v", n, tt.want, w.errs)
			}
		})
	}
}
