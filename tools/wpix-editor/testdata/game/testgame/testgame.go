// Package testgame is the editor test game: a small game over the
// artificial asset library of testdata/assets, with one world whose rooms
// place Game Objects of the engine's own components and a prefab. Its main package
// (the parent folder) is what an editor host such as Weakpixel Studio
// builds with -tags editor in its browser tests; nothing in it comes from a
// demo game.
package testgame

import (
	"io/fs"
	"testing/fstest"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/render"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

// Asset keys of the files this package adds to the test library.
const (
	// World is the world the editor opens in its room "start": a guard, two
	// villager prefab instances and a plain sprite over a tile layer. Its
	// room "track" places LibraryPrefab with an override of its Stamina.
	World = "world-1/village.world.json"
	// Prefab is the villager prefab the world places twice.
	Prefab = "global/prefabs/villager.prefab.json"
	// Script is a behavior script with one parameter of each kind, an
	// entity and a sprite among them, which BehaviorPrefab runs; the world
	// does not place it.
	Script = "global/scripts/wander.gs"
	// BehaviorPrefab is a prefab with a Script that overrides one
	// parameter of Script.
	BehaviorPrefab = "global/prefabs/wanderer.prefab.json"
	// Library is a script library that declares the component Stamina,
	// with an asset field.
	Library = "global/lib/stats/stats.gs"
	// LibraryPrefab is a prefab with a Stamina.
	LibraryPrefab = "global/prefabs/runner.prefab.json"
	// Font is a font file, for the font fields.
	Font = "global/fonts/regular.ttf"
)

// StartIDs are the ids of the objects of the room "start", in file order.
var StartIDs = []string{"guard", "villager-left", "villager-right", "crate"}

// Files returns a new copy of the game's asset library: the test library of
// testdata/assets with World and Prefab.
func Files() fstest.MapFS {
	files := testassets.Lib()
	// The bindings file binds actions of another game; this one has none.
	delete(files, "global/input/hero.bindings.json")
	files[Font] = &fstest.MapFile{Data: goregular.TTF}
	files[World] = &fstest.MapFile{Data: []byte(village)}
	files[Prefab] = &fstest.MapFile{Data: []byte(prefab)}
	files[Script] = &fstest.MapFile{Data: []byte(wanderScript)}
	files[BehaviorPrefab] = &fstest.MapFile{Data: []byte(wandererPrefab)}
	files[Library] = &fstest.MapFile{Data: []byte(statsLibrary)}
	files[LibraryPrefab] = &fstest.MapFile{Data: []byte(runnerPrefab)}
	return files
}

// Game describes the test game to the editor host. fsys holds its assets;
// nil means Files.
func Game(fsys fs.FS) host.Game {
	if fsys == nil {
		fsys = Files()
	}
	return host.Game{
		FS:    func() (fs.FS, error) { return fsys, nil },
		World: World + "#start",
		Config: func(assets fs.FS) (game.Config, error) {
			lib, err := library.Open(assets)
			if err != nil {
				return game.Config{}, err
			}
			return game.Config{Library: lib, Width: 320, Height: 180, Camera: render.Camera{Zoom: 1}}, nil
		},
	}
}

const village = `{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Village",
  "defaultRoom": "start",
  "tileSize": {"x": 16, "y": 16},
  "layers": [
    {"id": "ground", "kind": "tiles", "tilesets": ["temple"]},
    {"id": "actors", "kind": "objects"}
  ],
  "tilesets": [{"id": "temple", "source": "temple/temple.tsj"}],
  "rooms": [
    {
      "id": "start",
      "position": {"x": 0, "y": 0},
      "size": {"x": 96, "y": 64},
      "layers": {
        "ground": {"width": 6, "height": 4, "tiles": [
          0, 1, 0, 1, 0, 1,
          null, null, null, null, null, null,
          null, null, null, null, null, null,
          2, 3, 2, 3, 2, 3
        ]}
      },
      "objects": [
        {
          "id": "guard",
          "layer": "actors",
          "components": {
            "Transform": {"Pos": {"X": 24, "Y": 40}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
            "Sprite": {"Layer": 2, "Origin": {"X": 0.5, "Y": 0.5}, "FlipX": false, "FlipY": false, "Tint": "#00000000", "Blend": 0, "Hidden": false},
            "Animator": {"Clip": "global/hero/hero.anim.json#idle", "Speed": 1}
          }
        },
        {
          "id": "villager-left",
          "layer": "actors",
          "runtime/prefab": "global/prefabs/villager.prefab.json",
          "components": {"Transform": {"Pos": {"X": 48, "Y": 40}}}
        },
        {
          "id": "villager-right",
          "layer": "actors",
          "runtime/prefab": "global/prefabs/villager.prefab.json",
          "components": {"Transform": {"Pos": {"X": 72, "Y": 40}}, "Sprite": {"FlipX": true}}
        },
        {
          "id": "crate",
          "layer": "actors",
          "components": {
            "Transform": {"Pos": {"X": 8, "Y": 56}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
            "Sprite": {"ID": "temple/temple.png", "Layer": 1, "Origin": {"X": 0, "Y": 0}, "FlipX": false, "FlipY": false, "Tint": "#00000000", "Blend": 0, "Hidden": false}
          }
        }
      ]
    },
    {
      "id": "track",
      "position": {"x": 96, "y": 0},
      "size": {"x": 96, "y": 64},
      "objects": [
        {
          "id": "runner",
          "layer": "actors",
          "runtime/prefab": "global/prefabs/runner.prefab.json",
          "components": {"Transform": {"Pos": {"X": 40, "Y": 40}}, "Stamina": {"Value": 7}}
        }
      ]
    }
  ]
}
`

const prefab = `{
  "name": "villager",
  "objects": [
    {
      "id": "villager",
      "components": {
        "Transform": {"Pos": {"X": 0, "Y": 0}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
        "Sprite": {"Layer": 4, "Origin": {"X": 0.5, "Y": 0.5}, "FlipX": false, "FlipY": false, "Tint": "#00000000", "Blend": 0, "Hidden": false},
        "Animator": {"Clip": "global/hero/hero.anim.json#idle", "Speed": 1}
      }
    }
  ]
}
`

const wanderScript = `// A wandering walk, for the editor's parameter fields.
package behavior

var Speed = 40.0 // +script:param min=0 max=200 step=5
var Mood = 0     // +script:param enum=calm,restless label="Mood"
var Home Vec2
var Tint = rgba(255, 255, 255, 255)
var Loop = true
var Name = "wanderer"
var Leader Entity // +script:param label="Follow"
var Badge Sprite

func Update(self, dt) {
	self.Transform.Pos.X += Speed * dt
}
`

const wandererPrefab = `{
  "name": "wanderer",
  "objects": [
    {
      "id": "wanderer",
      "components": {
        "Transform": {"Pos": {"X": 0, "Y": 0}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
        "Sprite": {"ID": "temple/temple.png", "Layer": 4},
        "Script": {"File": "global/scripts/wander.gs", "Params": {"Speed": 60}}
      }
    }
  ]
}
`

const statsLibrary = `// Stats of creatures.
package stats

// Stamina is how long a creature can run.
// +game:component
type Stamina struct {
	// +game:default=10
	// +game:editor:min=0
	Value float32
	// Badge shows when the creature is tired.
	Badge Sprite
}

// Tired reports whether e has no stamina left.
func Tired(e any) bool { return e.Stamina != nil && e.Stamina.Value <= 0 }
`

const runnerPrefab = `{
  "name": "runner",
  "objects": [
    {
      "id": "runner",
      "components": {
        "Transform": {"Pos": {"X": 0, "Y": 0}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
        "Sprite": {"ID": "temple/temple.png", "Layer": 4},
        "Stamina": {"Value": 3, "Badge": "temple/temple.png"}
      }
    }
  ]
}
`
