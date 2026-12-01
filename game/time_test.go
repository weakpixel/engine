package game

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/anim"
	"github.com/weakpixel/engine/camera"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/physics"
	"github.com/weakpixel/engine/tween"
)

const testTick = time.Second / 60

// clipFiles adds a two-frame looping clip "chars/hero.aseprite.json#idle"
// (one second per frame) to fs.
func clipFiles(t *testing.T, fs fstest.MapFS) fstest.MapFS {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if fs == nil {
		fs = fstest.MapFS{}
	}
	fs["chars/hero.png"] = &fstest.MapFile{Data: buf.Bytes()}
	fs["chars/hero.aseprite.json"] = &fstest.MapFile{Data: []byte(`{"frames":{` +
		`"hero 0.aseprite":{"frame":{"x":0,"y":0,"w":4,"h":4},"duration":1000},` +
		`"hero 1.aseprite":{"frame":{"x":4,"y":0,"w":4,"h":4},"duration":1000}},` +
		`"meta":{"image":"hero.png","frameTags":[{"name":"idle","from":0,"to":1,"direction":"forward"}]}}`)}
	return fs
}

// timeEngine is an engine with the hero clip and the sparks effect.
func timeEngine(t *testing.T, cfg Config) *Engine {
	t.Helper()
	cfg.FS = clipFiles(t, fxFiles(fxfile.Emitter{Rate: 120, LifeMin: 10, LifeMax: 10, SpeedMin: 10, SpeedMax: 20}))
	cfg.Width, cfg.Height = 64, 32
	return newCameraEngine(t, cfg)
}

// spawnAnimated spawns an entity playing the hero clip; extra components
// come along.
func spawnAnimated(t *testing.T, e *Engine) ecs.Entity {
	t.Helper()
	h, err := anim.LoadClipSetSync(e.Assets().Global(), "chars/hero.aseprite.json")
	if err != nil {
		t.Fatal(err)
	}
	clip := anim.ClipSetStoreOf(e.Assets()).Get(h).Clips["idle"]
	return ecs.NewEntity2(e.World(), gfx.Animator{Clip: clip}, gfx.Sprite{})
}

func animTime(e *Engine, en ecs.Entity) time.Duration {
	return ecs.GetComp[gfx.Animator](e.World(), en).Time
}

func posX(e *Engine, en ecs.Entity) float32 {
	return ecs.GetComp[gfx.Transform](e.World(), en).Pos.X
}

func TestTimeResource(t *testing.T) {
	e := timeEngine(t, Config{})
	if got := ecs.GetResource[gfx.Time](e.World()); got != e.Time() {
		t.Fatalf("gfx.Time resource %p, Engine.Time %p", got, e.Time())
	}
	var seen system.Time
	e.AddSystem(StageSimulate, func(ctx *system.Context) { seen = ctx.Time })
	e.SetTimeScale(0.5)
	update(t, e, 2)
	tm := e.Time()
	if tm.Unscaled != testTick || tm.Delta != testTick/2 || tm.Scale != 0.5 {
		t.Errorf("Time = %+v, want Unscaled %v, Delta %v, Scale 0.5", *tm, testTick, testTick/2)
	}
	if tm.Elapsed != testTick || tm.UnscaledElapsed != 2*testTick {
		t.Errorf("Elapsed %v, UnscaledElapsed %v; want %v and %v", tm.Elapsed, tm.UnscaledElapsed, testTick, 2*testTick)
	}
	if seen.Delta != testTick/2 {
		t.Errorf("a game system saw delta %v, want the scaled %v", seen.Delta, testTick/2)
	}
}

func TestSetTimeScaleNegativePanics(t *testing.T) {
	e := timeEngine(t, Config{})
	mustPanic(t, "game: negative time scale", func() { e.SetTimeScale(-1) })
	if e.TimeScale() != 1 {
		t.Errorf("TimeScale = %v, want the default 1", e.TimeScale())
	}
}

// TestTimeScaleHalf: at 0.5 an Animator and a tween advance by half.
func TestTimeScaleHalf(t *testing.T) {
	e := timeEngine(t, Config{})
	an := spawnAnimated(t, e)
	tw := ecs.NewEntity1(e.World(), gfx.Transform{})
	tween.To(e.Tweens(), tw, tween.Pos, gfx.Vec2{X: 100}, 1)
	e.SetTimeScale(0.5)
	update(t, e, 30)
	if got, want := animTime(e, an), 30*testTick/2; got != want {
		t.Errorf("Animator.Time = %v, want %v", got, want)
	}
	if got := posX(e, tw); got < 24.9 || got > 25.1 {
		t.Errorf("tween x = %v after half a second at scale 0.5, want 25", got)
	}
}

