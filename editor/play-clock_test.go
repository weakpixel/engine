package editor

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/physics"
)

// TestStopRestoresClock: what Play changed of the time scale and the gravity
// does not reach the next Play, and a freeze ends.
func TestStopRestoresClock(t *testing.T) {
	f := newFixture(t, Config{})
	phys := physics.NewSystem(f.e.World(), physics.Config{Gravity: gfx.Vec2{Y: 980}})
	f.e.SetTimeScale(0.8)
	f.open(`{"objects":[]}`)
	f.s.Play()
	f.e.SetTimeScale(0.2)
	f.e.Freeze(time.Minute)
	phys.SetGravity(gfx.Vec2{Y: -100})
	f.update()
	f.s.Stop()
	if got := f.e.TimeScale(); got != 0.8 {
		t.Errorf("time scale after Stop = %v, want 0.8", got)
	}
	if got := phys.Gravity(); got != (gfx.Vec2{Y: 980}) {
		t.Errorf("gravity after Stop = %v, want (0, 980)", got)
	}
	f.s.Play()
	f.update()
	if got := f.e.Time().Scale; got != 0.8 {
		t.Errorf("the next Play runs at scale %v, want 0.8", got)
	}
}
