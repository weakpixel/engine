package motion_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/motion"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tween"
)

// linear is a one-second tween of Value with no easing, run once.
func linear(field string, value any) motion.Tween {
	return motion.Tween{Field: field, Value: value, Relative: true, Seconds: 1, Ease: tween.Linear, Loop: motion.Once}
}

func TestPositionOfRoot(t *testing.T) {
	tests := []struct {
		name     string
		relative bool
		start    gfx.Vec2
		value    any
		want     gfx.Vec2
	}{
		{"relative", true, v(10, 20), v(96, 0), v(106, 20)},
		{"absolute", false, v(10, 20), v(96, 0), v(96, 0)},
		{"json map", true, v(0, 0), map[string]any{"X": 5.0, "Y": 6.0}, v(5, 6)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tw := newWorld(t)
			m := linear("", tc.value)
			m.Relative = tc.relative
			e := tw.w.NewEntity(gfx.Transform{Pos: tc.start}, m)
			tw.step(1)
			tw.step(29)
			mid := tw.pos(e)
			tw.step(40)
			if got := tw.pos(e); !near(got.X, tc.want.X, 1e-3) || !near(got.Y, tc.want.Y, 1e-3) {
				t.Errorf("end = %v, want %v", got, tc.want)
			}
			if mid == tc.start || mid == tc.want {
				t.Errorf("halfway at %v: not between %v and %v", mid, tc.start, tc.want)
			}
			if len(tw.reports) != 0 {
				t.Errorf("reports: %q", tw.reports)
			}
		})
	}
}

func TestEmptyValueMovesByDefault(t *testing.T) {
	tw := newWorld(t)
	m := linear("", nil)
	m.Relative = false // an empty Value is relative whatever Relative says
	e := tw.w.NewEntity(gfx.Transform{Pos: v(10, 20)}, m)
	tw.step(80)
	if got, want := tw.pos(e), v(10, 20).Add(motion.DefaultMove); !near(got.X, want.X, 1e-3) || !near(got.Y, want.Y, 1e-3) {
		t.Errorf("pos = %v, want %v", got, want)
	}
}

func TestOtherFields(t *testing.T) {
	tw := newWorld(t)
	sprite := tw.w.NewEntity(gfx.Transform{}, gfx.Sprite{Tint: 0x000000ff}, linear("Sprite.Tint", "#ff0000ff"))
	scale := tw.w.NewEntity(gfx.Transform{Scale: v(1, 1)}, func() motion.Tween {
		m := linear("Transform.Scale", v(2, 3))
		m.Relative = false
		return m
	}())
	rot := tw.w.NewEntity(gfx.Transform{}, linear("Transform.Rot", 1.5))
	gauge := tw.w.NewEntity(meter{Shown: 2}, linear("mtest.Meter.Shown", 8.0))
	tw.step(80)
	if got := ecs.GetComp[gfx.Sprite](tw.w, sprite).Tint; got != 0xff0000ff {
		t.Errorf("tint = %v, want ff0000ff", got)
	}
	if got := ecs.GetComp[gfx.Transform](tw.w, scale).Scale; got != v(2, 3) {
		t.Errorf("scale = %v, want (2, 3)", got)
	}
	if got := ecs.GetComp[gfx.Transform](tw.w, rot).Rot; !near(got, 1.5, 1e-4) {
		t.Errorf("rot = %v, want 1.5", got)
	}
	if got := ecs.GetComp[meter](tw.w, gauge).Shown; !near(got, 10, 1e-4) {
		t.Errorf("meter = %v, want 2 + 8", got)
	}
	if len(tw.reports) != 0 {
		t.Errorf("reports: %q", tw.reports)
	}
}

func TestRelativeChild(t *testing.T) {
	tw := newWorld(t)
	parent := tw.w.NewEntity(gfx.Transform{Pos: v(100, 0)})
	child := tw.w.NewEntity(gfx.Transform{}, hierarchy.Parent{Entity: parent, Local: hierarchy.Local{Pos: v(10, 0)}}, linear("", v(0, 20)))
	tw.step(80)
	if got := ecs.GetComp[hierarchy.Parent](tw.w, child).Local.Pos; !near(got.X, 10, 1e-3) || !near(got.Y, 20, 1e-3) {
		t.Errorf("Local.Pos = %v, want (10, 20)", got)
	}
	// The parent moves on; the child keeps its offset to it.
	ecs.GetComp[gfx.Transform](tw.w, parent).Pos = v(300, 50)
	tw.step(1)
	if got := tw.pos(child); !near(got.X, 310, 1e-3) || !near(got.Y, 70, 1e-3) {
		t.Errorf("world pos = %v, want (310, 70)", got)
	}
}