// TestTimeScaleZero: at scale 0 animations, particles (no burst), tweens,
// the follow camera and movement stand still; scale 1 resumes them.
func TestTimeScaleZero(t *testing.T) {
	e := timeEngine(t, Config{CameraRig: camera.Rig{Mode: camera.FollowSmooth, Smooth: camera.Smooth{Time: time.Second}}})
	an := spawnAnimated(t, e)
	fx := spawnEmitter(t, e)
	tw := ecs.NewEntity1(e.World(), gfx.Transform{})
	tween.To(e.Tweens(), tw, tween.Pos, gfx.Vec2{X: 100}, 1)
	mover := ecs.NewEntity2(e.World(), gfx.Transform{}, physics.Velocity{Vel: gfx.Vec2{X: 60}})
	ecs.NewEntity2(e.World(), camera.Target{}, gfx.Transform{Pos: gfx.Vec2{X: 30}})
	e.AddRunner(StageSimulate, physics.NewMoveSystem(e.World()))
	update(t, e, 5)

	e.SetTimeScale(0)
	update(t, e, 1)
	at, live, tx, mx, cam := animTime(e, an), ecs.GetComp[gfx.Particles](e.World(), fx).Live, posX(e, tw), posX(e, mover), e.Camera().Pos
	first := *e.queue.At(0)
	update(t, e, 30)
	if got := animTime(e, an); got != at {
		t.Errorf("Animator.Time moved from %v to %v at scale 0", at, got)
	}
	if got := ecs.GetComp[gfx.Particles](e.World(), fx).Live; got != live {
		t.Errorf("Live = %d after 30 ticks at scale 0, want %d", got, live)
	}
	if got := *e.queue.At(0); got != first {
		t.Errorf("a particle moved at scale 0: %+v, was %+v", got.Pos, first.Pos)
	}
	if got := posX(e, tw); got != tx {
		t.Errorf("tween moved from %v to %v at scale 0", tx, got)
	}
	if got := posX(e, mover); got != mx {
		t.Errorf("MoveSystem moved from %v to %v at scale 0", mx, got)
	}
	if got := e.Camera().Pos; got != cam {
		t.Errorf("follow camera moved from %v to %v at scale 0", cam, got)
	}
	if e.Time().Elapsed != 5*testTick {
		t.Errorf("Elapsed = %v, want %v (stands at scale 0)", e.Time().Elapsed, 5*testTick)
	}

	e.SetTimeScale(1)
	update(t, e, 5)
	if animTime(e, an) <= at || posX(e, tw) <= tx || posX(e, mover) <= mx {
		t.Error("time did not resume at scale 1")
	}
	if got := ecs.GetComp[gfx.Particles](e.World(), fx).Live; got <= live {
		t.Errorf("Live = %d after resuming, want more than %d", got, live)
	}
}

// TestHitStop: scale 0 for three ticks, counted on the unscaled clock.
func TestHitStop(t *testing.T) {
	e := timeEngine(t, Config{})
	an := spawnAnimated(t, e)
	var stopUntil time.Duration
	e.AddSystem(StageSimulate, func(ctx *system.Context) {
		eng, tm := EngineOf(ctx), ecs.GetResource[gfx.Time](ctx.World)
		switch {
		case tm.UnscaledElapsed == 2*testTick: // the hit
			stopUntil = tm.UnscaledElapsed + 3*testTick
			eng.SetTimeScale(0)
		case stopUntil > 0 && tm.UnscaledElapsed >= stopUntil:
			stopUntil = 0
			eng.SetTimeScale(1)
		}
	})
	update(t, e, 10)
	if got, want := animTime(e, an), 7*testTick; got != want {
		t.Errorf("Animator.Time = %v after 10 ticks with a three-tick hit-stop, want %v", got, want)
	}
}

// TestHoldKeepsTime: Hold stops game logic, not time.
func TestHoldKeepsTime(t *testing.T) {
	e := timeEngine(t, Config{})
	an := spawnAnimated(t, e)
	release := e.Hold()
	defer release()
	update(t, e, 6)
	if got := animTime(e, an); got != 6*testTick {
		t.Errorf("Animator.Time = %v under Hold, want %v", got, 6*testTick)
	}
}

func TestTickNoAllocsScaled(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	e := timeEngine(t, Config{})
	spawnAnimated(t, e)
	spawnEmitter(t, e)
	e.SetTimeScale(0.5)
	update(t, e, 10)
	if n := testing.AllocsPerRun(20, func() { e.Update() }); n != 0 {
		t.Fatalf("allocs per scaled tick = %v, want 0", n)
	}
	e.SetTimeScale(0)
	update(t, e, 1)
	if n := testing.AllocsPerRun(20, func() { e.Update() }); n != 0 {
		t.Fatalf("allocs per tick at scale 0 = %v, want 0", n)
	}
}
