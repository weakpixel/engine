package camera

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/xmath"
)

// System moves the render.Camera after the [Target] entity, as configured by
// the [Rig] resource. Run it in the camera stage, after the game moved its
// entities and after the camera's view was recorded for this tick
// (render.Camera.Snapshot; game.Engine does both and runs it first in
// StageCamera). It only assigns Camera.Pos, clears Camera.Prev when it
// snaps (Camera.Jump), and assigns Camera.Rotation while a rotating shake
// runs.
//
// With Rig.Zoom set it also writes Camera.Zoom each tick, and in the
// FollowStatic mode it moves the camera without a target (see those types).
//
// Each tick it picks the target (highest Priority, then lowest entity ID),
// snaps when asked to (Rig.Snap, the first tick with a target after a tick
// without one, Rig.TeleportDistance), otherwise advances the Rig's pipeline
// by the tick's delta, and sets Camera.Pos to the follow position clamped to
// Rig.Reach or Rig.Bounds. It then adds the Rig's shake (see [Shake]); the shake also
// rotates Camera.Rotation by its change since the last tick. Without a
// target it moves Camera.Pos only by the change of the shake offset, so a
// camera the game moves itself shakes too and ends where it started. During a
// [Rig.Glide] the camera is on its way from where it was to that place.
//
// It needs the resources *render.Camera and *extract.Screen; Init creates a
// zero *Rig resource if there is none. Run does not allocate. It panics with
// `camera: unknown follow mode "x"` for an unknown Rig.Mode.
type System struct {
	view   ecs.View2[Target, gfx.Transform]
	cam    *render.Camera
	screen *extract.Screen
	rig    *Rig
}

// NewSystem returns the system for w.
func NewSystem(w *ecs.World) *System {
	return &System{view: ecs.NewView2[Target, gfx.Transform](w)}
}

// Init implements system.Initializer. It caches the resources, so set them
// (and replace the Rig, if at all) before the first Run.
func (s *System) Init(ctx *system.Context) {
	s.cam = ecs.GetResource[render.Camera](ctx.World)
	s.screen = ecs.GetResource[extract.Screen](ctx.World)
	s.rig = ecs.GetResourceOrNil[Rig](ctx.World)
	if s.rig == nil {
		s.rig = &Rig{}
		ecs.SetResource(ctx.World, s.rig)
	}
}

// Run implements system.Runner.
func (s *System) Run(ctx *system.Context) {
	r := s.rig
	dt := float32(ctx.Time.Delta.Seconds())
	r.Mode.Check()
	r.Axes.Check()
	r.Zoom.Check()
	r.glide.begin(s.cam)
	prev := s.cam.Prev
	s.stepView(dt)
	moved := s.follow(dt)
	r.glide.step(s.cam, prev, moved, r.state.view.zoomSet, dt)
}

// follow moves the camera one tick of dt seconds after the target and
// reports whether the rig places it: false without a target.
func (s *System) follow(dt float32) bool {
	r := s.rig
	off, angle := r.shake.step(r.Shake, dt)
	// The rotation is the game's: only the change of the shake angle is
	// applied, with or without a target.
	s.cam.Rotation += angle - r.shake.angle
	_, target, tr, ok := s.pick()
	// The static mode moves the camera with or without a target.
	static := r.Mode == FollowStatic
	if !ok && !static {
		r.state.hadTarget = false
		// The game owns Pos: take back last tick's offset, add this one.
		s.cam.Pos = s.cam.Pos.Add(off.Sub(r.shake.offset))
		r.shake.offset, r.shake.angle = off, angle
		return false
	}
	r.shake.offset, r.shake.angle = off, angle

	st := &r.state
	// hold is where a locked axis stays when there are no bounds to center
	// on: where the camera is.
	hold := st.follow
	if !st.hadTarget {
		hold = s.cam.Pos
	}
	var goal gfx.Vec2
	if static {
		goal = r.stand(hold)
	} else {
		goal = aim(tr.Pos.Add(target.Offset), hold, r.Bounds, r.Axes)
	}

	teleported := !static && r.TeleportDistance > 0 && goal.Sub(st.follow).Len() > r.TeleportDistance
	if st.snap || !st.hadTarget || teleported {
		r.reset(goal)
		s.cam.Pos = s.place(goal, off)
		s.cam.Jump()
		return true
	}

	var vel gfx.Vec2
	if ok && !static && dt > 0 {
		vel = velocity(tr.PrevPose().Pos, tr.Pos, dt)
	}
	s.cam.Pos = s.place(r.step(goal, vel, dt), off)
	return true
}