func TestAbsoluteChildMovesItsTransform(t *testing.T) {
	tw := newWorld(t)
	parent := tw.w.NewEntity(gfx.Transform{Pos: v(100, 0)})
	child := tw.w.NewEntity(gfx.Transform{}, hierarchy.Parent{Entity: parent, Local: hierarchy.Local{PlaceMode: hierarchy.PlaceAbsolute}}, linear("", v(30, 0)))
	tw.step(80)
	if got := tw.pos(child); !near(got.X, 30, 1e-3) {
		t.Errorf("pos = %v, want x 30", got)
	}
}

func TestLoops(t *testing.T) {
	tests := []struct {
		name  string
		loop  motion.Loop
		after int // ticks after the first full second
		want  float32
	}{
		{"once stays", motion.Once, 30, 100},
		{"ping pong comes back", motion.PingPong, 60, 0},
		{"ping pong on the way back", motion.PingPong, 30, 50},
		{"restart jumps back", motion.Restart, 30, 50},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tw := newWorld(t)
			m := linear("", v(100, 0))
			m.Loop = tc.loop
			e := tw.w.NewEntity(gfx.Transform{}, m)
			tw.step(60 + tc.after)
			if got := tw.pos(e).X; !near(got, tc.want, 1.5) {
				t.Errorf("x = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDelay(t *testing.T) {
	tw := newWorld(t)
	m := linear("", v(100, 0))
	m.Delay = 0.5
	e := tw.w.NewEntity(gfx.Transform{}, m)
	tw.step(20)
	if got := tw.pos(e).X; got != 0 {
		t.Errorf("moved to %v during the delay", got)
	}
	tw.step(60)
	if got := tw.pos(e).X; got < 40 {
		t.Errorf("x = %v after the delay, want it on its way", got)
	}
}

func TestStartsOnce(t *testing.T) {
	tw := newWorld(t)
	e := tw.w.NewEntity(gfx.Transform{}, linear("", v(100, 0)))
	tw.step(90)
	// Changing the component during Play does not restart the tween.
	ecs.GetComp[motion.Tween](tw.w, e).Value = v(-100, 0)
	tw.step(30)
	if got := tw.pos(e).X; !near(got, 100, 1e-3) {
		t.Errorf("x = %v, want the tween to have stayed at 100", got)
	}
}

func TestTweenOverwritesGoTween(t *testing.T) {
	tw := newWorld(t)
	e := tw.w.NewEntity(gfx.Transform{})
	tween.To(tw.tweens, e, tween.Pos, v(1000, 0), 10)
	tw.step(2)
	m := linear("", v(50, 0))
	m.Relative = false
	ecs.SetComp(tw.w, e, m)
	tw.step(80)
	if got := tw.pos(e).X; !near(got, 50, 1e-3) {
		t.Errorf("x = %v: the Go tween of Transform.Pos was not overwritten (want 50)", got)
	}
}

// DrivenByTweens: a kinematic body with KinematicTarget carries its rider.
func TestDrivenByTweensCarriesRider(t *testing.T) {
	tw := newWorld(t)
	m := linear("", v(120, 0))
	m.Ease, m.Seconds, m.Loop = tween.InOutSine, 2, motion.PingPong
	platform := tw.w.NewEntity(gfx.Transform{Pos: v(0, 100)},
		collision.Collider{Size: v(64, 8), Category: lWall}, physics.Body{Kind: physics.Kinematic}, physics.Velocity{},
		physics.KinematicTarget{}, m)
	rider := tw.w.NewEntity(gfx.Transform{Pos: v(20, 88)},
		collision.Collider{Size: v(12, 12), Category: lBody, ReactsTo: collision.CategoriesOf(lBody, lWall)},
		physics.Body{GravityScale: 1}, physics.Velocity{}, physics.Contacts{})
	tw.step(20)
	if !ecs.GetComp[physics.Contacts](tw.w, rider).OnGround {
		t.Fatalf("the rider at %v does not stand on the platform at %v", tw.pos(rider), tw.pos(platform))
	}
	off := tw.pos(rider).Sub(tw.pos(platform))
	tw.step(60)
	if tw.pos(platform).X < 30 {
		t.Fatalf("platform at %v, want it on its way to x 120", tw.pos(platform))
	}
	if d := tw.pos(rider).Sub(tw.pos(platform)).Sub(off); d.Len() > 1.5 {
		t.Errorf("the rider slid %v along the platform, want it carried", d)
	}
	if len(tw.reports) != 0 {
		t.Errorf("reports: %q", tw.reports)
	}
}

// Without physics having run, a relative tween still starts at the body.
func TestKinematicTargetSeed(t *testing.T) {
	w := ecs.NewWorld()
	tws := tween.New(w)
	var sched system.Schedule
	sched.AddRunner(motion.NewSystem(w, tws, func(err error) { t.Errorf("report: %v", err) }), tween.NewSystem(tws))
	e := w.NewEntity(gfx.Transform{Pos: v(50, 50)}, physics.Body{Kind: physics.Kinematic}, physics.KinematicTarget{}, linear("", v(10, 0)))
	for range 80 {
		sched.Run(w, tick)
	}
	if got := ecs.GetComp[physics.KinematicTarget](w, e).Target; !near(got.X, 60, 1e-3) || !near(got.Y, 50, 1e-3) {
		t.Errorf("target = %v, want (60, 50)", got)
	}
}

func TestRefusals(t *testing.T) {
	kinematic := physics.Body{Kind: physics.Kinematic}
	tests := []struct {
		name   string
		values func(w *ecs.World) []any
		want   string
	}{
		{"unknown component", func(*ecs.World) []any { return []any{gfx.Transform{}, linear("Nope.X", 1.0)} }, "no component Nope"},
		{"unknown field", func(*ecs.World) []any { return []any{gfx.Transform{}, linear("Transform.Nope", 1.0)} }, "has no field Nope"},
		{"not a tweenable kind", func(*ecs.World) []any { return []any{meter{}, linear("mtest.Meter.Count", 1.0)} }, "it is a int32"},
		{"object lacks the component", func(*ecs.World) []any { return []any{gfx.Transform{}, linear("Sprite.Tint", "#ffffffff")} }, "has no Sprite component"},
		{"wrong value shape", func(*ecs.World) []any { return []any{gfx.Transform{}, linear("", "far")} }, "is not a Vec2"},
		{"empty value", func(*ecs.World) []any { return []any{gfx.Sprite{}, linear("Sprite.Tint", nil)} }, "Value is empty"},
		{"field without a path", func(*ecs.World) []any { return []any{gfx.Transform{}, linear("Transform", 1.0)} }, "want a component key and a path"},
		{"kinematic without target", func(*ecs.World) []any { return []any{gfx.Transform{}, kinematic, linear("", v(1, 0))} }, "would teleport a kinematic body"},
		{"kinematic with explicit Transform.Pos", func(*ecs.World) []any {
			return []any{gfx.Transform{}, kinematic, physics.KinematicTarget{}, linear("Transform.Pos", v(1, 0))}
		}, "would teleport a kinematic body"},
		{"kinematic child", func(w *ecs.World) []any {
			parent := w.NewEntity(gfx.Transform{})
			return []any{gfx.Transform{}, kinematic, physics.KinematicTarget{}, hierarchy.Parent{Entity: parent}, linear("", v(1, 0))}
		}, "kinematic body on a child that follows its parent"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tw := newWorld(t)
			tw.w.NewEntity(tc.values(tw.w)...)
			tw.step(30)
			tw.oneReport(tc.want) // reported once, not every tick
		})
	}
}

func TestKinematicChildMayTweenOtherFields(t *testing.T) {
	tw := newWorld(t)
	parent := tw.w.NewEntity(gfx.Transform{})
	tw.w.NewEntity(gfx.Transform{}, gfx.Sprite{}, physics.Body{Kind: physics.Kinematic}, hierarchy.Parent{Entity: parent}, linear("Sprite.Tint", "#ff0000ff"))
	tw.step(5)
	if len(tw.reports) != 0 {
		t.Errorf("reports: %q", tw.reports)
	}
}

func TestCheck(t *testing.T) {
	for _, ok := range []string{"Sprite.Tint", "Parent.Local.Pos", "mtest.Meter.Shown", "KinematicTarget.Target"} {
		if err := motion.Check(ok); err != nil {
			t.Errorf("Check(%q) = %v", ok, err)
		}
	}
	if err := motion.Check("Sprite.Nope"); err == nil {
		t.Error("Check(Sprite.Nope) = nil")
	}
}

func TestTickAllocs(t *testing.T) {
	tw := newWorld(t)
	for range 20 {
		m := linear("", v(10, 0))
		m.Loop = motion.PingPong
		tw.w.NewEntity(gfx.Transform{}, m)
	}
	tw.w.NewEntity(gfx.Transform{}, linear("Nope.X", 1.0)) // refused: also steady
	tw.step(3)
	ctx := &system.Context{World: tw.w, Time: system.Time{Delta: tick}}
	if n := testing.AllocsPerRun(100, func() { tw.motion.Run(ctx) }); n != 0 {
		t.Errorf("motion tick allocates %v times, want 0", n)
	}
}

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("no panic, want one containing %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want one containing %q", r, want)
		}
	}()
	f()
}

func TestPanics(t *testing.T) {
	w := ecs.NewWorld()
	mustPanic(t, "motion: nil Tweens", func() { motion.NewSystem(w, nil, nil) })
	target, err := motion.TargetOf(reflect.TypeFor[gfx.Transform](), 0, "Pos")
	if err != nil {
		t.Fatal(err)
	}
	mustPanic(t, "motion: field Transform.Pos is a Vec2, not a float32", func() {
		target.StartFloat32(tween.New(w), ecs.Entity{}, 1, 1, false)
	})
}
