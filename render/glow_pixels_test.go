//go:build ebitentest

package render

import (
	"image/color"
	"testing"
)

// TestGroupGlow: only the group's sprite glows, a layer in front of the group
// covers the glow, and a strength of zero draws nothing extra.
func TestGroupGlow(t *testing.T) {
	r, q, _ := postPixelsWith(t, nil)
	sprite := q.At(0).Sprite
	put(q, sprite, 1, 20, 0) // layer 1, in the group
	put(q, sprite, 2, 24, 0) // layer 2, in front of it, where the glow is
	q.Sort(nil, r.stores.Sprites)
	var g GroupConfig
	opts := GroupOptions{From: 1, To: 1, Glow: Glow{Threshold: 0.7, Strength: 1, Radius: 1}}
	group := g.Add(opts)
	r.SetGroups(&g)

	dst := newTarget(32, 32)
	r.Draw(dst, q, &Camera{}, 1)
	for _, x := range []int{1, 21, 25} {
		if got := pixel(dst, x, 1); got != (color.RGBA{R: 255, A: 255}) {
			t.Errorf("sprite at x %d = %v, want red", x, got)
		}
	}
	for _, at := range [][2]int{{18, 1}, {21, 5}} {
		if got := pixel(dst, at[0], at[1]); got.R == 0 || got.G != 0 || got.B != 0 {
			t.Errorf("next to the group's sprite at %v = %v, want a red glow", at, got)
		}
	}
	if got := pixel(dst, 5, 1); got != (color.RGBA{}) {
		t.Errorf("next to the sprite outside the group = %v, want no glow", got)
	}
	with := r.Stats()

	opts.Glow.Strength = 0
	g.Set(group, opts)
	dst.Clear()
	r.Draw(dst, q, &Camera{}, 1)
	if got := pixel(dst, 21, 5); got != (color.RGBA{}) {
		t.Errorf("strength 0: next to the sprite = %v, want no glow", got)
	}
	if got := with.DrawCalls - r.Stats().DrawCalls; got != 5 {
		t.Errorf("a glow costs %d draws, want 5", got)
	}
}
