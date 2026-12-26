package gfx

import "testing"

func TestPanelScale(t *testing.T) {
	for in, want := range map[Vec2]Vec2{{}: {X: 1, Y: 1}, {X: -2, Y: 3}: {X: 2, Y: 3}} {
		if got := PanelScale(in); got != want {
			t.Errorf("PanelScale(%v) = %v, want %v", in, got, want)
		}
	}
}
