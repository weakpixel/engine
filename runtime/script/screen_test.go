package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/render"
)

// TestScreenPost: scripts switch and change the post effects by name.
func TestScreenPost(t *testing.T) {
	te := newTestEngineConfig(t, nil, func(cfg *game.Config) {
		cfg.Post = []game.PostEffect{{Name: "bloom", Bloom: &render.BloomOptions{Strength: 0.5}}}
	})
	m := te.load(t, `
func change() {
	screen.SetPostParam("bloom", 1, screen.PostParam("bloom", 1) + 1)
	screen.SetPost("bloom", !screen.PostOn("bloom"))
}
func unknown() { screen.SetPost("crt", true) }
func param() { return screen.PostParam("bloom", 4) }
`)
	if _, err := te.call(t, m, "change"); err != nil {
		t.Fatal(err)
	}
	if te.e.PostOn("bloom") || te.e.PostParam("bloom", 1) != 1.5 {
		t.Errorf("on %v, strength %v", te.e.PostOn("bloom"), te.e.PostParam("bloom", 1))
	}
	for fn, want := range map[string]string{
		"unknown": `screen.SetPost: the game has no post effect "crt"`,
		"param":   "screen.PostParam: param 4 is not in 0..3",
	} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", fn, err, want)
		}
	}
}
