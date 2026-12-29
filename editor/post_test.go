package editor

import (
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/render"
)

// TestPostInEditMode: the game's post effects are off while a document is
// edited, unless the host shows them, and on in Play. Stop takes back what
// the game changed.
func TestPostInEditMode(t *testing.T) {
	s := New(Config{Path: "test.prefab.json"})
	e := game.New(game.Config{NoAudio: true, InlineAssets: true, Width: screenW, Height: screenH, FS: testFiles(t), Tool: s,
		Post: []game.PostEffect{{Name: "bloom", Bloom: &render.BloomOptions{}}}})
	t.Cleanup(e.Close)
	want := func(when string, on bool) {
		t.Helper()
		if got := !e.Post().Before.Passes[0].Off; got != on {
			t.Errorf("%s: post effects on: %v", when, got)
		}
	}
	want("at the start", false)
	s.SetPostShown(true)
	want("shown", true)
	s.SetPostShown(false)
	want("hidden again", false)
	if err := s.Open([]byte(`{"objects":[]}`)); err != nil {
		t.Fatal(err)
	}
	s.Play()
	want("in Play", true)
	e.SetPost("bloom", false)
	want("switched off by the game", false)
	s.Stop()
	want("stopped", false)
	s.SetPostShown(true)
	want("shown after Stop", true)
}

// TestLayerEffectsInEditMode: the layers draw plain in edit mode while the
// host hides their effects, never in Play, and again after Stop.
func TestLayerEffectsInEditMode(t *testing.T) {
	s := New(Config{Path: "test.prefab.json"})
	e := game.New(game.Config{NoAudio: true, InlineAssets: true, Width: screenW, Height: screenH, FS: testFiles(t), Tool: s})
	t.Cleanup(e.Close)
	want := func(when string, plain bool) {
		t.Helper()
		if got := e.Layers().Plain(); got != plain {
			t.Errorf("%s: plain %v", when, got)
		}
	}
	want("at the start", false)
	s.SetLayerEffects(false)
	want("hidden", true)
	if err := s.Open([]byte(`{"objects":[]}`)); err != nil {
		t.Fatal(err)
	}
	want("after Open", true)
	s.Play()
	want("in Play", false)
	s.SetLayerEffects(true)
	s.SetLayerEffects(false)
	want("hidden during Play", false)
	s.Stop()
	want("stopped", true)
	s.SetLayerEffects(true)
	want("shown", false)
}
