package render

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
)

func TestCopies(t *testing.T) {
	for _, tt := range []struct {
		name             string
		at, size, lo, hi float32
		repeat           bool
		from, to         int
	}{
		{"once", 500, 10, 0, 30, false, 0, 1},
		{"from the corner", 0, 10, 0, 30, true, 0, 3},
		{"moved right", 4, 10, 0, 30, true, -1, 3},
		{"moved left", -4, 10, 0, 30, true, 0, 4},
		{"far away", 1000, 10, 0, 30, true, -100, -97},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if from, to := copies(tt.at, tt.size, tt.lo, tt.hi, tt.repeat); from != tt.from || to != tt.to {
				t.Errorf("copies = %d, %d, want %d, %d", from, to, tt.from, tt.to)
			}
		})
	}
}

func TestQueuePanels(t *testing.T) {
	var q Queue
	q.Push(Item{Layer: 2})
	q.PushPanel(Item{Layer: 1}, Panel{Clip: gfx.Rect{Max: gfx.Vec2{X: 1}}})
	q.PushPanel(Item{Layer: 0}, Panel{Clip: gfx.Rect{Max: gfx.Vec2{X: 2}}})
	q.Sort(nil, SpriteStore{})
	for i, want := range []float32{2, 1} {
		if it := q.At(i); it.Kind != KindPanel || q.PanelOf(it).Clip.Max.X != want {
			t.Errorf("item %d draws panel %v, want %v", i, q.PanelOf(it).Clip.Max.X, want)
		}
	}
	q.Reset()
	if len(q.panels) != 0 {
		t.Error("Reset kept the panels")
	}
}
