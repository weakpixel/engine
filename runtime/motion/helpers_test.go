package motion_test

import (
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/motion"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tween"
)

const tick = time.Second / 60

// meter is a game component with a float field to tween.
type meter struct {
	Shown float32
	Count int32
}

var meterID = ecs.RegisterComp[meter]()

func init() {
	god.RegisterComponent(god.ComponentSchema{
		Group: "mtest", Name: "Meter", GoType: "motion_test.meter", RuntimeID: meterID,
		Schema: god.MustParseSchema(`{"type":"object","properties":{"Shown":{"type":"number","format":"float"},"Count":{"type":"integer","format":"int32"}}}`),
		Decode: god.DecodeFunc[meter](),
	})
}

var (
	lBody = collision.Category(1)
	lWall = collision.Category(2)
)

func v(x, y float32) gfx.Vec2 { return gfx.Vec2{X: x, Y: y} }

// world is a test World that runs the engine's order for these systems:
// physics (simulate), motion and tweens (camera), then the hierarchy.
type world struct {
	t       *testing.T
	w       *ecs.World
	tweens  *tween.Tweens
	motion  *motion.System
	sched   system.Schedule
	reports []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := ecs.NewWorld()
	tw := &world{t: t, w: w, tweens: tween.New(w)}
	tw.motion = motion.NewSystem(w, tw.tweens, func(err error) { tw.reports = append(tw.reports, err.Error()) })
	tw.sched.AddRunner(physics.NewSystem(w, physics.Config{Gravity: v(0, 980)}))
	tw.sched.AddRunner(tw.motion)
	tw.sched.AddRunner(tween.NewSystem(tw.tweens))
	tw.sched.AddRunner(hierarchy.NewSystem(w))
	return tw
}

func (tw *world) step(n int) {
	for range n {
		tw.sched.Run(tw.w, tick)
	}
}

func (tw *world) pos(e ecs.Entity) gfx.Vec2 { return ecs.GetComp[gfx.Transform](tw.w, e).Pos }

// oneReport fails the test unless exactly one report was made and it
// contains want.
func (tw *world) oneReport(want string) {
	tw.t.Helper()
	if len(tw.reports) != 1 || !strings.Contains(tw.reports[0], want) {
		tw.t.Fatalf("reports = %q, want one containing %q", tw.reports, want)
	}
}

func near(a, b, eps float32) bool { return a-b < eps && b-a < eps }
