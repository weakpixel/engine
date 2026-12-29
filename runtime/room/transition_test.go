package room

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// recorder is a Transition that records its calls.
type recorder struct {
	calls  []string
	frames []Frame
}

func (r *recorder) Begin(f *Frame) {
	r.calls = append(r.calls, "begin")
	r.frames = append(r.frames, *f)
}
func (r *recorder) Update(f *Frame) {
	r.calls = append(r.calls, "update")
	r.frames = append(r.frames, *f)
}
func (r *recorder) End(f *Frame) { r.calls = append(r.calls, "end"); r.frames = append(r.frames, *f) }

func TestTransitionCalls(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	rec := &recorder{}
	en.rooms.Register("rec", rec)
	en.rooms.GoTo("b", "from-a", With("rec"), Seconds(0.05, 0.05))
	en.idle(t)
	if rec.calls[0] != "begin" || rec.calls[len(rec.calls)-1] != "end" {
		t.Fatalf("calls %v", rec.calls)
	}
	for _, c := range rec.calls[1 : len(rec.calls)-1] {
		if c != "update" {
			t.Fatalf("calls %v: want begin, updates, end", rec.calls)
		}
	}
	// Coverage rises to 1 in Out, stays there in Wait and falls in In; the
	// swap happens while covered.
	var last float32
	seen := map[Phase]bool{}
	for i, f := range rec.frames[:len(rec.frames)-1] {
		seen[f.Phase] = true
		switch f.Phase {
		case Out:
			if f.T < last {
				t.Fatalf("frame %d: T fell from %v to %v during Out", i, last, f.T)
			}
		case Wait:
			if f.T != 1 || f.Progress != 1 {
				t.Fatalf("frame %d: Wait at %v", i, f.T)
			}
		}
		last = f.T
		if f.From != "a" || f.To != "b" || f.Spawn != "from-a" || f.Engine != en.e {
			t.Fatalf("frame %d: %+v", i, f)
		}
	}
	if !seen[Out] || !seen[Wait] || !seen[In] {
		t.Fatalf("phases seen %v", seen)
	}
	if end := rec.frames[len(rec.frames)-1]; end.Phase != Idle || end.Progress != 0 {
		t.Fatalf("End frame %+v", end)
	}
}

// TestFocus: the focus is the hero on screen, in the old room while
// covering and in the new one while uncovering.
func TestFocus(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	rec := &recorder{}
	en.rooms.Register("rec", rec)
	en.rooms.GoTo("b", "from-a", With("rec"), Seconds(0.05, 0.05))
	en.idle(t)
	screen := ecsScreen(en)
	for _, f := range rec.frames[:len(rec.frames)-1] {
		if f.Phase == In {
			// In runs after the swap and the camera snap: the hero at (5, 5)
			// is where the camera puts it.
			want := en.e.Camera().WorldToScreen(gfx.Vec2{X: 5, Y: 5}, screen)
			if f.Focus != want {
				t.Fatalf("focus %v during In, want %v", f.Focus, want)
			}
		}
	}
}

func TestFade(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	post := en.e.Post()
	en.rooms.GoTo("", "back", Seconds(0.1, 0.1))
	en.update(t, 3)
	f := en.rooms.run.frame
	if want := uint8(255*f.Progress + 0.5); uint8(post.Fade) != want || post.Fade&^0xff != gfx.Black&^0xff {
		t.Fatalf("Fade %#x at progress %v, want black with alpha %d", post.Fade, f.Progress, want)
	}
	en.idle(t)
	if post.Fade != 0 {
		t.Fatalf("Fade %#x after the transition, want 0", post.Fade)
	}
}

func TestShaderTransition(t *testing.T) {
	en := newEnv(t, Config{})
	tr := Shader(en.e, "global/fx/t.kage").(*shader)
	en.rooms.Register("t", tr)
	en.start(t)
	en.tickUntil(t, "the shader", func() bool { return en.e.Stores().Shaders().Ready(tr.h) })
	post := en.e.Post()
	post.Passes = []render.Pass{{}} // a pass of the game's own stays first
	en.rooms.GoTo("b", "from-a", With("t"), Seconds(0.1, 0.1))
	if n := len(post.Passes); n != 3 || post.Passes[1].Off {
		t.Fatalf("passes %+v in the tick of GoTo, want the game's, the running copy and the shader's", post.Passes)
	}
	en.update(t, 2)
	if len(post.Passes) != 3 || post.Passes[2].Shader != tr.h {
		t.Fatalf("passes %+v, want the game's pass, the copy and the transition's", post.Passes)
	}
	still := post.Passes[1].Out
	if c := post.Passes[1]; c.Src != render.TargetChain || still == 0 || c.Off {
		t.Fatalf("copy pass %+v during Out, want a running copy of the chain, the game's passes included, into a target", c)
	}
	if e := post.Passes[2].Extra; e != [3]render.TargetID{still} {
		t.Fatalf("shader Extra %v, want the old room's still %d", e, still)
	}
	f := en.rooms.run.frame
	if p := post.Passes[2].Params; p != [4]float32{f.Progress, f.Focus.X, f.Focus.Y, 0} {
		t.Fatalf("Params %v, frame %+v", p, f)
	}
	en.tickUntil(t, "In", func() bool { return en.rooms.Phase() == In })
	if !post.Passes[1].Off {
		t.Fatal("the copy runs in the tick of the swap: the frame then shows the new room")
	}
	en.tickUntil(t, "In under way", func() bool { return en.rooms.run.frame.Progress < 1 })
	if w := post.Passes[2].Params[3]; w != 1 {
		t.Fatalf("Params.w = %v during In, want 1", w)
	}
	if !post.Passes[1].Off {
		t.Fatal("the copy runs during In: it would copy the new room over the old one")
	}
	en.idle(t)
	if len(post.Passes) != 1 || post.Passes[0].Shader != (gfx.ShaderHandle{}) {
		t.Fatalf("passes %+v after the transition, want only the game's", post.Passes)
	}
	// The next transition copies into the same target.
	en.rooms.GoTo("a", "back", With("t"), Seconds(0.1, 0.1))
	if len(post.Passes) != 3 || post.Passes[1].Out != still || len(post.Targets) != 1 {
		t.Fatalf("passes %+v, targets %d: want the still target again", post.Passes, len(post.Targets))
	}
	en.idle(t)
}

