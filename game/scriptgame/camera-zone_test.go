package scriptgame

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/runtime/script"
)

// TestBehaviorCameraZone: a zone and the hero hear once of every change, also
// when a transition ends inside a zone, and camera.Zone agrees with them. The
// hero walks through the arena of room a and goes to room b, into its cave.
func TestBehaviorCameraZone(t *testing.T) {
	files := fstest.MapFS{
		"global/lib/rooms/rooms.gs": {Data: []byte(scrollRooms)},
		"global/hero.gs": {Data: []byte(`package behavior

func Update(self, dt) {
	if room.Room() == "a" && !room.Busy() {
		self.Transform.Pos.X += 4
		if self.Transform.Pos.X >= 100 {
			room.GoTo("b", "door")
		}
	}
}

func ZoneEnter(self, zone) { print("hero in", zone.CameraZone.Priority, zone == camera.Zone()) }
func ZoneLeave(self, zone) { print("hero out", camera.Zone() == nil) }
`)},
		"global/zone.gs": {Data: []byte(`package behavior

func ZoneEnter(self, other) { print("zone in", self.CameraZone.Priority, other.CameraTarget != nil) }
func ZoneLeave(self, other) { print("zone out", self.CameraZone.Priority, other.CameraTarget != nil) }
`)},
		"strip/strip.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[` + strings.Join([]string{
			scrollRoom("a", 0, scrollObject("hero", 8, `"RoomTraveler":{},"CameraTarget":{},"Script":{"File":"global/hero.gs"}`),
				scrollObject("arena", 40, `"CameraZone":{"Size":{"X":24,"Y":24},"Priority":1},"Script":{"File":"global/zone.gs"}`)),
			scrollRoom("b", 128, scrollObject("door", 40, `"SpawnPoint":{"Name":"door"}`),
				scrollObject("cave", 32, `"CameraZone":{"Size":{"X":24,"Y":24},"Priority":2},"Script":{"File":"global/zone.gs"}`)),
		}, ",") + `]}`)},
	}
	g, err := loadText([]byte(scrollGame))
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
	g.Setup(e, script.Config{Output: &out, OnError: func(err error) { t.Error(err) }})
	g.Start(e)
	gametest.StepUntil(t, e, 300, "the hero in the cave", func() bool { return strings.Contains(out.String(), "hero in 2") })
	gametest.Step(t, e, 5)
	got := slices.DeleteFunc(strings.Split(strings.TrimSpace(out.String()), "\n"), func(line string) bool {
		return !strings.HasPrefix(line, "hero ") && !strings.HasPrefix(line, "zone ")
	})
	want := []string{
		"zone in 1 true", "hero in 1 true",
		"zone out 1 true", "hero out true",
		"zone in 2 true", "hero in 2 true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
