package room

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// lit gives the world f a light layer that is white, and black in the room
// dark.
func lit(f *fstest.MapFile, dark string) *fstest.MapFile {
	s := strings.Replace(string(f.Data), `"layers":[`, `"layers":[{"id":"lights","kind":"objects","effect":{"clear":"#ffffff"}},`, 1)
	s = strings.Replace(s, `{"id":"`+dark+`",`, `{"id":"`+dark+`","effects":{"lights":{"clear":"#000000"}},`, 1)
	return &fstest.MapFile{Data: []byte(s)}
}

// ambient is the brightness of the light layer.
func (en *env) ambient(t *testing.T) uint8 {
	t.Helper()
	g, ok := en.e.WorldLayerGroup("lights")
	if !ok {
		t.Fatal("no light layer")
	}
	return en.e.Groups().Options(g).Clear.R
}

// TestRoomEffectsAtSwap: the old room's look stays until the swap, and the
// new room's is there in the tick of the swap, before OnEnter.
func TestRoomEffectsAtSwap(t *testing.T) {
	for _, transition := range []string{"fade", "cut"} {
		for _, noCamera := range []bool{false, true} {
			t.Run(fmt.Sprint(transition, " noCamera=", noCamera), func(t *testing.T) {
				var en *env
				atEnter := map[string]uint8{}
				cfg := Config{OnEnter: func(ev Entered) { atEnter[ev.To] = en.ambient(t) }}
				files := fstest.MapFS{forestKey: lit(worldFiles()[forestKey], "loft")}
				en = newEnvGame(t, cfg, files, func(c *game.Config) { c.NoRoomCamera = noCamera })
				en.rooms.Start(forestKey, "", "start")
				en.idle(t)
				goTo := func(id, spawn string, before, after uint8) {
					t.Helper()
					en.rooms.GoTo(id, spawn, With(transition), Seconds(0.05, 0.05))
					en.tickUntil(t, "the swap", func() bool {
						if en.rooms.Room() == id {
							return true
						}
						if got := en.ambient(t); got != before {
							t.Fatalf("ambient %d before the swap to %s, want %d", got, id, before)
						}
						return false
					})
					if got := en.ambient(t); got != after || atEnter[id] != after {
						t.Errorf("%s: ambient %d, in OnEnter %d, want %d", id, got, atEnter[id], after)
					}
					en.idle(t)
				}
				goTo("loft", "from-start", 255, 0)
				goTo("start", "start", 0, 255)
				if err := errors.Join(en.errs...); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// TestRoomEffectsAcrossBorders: a neighbor that loads ahead shows nothing of
// its own; its values come when the hero walks in, on open and slide borders,
// within the time of the config.
func TestRoomEffectsAcrossBorders(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files fstest.MapFS
		cfg   Config
		ticks int // the change takes, at 60 per second
	}{
		{"open", stripFiles(), Config{}, 30},
		{"open, slower", stripFiles(), Config{EffectEase: 1}, 60},
		{"open, at once", stripFiles(), Config{EffectEase: -1}, 0},
		{"slide", slideStrip(), Config{EffectEase: 3}, 30},
		{"slide, at once", slideStrip(), Config{Slide: -1}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.files[stripKey] = lit(tt.files[stripKey], "b")
			s := enterSlides(t, tt.files, func(c *Config) { c.EffectEase, c.Slide = tt.cfg.EffectEase, tt.cfg.Slide })
			s.walkBy(t, 126, func() {
				if s.ambient(t) != 255 {
					t.Fatalf("hero at %v: b's values show in %s", s.pos(), s.rooms.Room())
				}
			})
			if !strings.Contains(s.loaded(), "b") {
				t.Fatalf("loaded %s, want b ahead", s.loaded())
			}
			cross := func(x float32, room string, want uint8) {
				t.Helper()
				s.walk(gfx.Vec2{X: x, Y: 32})
				s.tickUntil(t, "room "+room, func() bool { return s.rooms.Room() == room })
				ticks := 0
				for now := s.ambient(t); now != want && ticks < 100; ticks++ {
					s.update(t, 1)
					next := s.ambient(t)
					if next == now || (next > now) != (want > now) {
						t.Fatalf("in %s: ambient %d after %d, on the way to %d", room, next, now, want)
					}
					now = next
				}
				// One more or less for rounding.
				if ticks < tt.ticks-1 || ticks > tt.ticks+1 {
					t.Errorf("in %s: the change took %d ticks, want %d", room, ticks, tt.ticks)
				}
				s.idle(t)
			}
			cross(136, "b", 0)
			cross(118, "a", 255)
			s.noErrors(t)
		})
	}
}
