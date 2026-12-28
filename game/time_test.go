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
	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/formats/fxfile"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tween"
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
	var seen Time
	e.AddSystem(StageSimulate, "read time", func(ctx *Context) { seen = ctx.Time })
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
	e.AddRunner(StageSimulate, "physics move", Wrap(physics.NewMoveSystem(e.World())))
	update(t, e, 5)

	e.SetTimeScale(0)
	update(t, e, 1)
	at, live, tx, mx, cam := animTime(e, an), ecs.GetComp[gfx.ParticleEmitter](e.World(), fx).Live, posX(e, tw), posX(e, mover), e.Camera().Pos
	first := *e.queue.At(0)
	update(t, e, 30)
	if got := animTime(e, an); got != at {
		t.Errorf("Animator.Time moved from %v to %v at scale 0", at, got)
	}
	if got := ecs.GetComp[gfx.ParticleEmitter](e.World(), fx).Live; got != live {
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
	if got := ecs.GetComp[gfx.ParticleEmitter](e.World(), fx).Live; got <= live {
		t.Errorf("Live = %d after resuming, want more than %d", got, live)
	}
}

// TestHitStop: scale 0 for three ticks, counted on the unscaled clock.
func TestHitStop(t *testing.T) {
	e := timeEngine(t, Config{})
	an := spawnAnimated(t, e)
	var stopUntil time.Duration
	e.AddSystem(StageSimulate, "hit stop", func(ctx *Context) {
		eng, tm := ctx.Engine, ecs.GetResource[gfx.Time](ctx.World)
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

// spawnUnscaled spawns an entity playing the hero clip on real time.
func spawnUnscaled(t *testing.T, e *Engine) ecs.Entity {
	t.Helper()
	en := spawnAnimated(t, e)
	ecs.SetComp(e.World(), en, gfx.UnscaledTime{})
	return en
}

// TestPauseTimeScene: a PauseTime scene stops the clock for what is under
// it, keeps marked entities and Unscaled tweens moving, runs its own systems
// on real time, and popping it restores the game's scale.
func TestPauseTimeScene(t *testing.T) {
	e := timeEngine(t, Config{})
	stopped, marked := spawnAnimated(t, e), spawnUnscaled(t, e)
	cursor := ecs.NewEntity1(e.World(), gfx.Transform{})
	var rootDelta, pauseDelta time.Duration
	e.AddSystem(StageSimulate, "read delta", func(ctx *Context) { rootDelta = ctx.Time.Delta })
	pause := NewScene("pause", SceneOptions{UpdateBelow: true, DrawBelow: true, PauseTime: true})
	pause.AddSystem(StageSimulate, "read delta", func(ctx *Context) { pauseDelta = ctx.Time.Delta })
	e.SetTimeScale(0.5)
	update(t, e, 2)

	e.Push(pause)
	update(t, e, 1)
	tween.To(e.Tweens(), cursor, tween.Pos, gfx.Vec2{X: 100}, 1).Unscaled()
	at, mt := animTime(e, stopped), animTime(e, marked)
	update(t, e, 6)
	if got := animTime(e, stopped); got != at {
		t.Errorf("Animator under the pause scene moved from %v to %v", at, got)
	}
	if got := animTime(e, marked); got != mt+6*testTick {
		t.Errorf("marked Animator.Time = %v, want %v (real time)", got, mt+6*testTick)
	}
	if got := posX(e, cursor); got < 9.9 || got > 10.1 {
		t.Errorf("Unscaled tween x = %v after 6 real ticks, want 10", got)
	}
	if rootDelta != 0 || pauseDelta != testTick {
		t.Errorf("deltas: root %v, pause scene %v; want 0 and %v", rootDelta, pauseDelta, testTick)
	}
	if e.Time().Scale != 0 || e.TimeScale() != 0.5 {
		t.Errorf("effective scale %v, game scale %v; want 0 and 0.5", e.Time().Scale, e.TimeScale())
	}

	e.Pop()
	update(t, e, 2)
	if e.Time().Scale != 0.5 || rootDelta != testTick/2 {
		t.Errorf("after Pop: scale %v, root delta %v; want 0.5 and %v", e.Time().Scale, rootDelta, testTick/2)
	}
	if got := animTime(e, stopped); got != at+testTick {
		t.Errorf("Animator.Time = %v after Pop, want %v", got, at+testTick)
	}
	if got := animTime(e, marked); got != mt+8*testTick {
		t.Errorf("marked Animator.Time = %v after Pop, want %v", got, mt+8*testTick)
	}
}

// TestPauseTimeSceneBelow: a scene pushed over the pause scene also runs on
// real time, and time stays stopped.
func TestPauseTimeSceneBelow(t *testing.T) {
	e := timeEngine(t, Config{})
	var optsDelta time.Duration
	opts := NewScene("options", SceneOptions{})
	opts.AddSystem(StageSimulate, "read delta", func(ctx *Context) { optsDelta = ctx.Time.Delta })
	e.Push(NewScene("pause", SceneOptions{PauseTime: true}))
	e.Push(opts)
	update(t, e, 2)
	if e.Time().Scale != 0 || optsDelta != testTick {
		t.Errorf("scale %v, options delta %v; want 0 and %v", e.Time().Scale, optsDelta, testTick)
	}
}

// TestUnscaledParticles: a marked emitter keeps simulating at scale 0.
func TestUnscaledParticles(t *testing.T) {
	e := timeEngine(t, Config{})
	fx := spawnEmitter(t, e)
	ecs.SetComp(e.World(), fx, gfx.UnscaledTime{})
	e.SetTimeScale(0)
	update(t, e, 10)
	if p := ecs.GetComp[gfx.ParticleEmitter](e.World(), fx); p.Live == 0 || p.Time < 0.16 {
		t.Errorf("marked emitter: Live %d, Time %v after 10 ticks at scale 0; want it running", p.Live, p.Time)
	}
}

func TestPauseTimeTickNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	e := timeEngine(t, Config{})
	spawnAnimated(t, e)
	spawnUnscaled(t, e)
	fx := spawnEmitter(t, e)
	ecs.SetComp(e.World(), fx, gfx.UnscaledTime{})
	spawnEmitter(t, e)
	for i := range 10 {
		en := ecs.NewEntity1(e.World(), gfx.Transform{Pos: gfx.Vec2{X: float32(i)}})
		tween.To(e.Tweens(), en, tween.Pos, gfx.Vec2{X: 50}, 0.5).Repeat(-1).Yoyo().Unscaled()
		tween.To(e.Tweens(), en, tween.Tint, gfx.RGBA(255, 255, 255, 0), 0.3).Repeat(-1)
	}
	pause := NewScene("pause", SceneOptions{UpdateBelow: true, DrawBelow: true, PauseTime: true})
	pause.AddSystem(StageSimulate, "noop", func(*Context) {})
	e.Push(pause)
	update(t, e, 10)
	if n := testing.AllocsPerRun(20, func() { e.Update() }); n != 0 {
		t.Fatalf("allocs per tick under a PauseTime scene = %v, want 0", n)
	}
}
