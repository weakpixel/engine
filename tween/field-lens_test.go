package tween

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// mount is a game component with a nested struct, tweened through field
// lenses built from data.
type mount struct {
	Name  string
	Local mountLocal
	ptr   *mountLocal
}

type mountLocal struct {
	Pos  gfx.Vec2
	Fade float32
}

var mountID = ecs.RegisterComp[mount]()

func mountLens[V any](t *testing.T, path string, lerp func(a, b V, t float32) V) *FieldLens[V] {
	t.Helper()
	l, err := NewFieldLens(mountID, reflect.TypeFor[mount](), path, lerp)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestFieldLensMovesNestedField(t *testing.T) {
	pos := mountLens(t, "Local.Pos", LerpVec2)
	fade := mountLens(t, "Local.Fade", LerpFloat)
	if pos.String() != "mount.Local.Pos" {
		t.Errorf("String() = %q", pos.String())
	}
	tests := []struct {
		name  string
		start func(tw *Tweens, e ecs.Entity)
		want  mountLocal
	}{
		{"to", func(tw *Tweens, e ecs.Entity) { ToField(tw, e, pos, gfx.Vec2{X: 20, Y: 4}, 1) }, mountLocal{Pos: gfx.Vec2{X: 20, Y: 4}, Fade: 0.5}},
		{"from", func(tw *Tweens, e ecs.Entity) { FromField(tw, e, fade, 1, 1) }, mountLocal{Pos: gfx.Vec2{X: 10}, Fade: 0.5}},
		{"relative", func(tw *Tweens, e ecs.Entity) { ToField(tw, e, pos, gfx.Vec2{X: 5}, 1).Relative() }, mountLocal{Pos: gfx.Vec2{X: 15}, Fade: 0.5}},
		{"additive stacks", func(tw *Tweens, e ecs.Entity) {
			ToField(tw, e, fade, 1, 1).Relative().Additive()
			ToField(tw, e, fade, 1, 1).Relative().Additive()
		}, mountLocal{Pos: gfx.Vec2{X: 10}, Fade: 2.5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, tw := newTweens()
			e := w.NewEntity(mount{Name: "door", Local: mountLocal{Pos: gfx.Vec2{X: 10}, Fade: 0.5}})
			tt.start(tw, e)
			ticks(tw, 8)
			got := ecs.GetComp[mount](w, e)
			if got.Local != tt.want || got.Name != "door" || tw.Len() != 0 {
				t.Errorf("got %+v (running %d), want %+v", *got, tw.Len(), tt.want)
			}
		})
	}
}

func TestFieldLensOverwriteAndKill(t *testing.T) {
	pos := mountLens(t, "Local.Pos", LerpVec2)
	w, tw := newTweens()
	e := w.NewEntity(mount{})
	first := ToField(tw, e, pos, gfx.Vec2{X: 100}, 1).ID()
	ticks(tw, 1)
	ToField(tw, e, pos, gfx.Vec2{Y: 100}, 1)
	ticks(tw, 1)
	if tw.Running(first) || tw.Len() != 1 {
		t.Fatalf("the second tween on the field did not overwrite the first (running %d)", tw.Len())
	}
	KillField(tw, e, pos)
	if tw.Len() != 0 {
		t.Fatalf("KillField left %d tweens", tw.Len())
	}
}

func TestFieldLensMissingComponent(t *testing.T) {
	fade := mountLens(t, "Local.Fade", LerpFloat)
	w, tw := newTweens()
	e := spawnAt(w, 0) // no mount
	id := ToField(tw, e, fade, 1, 1).ID()
	ticks(tw, 1)
	if tw.Running(id) {
		t.Error("a tween on an entity without the component kept running")
	}
}

func TestNewFieldLensErrors(t *testing.T) {
	mt := reflect.TypeFor[mount]()
	tests := []struct {
		name, path, want string
		build            func(path string) error
	}{
		{"unknown field", "Local.Rot", "mountLocal has no field Rot", vec2Lens},
		{"unexported field", "ptr", "mount has no field ptr", vec2Lens},
		{"through a non-struct", "Name.Len", "Name is a string, not a struct", vec2Lens},
		{"wrong value type", "Local.Fade", "field mount.Local.Fade is float32, not xmath.Vec2", vec2Lens},
		{"empty path", "", "empty path", vec2Lens},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.build(tt.path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	mustPanic(t, "tween: nil lens function", func() { NewFieldLens[float32](mountID, mt, "Local.Fade", nil) })
	mustPanic(t, "tween: nil lens", func() { ToField[float32](nil, ecs.Entity{}, nil, 0, 1) })
}

func vec2Lens(path string) error {
	_, err := NewFieldLens(mountID, reflect.TypeFor[mount](), path, LerpVec2)
	return err
}

// A component ID that does not belong to the type the path was resolved
// in panics instead of writing at the offset into another type's memory.
func TestFieldLensWrongComponentPanics(t *testing.T) {
	wrong, err := NewFieldLens(ecs.RegisterComp[gfx.Transform](), reflect.TypeFor[mount](), "Local.Fade", LerpFloat)
	if err != nil {
		t.Fatal(err)
	}
	w, tw := newTweens()
	e := spawnAt(w, 0)
	ToField(tw, e, wrong, 1, 1)
	mustPanic(t, "tween: field lens mount.Local.Fade used on a component of type gfx.Transform", func() { ticks(tw, 1) })
}

// Both lens kinds run and start tweens without allocating once their
// pools have grown.
func TestLensKindsNoAllocs(t *testing.T) {
	for _, k := range lensKinds(t) {
		t.Run(k.name, func(t *testing.T) {
			w, tw := newTweens()
			for range 50 {
				e := w.NewEntity(gfx.Transform{}, health{})
				k.pos(tw, e, gfx.Vec2{X: 100}, 1).Repeat(-1).Yoyo()
				k.hp(tw, e, 5, 0.5).Repeat(-1).Additive().Relative()
			}
			s := NewSystem(tw)
			ctx := &system.Context{World: w, Time: system.Time{Delta: time.Second / 60}}
			s.Run(ctx)
			if got := testing.AllocsPerRun(200, func() { s.Run(ctx) }); got != 0 {
				t.Errorf("System.Run allocs = %v, want 0", got)
			}
			e := w.NewEntity(gfx.Transform{})
			cycle := func() {
				id := k.pos(tw, e, gfx.Vec2{X: 10}, 0.5).Ease(OutBack).Repeat(1).Yoyo().ID()
				tw.Update(0.1, 0.1)
				tw.Complete(id)
				tw.Update(0, 0)
			}
			cycle()
			if got := testing.AllocsPerRun(200, cycle); got != 0 {
				t.Errorf("start, tick, Complete allocs = %v, want 0", got)
			}
		})
	}
}
