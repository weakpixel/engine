package recipes_test

import (
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/room"
)

// The actions of the menus: Confirm starts the game, Pause opens and closes
// the pause overlay.
var (
	menuActions = &input.Actions{}
	Confirm     = menuActions.Button("confirm", "Start the game.")
	Overlay     = menuActions.Button("pause", "Open or close the pause overlay.")
)

const menuBindings = `{
  "version": 1,
  "mappings": {
    "gameplay": { "bindings": { "confirm": [{ "control": "key:Enter" }], "pause": [{ "control": "key:Escape" }] } }
  }
}`

// The world of the recipe: the menu is a room like any other.
const menuWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "menu",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [
    { "id": "things", "kind": "objects" },
    { "id": "menus", "kind": "objects", "screen": true }
  ],
  "tilesets": [],
  "rooms": [
    { "id": "menu", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "title", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 120, "Y": 60 } },
            "Label": { "Text": "Press Enter" } } }
      ] },
    { "id": "clearing", "position": { "x": 320, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 40, "Y": 150 } },
            "SpawnPoint": { "Name": "start" } } }
      ] }
  ]
}`

// The pause overlay, a prefab.
const pausePrefab = `{
  "objects": [
    { "id": "pause", "components": {
        "Transform": { "Pos": { "X": 140, "Y": 80 } },
        "Label": { "Text": "Paused" } } }
  ]
}`

// AddMenu starts the game in the room "menu" and goes on to "clearing" when
// Confirm is pressed there.
func AddMenu(e *game.Engine, rooms *room.Rooms) {
	rooms.Start("forest/forest.world.json", "menu", "")
	e.AddSystem(game.StageInput, "leave menu", func(*game.Context) {
		if rooms.Room() == "menu" && e.Input().Player(0).State().JustPressed(Confirm) {
			rooms.GoTo("clearing", "start")
		}
	})
}

// NewOverlay returns a scene that shows the prefab key over the frozen game,
// on the layer it is opened on. The scene owns the prefab's root, so closing
// it deletes the prefab.
func NewOverlay(e *game.Engine, key string) *game.Scene {
	overlay := prefab.Load(e.Assets().Global(), key)
	s := game.NewScene("pause", game.SceneOptions{DrawBelow: true, PauseTime: true})
	s.OnEnter(func(e *game.Engine, s *game.Scene) {
		layer, _ := s.Layer() // the one it was opened on
		s.Own(prefab.StoreOf(e.Assets()).Get(overlay).SpawnOnLayer(layer))
	})
	s.AddSystem(game.StageInput, "close overlay", func(*game.Context) {
		if e.Input().Player(0).State().JustPressed(Overlay) {
			e.Pop()
		}
	})
	return s
}

// AddOverlayKey opens overlay on the world's layer "menus" when Overlay is
// pressed in any room but the menu.
func AddOverlayKey(e *game.Engine, rooms *room.Rooms, overlay *game.Scene) {
	e.AddSystem(game.StageInput, "open overlay", func(*game.Context) {
		if rooms.Room() != "menu" && !rooms.Busy() && e.Input().Player(0).State().JustPressed(Overlay) {
			e.PushOnLayer(overlay, e.WorldLayers().Base("menus"))
		}
	})
}

func TestMenuAndOverlay(t *testing.T) {
	lib, err := library.Open(fstest.MapFS{
		"forest/forest.world.json":    {Data: []byte(menuWorld)},
		"global/ui/pause.prefab.json": {Data: []byte(pausePrefab)},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, src := newEngine(t, game.Config{Library: lib}, menuActions, menuBindings)
	rooms := room.Install(e, room.Config{})
	AddMenu(e, rooms)
	AddOverlayKey(e, rooms, NewOverlay(e, "global/ui/pause.prefab.json"))

	press := func(k input.Key) {
		src.Frame.Keys.Set(k)
		update(t, e, 1)
		src.Frame.Keys.Clear(k)
		update(t, e, 1)
	}
	view := ecs.NewView1[gfx.Label](e.World())
	labels := func() (texts []string) {
		for _, l := range view.Each() {
			texts = append(texts, l.Text)
		}
		return texts
	}

	tickUntil(t, e, "the menu", func() bool { return rooms.Room() == "menu" && !rooms.Busy() })
	if got := labels(); !slices.Equal(got, []string{"Press Enter"}) {
		t.Fatalf("labels in the menu: %q", got)
	}
	press(input.KeyEnter)
	tickUntil(t, e, "the clearing", func() bool { return rooms.Room() == "clearing" && !rooms.Busy() })
	if got := labels(); len(got) != 0 {
		t.Fatalf("labels in the clearing: %q", got)
	}

	layers := rooms.Current().LayerTable()
	running := rooms.Current()
	press(input.KeyEscape)
	for _, l := range view.Each() {
		if want := e.WorldLayers().Base("menus"); l.Layer != want {
			t.Errorf("the overlay is on render layer %d, want %d", l.Layer, want)
		}
	}
	if got := labels(); !slices.Equal(got, []string{"Paused"}) || e.Top().Name() != "pause" {
		t.Fatalf("labels %q in scene %q with the overlay open", got, e.Top().Name())
	}
	if got := count(ecs.NewView2[gfx.Label, gfx.ScreenSpace](e.World()).Each()); got != 1 {
		t.Errorf("%d labels are fixed to the screen, want the overlay's", got)
	}
	press(input.KeyEscape)
	if got := labels(); len(got) != 0 || e.Top() != e.Root() {
		t.Fatalf("labels %q in scene %q after closing the overlay", got, e.Top().Name())
	}
	if rooms.Current() != running || !reflect.DeepEqual(rooms.Current().LayerTable(), layers) || e.Layers().Hidden(0) {
		t.Errorf("the overlay changed the room or its layers: %v, before %v", rooms.Current().LayerTable(), layers)
	}
}
