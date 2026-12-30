package worldmap

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

func TestInRoomSpace(t *testing.T) {
	tests := []struct {
		name          string
		child, screen bool
		want          bool
	}{
		{name: "root", want: true},
		{name: "child", child: true},
		{name: "screen root", screen: true},
		{name: "screen child", child: true, screen: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := ecs.NewWorld()
			en := ecs.NewEntity1(w, gfx.Transform{})
			if tt.child {
				ecs.SetComp(w, en, hierarchy.Parent{})
			}
			if tt.screen {
				ecs.SetComp(w, en, gfx.ScreenSpace{})
			}
			if got := InRoomSpace(w, en); got != tt.want {
				t.Errorf("InRoomSpace = %v, want %v", got, tt.want)
			}
		})
	}
}