// stepView brings the eased limits (Reach or Bounds) and the zoom the policy asks for to this
// tick's values and writes Camera.Zoom. It runs before the follow step, so
// the clamp uses this tick's zoom and bounds. Rig.Snap, the first tick, and
// a change to or from zero limits jump; a zero Blend jumps always.
func (s *System) stepView(dt float32) {
	r := s.rig
	v := &r.state.view
	jump := r.state.snap || !v.set
	v.set = true
	f := xmath.ExpFactor(dt, r.blendSeconds())

	limits := r.limits()
	if jump || r.Blend <= 0 || limits == (gfx.Rect{}) || v.limits == (gfx.Rect{}) {
		v.limits = limits
	} else {
		next := v.limits.Lerp(limits, f)
		// float32 stalls short of the goal when a step is below half an
		// ulp (large coordinates): land on it then, too.
		if f > 0 && (next == v.limits || rectNear(next, limits)) {
			next = limits
		}
		v.limits = next
	}

	size := s.cam.ViewportRect(s.screen.Size)
	want := r.Zoom.For(r.Bounds, gfx.Vec2{X: float32(size.Dx()), Y: float32(size.Dy())})
	if want == 0 {
		// Manual, or a fit without bounds: the zoom is the game's. Start
		// from what it is when the policy takes over.
		v.zoomSet = false
		return
	}
	if !v.zoomSet {
		v.zoom, v.zoomSet = s.cam.Zoom, true
		if v.zoom <= 0 {
			v.zoom = 1
		}
	}
	if jump || r.Blend <= 0 {
		v.zoom = want
	} else {
		next := v.zoom + (want-v.zoom)*f
		if f > 0 && (next == v.zoom || abs32(want-next) < settleEps) {
			next = want
		}
		v.zoom = next
	}
	s.cam.Zoom = v.zoom
}

// settleEps is the distance (world units, or zoom) under which an easing
// lands on its goal, so it ends instead of approaching forever.
const settleEps = 1e-3

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// rectNear reports whether every edge of a is within settleEps of b's.
func rectNear(a, b gfx.Rect) bool {
	return abs32(a.Min.X-b.Min.X) < settleEps && abs32(a.Min.Y-b.Min.Y) < settleEps &&
		abs32(a.Max.X-b.Max.X) < settleEps && abs32(a.Max.Y-b.Max.Y) < settleEps
}

// place returns the camera position for the follow position p shaken by
// off: clamped then shaken, or with Shake.InBounds shaken then clamped.
func (s *System) place(p, off gfx.Vec2) gfx.Vec2 {
	if s.rig.Shake.InBounds {
		return s.clamp(p.Add(off))
	}
	return s.clamp(p).Add(off)
}

// Followed returns the position (Transform.Pos, without [Target.Offset]) of
// the target the camera follows, as it is now, and false without a target. In
// the static mode it is the one the camera would follow.
func (s *System) Followed() (gfx.Vec2, bool) {
	_, _, tr, ok := s.pick()
	return tr.Pos, ok
}

// FollowedEntity returns the entity of [System.Followed], and false without a
// target.
func (s *System) FollowedEntity() (ecs.Entity, bool) {
	en, _, _, ok := s.pick()
	return en, ok
}

// pick returns the entity of the target with the highest Priority, ties going
// to the lowest entity ID, with its target and transform, copied.
func (s *System) pick() (ecs.Entity, Target, gfx.Transform, bool) {
	var (
		best   Target
		bestTr gfx.Transform
		bestEn ecs.Entity
		found  bool
	)
	for e, c := range s.view.Each() {
		t := *c.Comp1
		if found && (t.Priority < best.Priority || t.Priority == best.Priority && e.ID > bestEn.ID) {
			continue
		}
		best, bestTr, bestEn, found = t, *c.Comp2, e, true
	}
	return bestEn, best, bestTr, found
}

// clamp applies the eased limits (Rig.Reach or Rig.Bounds, see Rig.Blend) to the view centered on p.
func (s *System) clamp(p gfx.Vec2) gfx.Vec2 {
	b := s.rig.state.view.limits
	if b == (gfx.Rect{}) {
		return p
	}
	return clampToBounds(p, viewHalfSize(s.cam, s.screen.Size), b)
}
