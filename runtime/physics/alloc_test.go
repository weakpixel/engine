package physics

import (
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

func TestSystemRunAllocs(t *testing.T) {
	tick := pile(t, 300, 300)
	for range 240 { // warm up: grow every buffer, map and event queue
		tick()
	}
	if a := testing.AllocsPerRun(50, tick); a != 0 {
		t.Errorf("System.Run allocs = %v, want 0", a)
	}
}

func TestMoveSystemAllocs(t *testing.T) {
	w := ecs.NewWorld()
	var sched system.Schedule
	sched.AddRunner(NewMoveSystem(w))
	for i := range 100 {
		w.NewEntity(gfx.Transform{}, Velocity{Vel: v(float32(i), 1)})
	}
	w.NewEntity(gfx.Transform{}, Velocity{}, Body{})
	sched.Run(w, time.Second/60)
	if a := testing.AllocsPerRun(50, func() { sched.Run(w, time.Second/60) }); a != 0 {
		t.Errorf("MoveSystem allocs = %v, want 0", a)
	}
}

func TestMoveAndSlideMoverAllocs(t *testing.T) {
	mw := newMoveWorld(rect(30, -20, 10, 50))
	ecs.SetComp(mw.w, mw.hero, Mover{Pixel: true, CornerCorrect: 2})
	MoveAndSlideMover(mw.w, mw.hero, v(0.1, 0))
	if a := testing.AllocsPerRun(50, func() { MoveAndSlideMover(mw.w, mw.hero, v(0.1, 0)) }); a != 0 {
		t.Errorf("MoveAndSlideMover allocs = %v, want 0", a)
	}
}
