package particles

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/particles/fxfile"
)

var clockEmitter = fxfile.Emitter{Rate: 30, LifeMin: 2, LifeMax: 2, SpeedMin: 10, SpeedMax: 10, Spread: 3}

var clockSeed = gfx.ParticleEmitter{Seed: 7}

// TestZeroDeltaKeepsPools: at a zero delta (the game clock stands still)
// an emitter gets its pool but spawns nothing and does not burst.
func TestZeroDeltaKeepsPools(t *testing.T) {
	w, s, ctx := newTestSystem()
	ctx.Time.Delta = 0
	e := spawnEmitter(w, fxfile.Emitter{Burst: 20, LifeMin: 2, LifeMax: 2}, clockSeed)
	for range 10 {
		s.Run(ctx)
	}
	if em := emitterOf(w, e); em.Live != 0 || em.Time != 0 || s.Pools() != 1 {
		t.Fatalf("Live=%d Time=%v pools=%d at delta 0", em.Live, em.Time, s.Pools())
	}
}

// TestSeekMatchesTicks proves a seek to t equals running t/dt ticks.
func TestSeekMatchesTicks(t *testing.T) {
	w1, s1, ctx1 := newTestSystem()
	e1 := spawnEmitter(w1, clockEmitter, clockSeed)
	for range 90 {
		s1.Run(ctx1)
	}
	w2, s2, ctx2 := newTestSystem()
	c := &Seek{}
	ecs.SetResource(w2, c)
	e2 := spawnEmitter(w2, clockEmitter, clockSeed)
	for range 5 {
		s2.Run(ctx2)
	}
	c.SeekTo(1.5)
	s2.Run(ctx2)
	a, b := emitterOf(w1, e1), emitterOf(w2, e2)
	if a.Live != b.Live || a.Time != b.Time {
		t.Fatalf("ticks: Live=%d Time=%v; seek: Live=%d Time=%v", a.Live, a.Time, b.Live, b.Time)
	}
	pa, pb := s1.poolOf(e1, a.Pool), s2.poolOf(e2, b.Pool)
	la, lb := pa.lanes[0], pb.lanes[0]
	if len(la.ps) == 0 || len(la.ps) != len(lb.ps) {
		t.Fatalf("particles: %d vs %d", len(la.ps), len(lb.ps))
	}
	for i := range la.ps {
		if la.ps[i].Pos != lb.ps[i].Pos {
			t.Fatalf("particle %d at %v vs %v", i, la.ps[i].Pos, lb.ps[i].Pos)
		}
	}
	seekTime := b.Time
	if c.pending {
		t.Error("seek request not consumed")
	}
	s2.Run(ctx2)
	if emitterOf(w2, e2).Time <= seekTime {
		t.Error("simulation did not continue after the seek")
	}
}

// TestDefaultSeekChangesNothing runs the same emitter with no Seek and a
// zero Seek and compares, and checks a tick stays at 0 allocs.
func TestDefaultSeekChangesNothing(t *testing.T) {
	run := func(withSeek bool) (uint16, float32) {
		w, s, ctx := newTestSystem()
		if withSeek {
			ecs.SetResource(w, &Seek{})
		}
		e := spawnEmitter(w, clockEmitter, clockSeed)
		for range 100 {
			s.Run(ctx)
		}
		em := emitterOf(w, e)
		return em.Live, em.Time
	}
	l1, t1 := run(false)
	l2, t2 := run(true)
	if l1 != l2 || t1 != t2 {
		t.Fatalf("no Seek: %d %v; zero Seek: %d %v", l1, t1, l2, t2)
	}
	w, s, ctx := newTestSystem()
	ecs.SetResource(w, &Seek{})
	spawnEmitter(w, clockEmitter, clockSeed)
	s.Run(ctx)
	if n := testing.AllocsPerRun(100, func() { s.Run(ctx) }); n != 0 {
		t.Errorf("Run allocates %v with a zero Seek", n)
	}
}
