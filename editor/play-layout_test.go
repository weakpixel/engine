package editor

import (
	"image"
	"strings"
	"testing"
)

// TestPlayUsesGameScreen: the editor's engine fills its view, and Play runs
// at the game's resolution from its first tick, so shaders, screen layers and
// the camera get the same screen as in the game. Stop gives the view back.
func TestPlayUsesGameScreen(t *testing.T) {
	text := strings.Replace(worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2)),
		`"name":"Start",`, `"name":"Start","camera":{"mode":"static","zoom":{"mode":"fit"}},`, 1)
	f := newFixtureFS(t, Config{Path: "w.world.json#start", Screen: image.Pt(128, 64)}, worldFiles(t, text))
	f.update()
	f.open(text)
	f.settleRooms()
	view := f.s.screenSize()
	before := *f.e.Camera()
	for range 2 {
		f.s.Play()
		f.update()
		if got := f.s.screenSize(); got != image.Pt(128, 64) {
			t.Fatalf("Play's screen is %v, want 128x64", got)
		}
		// The room is 64x32: twice as large on the game's screen, whatever the
		// size of the view.
		if z := f.e.Camera().Zoom; z != 2 {
			t.Errorf("Play's fitting zoom is %v, want 2", z)
		}
		f.s.Stop()
		if got := f.s.screenSize(); got != view {
			t.Errorf("after Stop the screen is %v, want %v", got, view)
		}
		if got := *f.e.Camera(); got.Pos != before.Pos || got.Zoom != before.Zoom {
			t.Errorf("after Stop the camera is at %v x%v, want %v x%v", got.Pos, got.Zoom, before.Pos, before.Zoom)
		}
	}
}

// TestPlayKeepsLayout: a prefab stage plays at the size of its view, and so
// does a session that does not know the game's screen.
func TestPlayKeepsLayout(t *testing.T) {
	for name, cfg := range map[string]Config{
		"stage":     {Stage: &Stage{}, Screen: image.Pt(80, 40)},
		"no screen": {},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, cfg)
			view := f.s.screenSize()
			f.s.Play()
			if got := f.s.screenSize(); got != view {
				t.Errorf("Play's screen is %v, want %v", got, view)
			}
			f.s.Stop()
			if got := f.s.screenSize(); got != view {
				t.Errorf("after Stop the screen is %v, want %v", got, view)
			}
		})
	}
}
