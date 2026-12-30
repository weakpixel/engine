package particles

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/formats/fxfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
)

// Extract queues one render.KindSprite item for every live
// particle of the [System] it was built with, so the renderer batches them
// (consecutive sprites with the same texture and blend mode share a draw
// call). Run it in the render-prepare stage, right after the SpriteExtract.
//
// Particles with [gfx.ScreenSpace] use logical pixels and skip camera culling.
// World particles that cannot reach into the camera bounds (plus Margin), by their
// sprite's size and their scale, are skipped and counted in
// render.Queue.Culled, once per Run. Fully transparent particles are
// skipped without counting. Run does not allocate.
//
// It needs the same resources as the extract package's systems.
// Without the optional *render.Stores it culls particles by their position
// alone.
type Extract struct {
	// Margin grows the culling rectangle on every side, in world units. The
	// size of a particle needs none; without a *render.Stores resource, set
	// it to about half of the largest particle.
	Margin float32

	view   ecs.View2[gfx.Transform, gfx.ParticleEmitter] // without ScreenSpace
	screen ecs.View3[gfx.Transform, gfx.ParticleEmitter, gfx.ScreenSpace]
	sys    *System
	queue  *render.Queue
	cam    *render.Camera
	size   *extract.Screen
	// sprites gives the size of particles for culling; zero without a
	// Stores resource.
	sprites render.SpriteStore
}

// NewExtract returns the extract for w that draws the particles sys
// simulates.
func NewExtract(w *ecs.World, sys *System) *Extract {
	return &Extract{
		view:   ecs.NewView2[gfx.Transform, gfx.ParticleEmitter](w, ecs.Without[gfx.ScreenSpace]()),
		screen: ecs.NewView3[gfx.Transform, gfx.ParticleEmitter, gfx.ScreenSpace](w, ecs.Without[gfx.ScreenHidden]()),
		sys:    sys,
	}
}

// Init implements system.Initializer.
func (x *Extract) Init(ctx *system.Context) {
	x.queue = ecs.GetResource[render.Queue](ctx.World)
	x.cam = ecs.GetResource[render.Camera](ctx.World)
	x.size = ecs.GetResource[extract.Screen](ctx.World)
	if st := ecs.GetResourceOrNil[render.Stores](ctx.World); st != nil {
		x.sprites = st.Sprites
	}
}

// Run implements system.Runner.
func (x *Extract) Run(*system.Context) {
	bounds := x.cam.DrawBounds(x.size.Size).Grow(x.Margin)
	culled := 0
	for ent, comps := range x.view.Each() {
		t, c := comps.Unpack()
		culled += x.queueEmitter(ent, t, c, render.WorldSpace, bounds)
	}
	for ent, comps := range x.screen.Each() {
		t, c, _ := comps.Unpack()
		culled += x.queueEmitter(ent, t, c, render.ScreenSpace, bounds)
	}
	x.queue.AddCulled(culled)
}

// queueEmitter queues the live particles of the entity ent and returns how
// many it culled.
func (x *Extract) queueEmitter(ent ecs.Entity, t *gfx.Transform, c *gfx.ParticleEmitter, space render.Space, bounds gfx.Rect) (culled int) {
	p := x.sys.poolOf(ent, c.Pool)
	if p == nil {
		return 0
	}
	eff, state := x.sys.effects.Lookup(c.Effect)
	if state != asset.Ready || len(eff.Emitters) != len(p.lanes) {
		return 0 // unloaded or reloaded since the last Run; the system fixes the pool next tick
	}
	for i, l := range p.lanes {
		ee := &eff.Emitters[i]
		resolved := Resolve(ee, c, i)
		culled += x.queueLane(l, &resolved, ee.SpriteRef, ee.ShaderRef, t, c.Layer+resolved.Layer, space, bounds)
	}
	return culled
}

// queueLane queues the live particles of one emitter and returns how many it
// culled.
func (x *Extract) queueLane(l *lane, em *fxfile.Emitter, sprite gfx.SpriteHandle, shader gfx.ShaderHandle, t *gfx.Transform, layer int16, space render.Space, bounds gfx.Rect) (culled int) {
	// A Local particle holds an offset from the emitter, which the
	// interpolation blends along with the emitter itself.
	var off, prevOff gfx.Vec2
	if em.Local {
		off, prevOff = t.Pos, t.PrevPose().Pos
	}
	blend := render.Blend(em.Blend)
	for i := range l.ps {
		q := &l.ps[i]
		pos := q.Pos.Add(off)
		age := q.Age / q.Life
		scale := q.Size.Mul(scaleAt(em, age))
		// Contains first: it inlines, and most particles are on screen.
		if space == render.WorldSpace && !bounds.Contains(pos) && !x.sprites.InView(bounds, sprite, pos, gfx.Vec2{}, scale) {
			culled++
			continue
		}
		color, ok := colorAt(em, age)
		if !ok {
			continue
		}
		x.queue.Push(render.Item{
			Kind: render.KindSprite, Space: space, Layer: layer, SortY: pos.Y,
			Sprite: sprite, Pos: pos, PrevPos: q.PrevPos.Add(prevOff), HasPrev: true,
			Rot: q.Rot, Scale: scale,
			Color: color, Blend: blend,
			Shader: shader, Params: em.Params,
		})
	}
	return culled
}