// TestShaderTransitionReconfigurePost: a new list of post effects that comes in
// during a transition does not touch the passes of the transition.
func TestShaderTransitionReconfigurePost(t *testing.T) {
	en := newEnv(t, Config{})
	tr := Shader(en.e, "global/fx/t.kage").(*shader)
	en.rooms.Register("t", tr)
	en.start(t)
	en.tickUntil(t, "the shader", func() bool { return en.e.Stores().Shaders().Ready(tr.h) })
	post := en.e.Post()
	en.rooms.GoTo("b", "from-a", With("t"), Seconds(0.2, 0.2))
	en.update(t, 1)
	// The same shader as the transition's: it must not take the effect for its
	// own pass.
	err := en.e.ReconfigurePost([]game.PostEffect{{Name: "bloom", Bloom: &render.BloomOptions{}}, {Name: "t", Shader: "global/fx/t.kage", Params: [4]float32{9}}})
	if err != nil {
		t.Fatal(err)
	}
	en.tickUntil(t, "the new effects", func() bool { return !en.e.PostPending() })
	if !en.rooms.Busy() || len(post.Passes) != 2 || post.Passes[1].Shader != tr.h || len(post.Before.Passes) != 6 {
		t.Fatalf("busy %v, passes %+v, effects %+v", en.rooms.Busy(), post.Passes, post.Before.Passes)
	}
	en.idle(t)
	if len(post.Passes) != 0 || en.e.PostParam("t", 0) != 9 || !en.e.HasPost("bloom") {
		t.Errorf("after the transition: passes %+v, effects %+v", post.Passes, post.Before.Passes)
	}
}

// TestShaderNotLoaded: a shader that is not ready fades instead.
func TestShaderNotLoaded(t *testing.T) {
	en := newEnv(t, Config{})
	en.rooms.Register("missing", Shader(en.e, "global/fx/missing.kage"))
	en.start(t)
	en.rooms.GoTo("", "back", With("missing"), Seconds(0.1, 0.1))
	en.update(t, 3)
	if post := en.e.Post(); len(post.Passes) != 0 || post.Fade&0xff == 0 {
		t.Fatalf("passes %d fade %#x, want the fade fallback", len(post.Passes), post.Fade)
	}
	en.idle(t)
}

func TestUnknownTransition(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	for range 2 {
		en.rooms.GoTo("", "back", With("nope"), Seconds(0.05, 0.05))
		en.update(t, 2)
		if en.e.Post().Fade&0xff == 0 {
			t.Fatal("an unknown transition did not use the default fade")
		}
		en.idle(t)
	}
	if len(en.errs) != 1 || !strings.Contains(en.errs[0].Error(), `unknown transition "nope", using "fade"`) {
		t.Fatalf("errors %v, want one unknown-transition error", en.errs)
	}
}

func TestFunc(t *testing.T) {
	en := newEnv(t, Config{Default: "zoom"})
	var last Frame
	calls := 0
	en.rooms.Register("zoom", Func(func(f *Frame) { last, calls = *f, calls+1 }))
	en.start(t) // Start always cuts
	if calls != 0 {
		t.Fatalf("Start ran the default transition %d times", calls)
	}
	en.rooms.GoTo("", "back", Seconds(0.05, 0.05))
	en.idle(t)
	if calls < 3 || last.Phase != Idle || last.Progress != 0 {
		t.Fatalf("%d calls, last frame %+v", calls, last)
	}
}

// TestCameraStaysUntilSwap: the room a transition loads does not take the
// camera before the swap. The frames until then are the old room's, and a
// shader transition copies the last of them as the old room's still.
func TestCameraStaysUntilSwap(t *testing.T) {
	// A sprite in room a: its image loads after the room has spawned.
	lamp := `{"layer":"actors","components":{` + transform(30, 30) + `,"Sprite":{"ID":"home/lamp.png"}}}`
	world := *roomFiles(t)[homeKey]
	world.Data = []byte(strings.Replace(string(world.Data), spawnDoc(0, 0, "start"), spawnDoc(0, 0, "start")+","+lamp, 1))
	en := newEnvFiles(t, Config{}, fstest.MapFS{homeKey: &world, "home/lamp.png": tileset(t)})
	en.start(t)
	for _, to := range []string{"b", "a", "b"} { // a and b again: their assets are cached
		old := en.e.CameraRig().Bounds
		en.rooms.GoTo(to, "", Seconds(0.05, 0.05))
		for en.rooms.Phase() != In {
			if b := en.e.CameraRig().Bounds; b != old {
				t.Fatalf("going to %s: camera bounds %v in phase %v, want the old room's %v until the swap", to, b, en.rooms.Phase(), old)
			}
			en.update(t, 1)
		}
		if b, want := en.e.CameraRig().Bounds, en.rooms.Current().Bounds(); b != want {
			t.Fatalf("going to %s: camera bounds %v after the swap, want the new room's %v", to, b, want)
		}
		en.idle(t)
	}
}
