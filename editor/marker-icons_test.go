package editor

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/gfx"
)

// TestMarkerGlyphs keeps the icon table drawable: rectangular glyphs of
// '#' and '.', no wider or taller than the badge minus its border.
func TestMarkerGlyphs(t *testing.T) {
	for _, ic := range append(markerIcons, unknownMarkerIcon) {
		t.Run(ic.component, func(t *testing.T) {
			if ic.width() > markerPx-4 || len(ic.glyph) > markerPx-4 {
				t.Fatalf("glyph %dx%d does not fit a %d px badge", ic.width(), len(ic.glyph), markerPx)
			}
			for _, line := range ic.glyph {
				if len(line) != ic.width() || strings.Trim(line, ".#") != "" {
					t.Fatalf("row %q: want %d of '#' and '.'", line, ic.width())
				}
			}
		})
	}
}

// TestMarkerIconFor picks the icon by the components the object holds, the
// first entry of the table first, and the question mark for anything else.
func TestMarkerIconFor(t *testing.T) {
	w := ecs.NewWorld()
	sound := ecs.NewEntity2(w, gfx.Transform{}, gfx.SoundEmitter{})
	sensor := ecs.NewEntity2(w, gfx.Transform{}, collision.Collider{})
	both := ecs.NewEntity3(w, gfx.Transform{}, collision.Collider{}, gfx.SoundEmitter{})
	plain := ecs.NewEntity1(w, gfx.Transform{})
	for _, tt := range []struct {
		name string
		e    ecs.Entity
		want string
	}{{"runtime/sound", sound, "SoundEmitter"}, {"sensor", sensor, "Collider"}, {"sound first", both, "SoundEmitter"}, {"plain", plain, ""}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := markerIconFor(w, tt.e).component; got != tt.want {
				t.Errorf("icon %q, want %q", got, tt.want)
			}
		})
	}
}

// TestHasArt: only art that draws something visible counts, so an object
// whose art is empty gets a marker icon.
func TestHasArt(t *testing.T) {
	w := ecs.NewWorld()
	for _, tt := range []struct {
		name string
		e    ecs.Entity
		want bool
	}{
		{"sprite without image (placeholder)", ecs.NewEntity2(w, gfx.Transform{}, gfx.Sprite{}), true},
		{"hidden sprite", ecs.NewEntity2(w, gfx.Transform{}, gfx.Sprite{Hidden: true}), false},
		{"hidden panel", ecs.NewEntity2(w, gfx.Transform{}, gfx.NineSlice{Hidden: true}), false},
		{"label with text", ecs.NewEntity2(w, gfx.Transform{}, gfx.Label{Text: "hi"}), true},
		{"label without text", ecs.NewEntity2(w, gfx.Transform{}, gfx.Label{}), false},
		{"emitter without effect", ecs.NewEntity2(w, gfx.Transform{}, gfx.ParticleEmitter{}), false},
		{"transform only", ecs.NewEntity1(w, gfx.Transform{}), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasArt(w, tt.e); got != tt.want {
				t.Errorf("hasArt = %v, want %v", got, tt.want)
			}
		})
	}
}
