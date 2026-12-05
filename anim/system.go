package anim

import (
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// AnimationSystem advances every entity that has a gfx.Animator and a
// gfx.Sprite: it adds the tick's delta (scaled by Animator.Speed) to
// Animator.Time, looks up the current frame and writes its sprite into
// Sprite.ID. If the frame has a pivot (Frame.Origin, from an *.anim.json
// file), it writes Sprite.Origin too, so a pivoted clip owns the Origin. Run it in the simulate stage, after the AssetSystem so that
// freshly loaded clips are Ready.
//
// It needs the *asset.Server resource. An entity whose clip handle is zero,
// or whose clip is not loaded (yet), keeps its Sprite as it is, so the
// sprite set by the game, or the placeholder, shows until the clip arrives.
// An entity whose Animator.Done is set is skipped. Run does not allocate.
//
// The delta is the game clock's scaled tick (ctx.Time.Delta), so clips slow
// down and stop with the time scale. Entities with the gfx.UnscaledTime marker
// advance by gfx.Time.Unscaled instead (the context's delta in a World
// without the gfx.Time resource).
type AnimationSystem struct {
	// Two views, so an entity's delta comes from the view it is in, with
	// no per-entity lookup: the marked ones are a separate set of
	// archetypes.
	scaled   ecs.View2[gfx.Animator, gfx.Sprite]
	unscaled ecs.View3[gfx.Animator, gfx.Sprite, gfx.UnscaledTime]
	clips    ClipStore
}

// NewAnimationSystem returns the system for w.
func NewAnimationSystem(w *ecs.World) *AnimationSystem {
	return &AnimationSystem{
		scaled:   ecs.NewView2[gfx.Animator, gfx.Sprite](w, ecs.Without[gfx.UnscaledTime]()),
		unscaled: ecs.NewView3[gfx.Animator, gfx.Sprite, gfx.UnscaledTime](w),
	}
}

// Init implements system.Initializer. It caches the Clip store, so register
// the loaders (RegisterLoaders) and set the *asset.Server resource first.
func (s *AnimationSystem) Init(ctx *system.Context) {
	s.clips = ClipStoreOf(ecs.GetResource[asset.Server](ctx.World))
}

// Run implements system.Runner.
func (s *AnimationSystem) Run(ctx *system.Context) {
	for _, c := range s.scaled.Each() {
		s.advance(c.Comp1, c.Comp2, ctx.Time.Delta)
	}
	realDt := ctx.Time.Delta
	if t := ecs.GetResourceOrNil[gfx.Time](ctx.World); t != nil && t.Unscaled > 0 {
		realDt = t.Unscaled
	}
	for _, c := range s.unscaled.Each() {
		s.advance(c.Comp1, c.Comp2, realDt)
	}
}

// advance plays one entity's clip for dt.
func (s *AnimationSystem) advance(an *gfx.Animator, sp *gfx.Sprite, dt time.Duration) {
	if an.Done {
		return
	}
	// Lookup, unlike Get, tells "not loaded" from "loaded": the
	// placeholder clip must not touch the sprite.
	clip, state := s.clips.Lookup(an.Clip)
	if state != asset.Ready || len(clip.Frames) == 0 {
		return
	}
	speed := an.Speed
	if speed <= 0 {
		speed = 1
	}
	an.Time += time.Duration(float64(dt) * float64(speed))
	frame, done := clip.FrameAt(an.Time)
	an.Frame, an.Done = int32(frame), done
	f := &clip.Frames[frame]
	sp.ID = f.Sprite
	// A clip with a pivot (*.anim.json) owns Sprite.Origin; one without
	// leaves the game's Origin alone.
	if f.Origin != (gfx.Vec2{}) {
		sp.Origin = f.Origin
	}
}
