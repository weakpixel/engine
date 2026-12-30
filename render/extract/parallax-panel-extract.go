package extract

import (
	"math"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// ParallaxPanelExtract scrolls the images of every [gfx.ParallaxPanel] by the
// tick's time and queues one item per panel that shows in the camera's view
// and in its room. Panels outside count in render.Queue.Culled and keep
// scrolling; hidden panels are skipped and stand still.
//
// An image is moved against the camera by
//
//	(camera center - panel center) * (1 - Parallax)
//
// with the camera's previous view for the last tick, so it moves smoothly
// between ticks. A panel with a [hierarchy.Parent] sorts by its root's Y, and
// one with [gfx.ScreenSpace] is queued in screen space without parallax. It
// does not allocate.
type ParallaxPanelExtract struct {
	view     ecs.View2[gfx.Transform, gfx.ParallaxPanel]                   // without Parent, ScreenSpace
	children ecs.View3[gfx.Transform, gfx.ParallaxPanel, hierarchy.Parent] // without ScreenSpace
	screen   ecs.View3[gfx.Transform, gfx.ParallaxPanel, gfx.ScreenSpace]
	res      resources
	// sizeOf is res.spriteSize, bound once: a method value made per panel
	// would allocate.
	sizeOf func(gfx.SpriteHandle) gfx.Vec2
}

// NewParallaxPanelExtract returns the system for w.
func NewParallaxPanelExtract(w *ecs.World) *ParallaxPanelExtract {
	s := &ParallaxPanelExtract{
		view:     ecs.NewView2[gfx.Transform, gfx.ParallaxPanel](w, ecs.Without[hierarchy.Parent](), ecs.Without[gfx.ScreenSpace]()),
		children: ecs.NewView3[gfx.Transform, gfx.ParallaxPanel, hierarchy.Parent](w, ecs.Without[gfx.ScreenSpace]()),
		screen:   ecs.NewView3[gfx.Transform, gfx.ParallaxPanel, gfx.ScreenSpace](w, ecs.Without[gfx.ScreenHidden]()),
	}
	s.sizeOf = s.res.spriteSize
	return s
}

// Init implements system.Initializer.
func (s *ParallaxPanelExtract) Init(ctx *system.Context) { s.res.init(ctx.World) }

// Run implements system.Runner.
func (s *ParallaxPanelExtract) Run(ctx *system.Context) {
	dt := float32(ctx.Time.Delta.Seconds())
	bounds := s.res.bounds(0)
	for _, c := range s.view.Each() {
		t, p := c.Unpack()
		s.push(render.WorldSpace, t, p, t.Pos.Y, bounds, dt)
	}
	for _, c := range s.children.Each() {
		t, p, parent := c.Unpack()
		s.push(render.WorldSpace, t, p, childSortY(parent), bounds, dt)
	}
	size := s.res.screen.Size
	screen := gfx.Rect{Max: gfx.Vec2{X: float32(size.X), Y: float32(size.Y)}}
	for _, c := range s.screen.Each() {
		t, p, _ := c.Unpack()
		s.push(render.ScreenSpace, t, p, t.Pos.Y, screen, dt)
	}
}

// push scrolls the panel p by dt seconds and queues it, unless it is outside
// clip, the part of its space that can show.
func (s *ParallaxPanelExtract) push(space render.Space, t *gfx.Transform, p *gfx.ParallaxPanel, sortY float32, clip gfx.Rect, dt float32) {
	if p.Hidden {
		return
	}
	first := p.FirstImage()
	if first.IsZero() {
		return
	}
	size, scale := p.FrameSize(s.sizeOf), gfx.PanelScale(t.Scale)
	item := render.Item{
		Sprite: first, Space: space, Layer: p.Layer, SortY: sortY, Pos: t.Pos, PrevPos: t.Prev.Pos, HasPrev: t.Prev.Set,
		Scale: scale, Origin: p.Origin, Size: size, Color: p.Tint,
		Shader: p.Shader, Params: p.Params,
	}
	out := render.Panel{Clip: clip}
	if space == render.WorldSpace && !p.Room.Empty() {
		out.Clip = clip.Intersect(p.Room)
	}
	now := s.awayFromCenter(space, p, size, scale, t.Pos, s.res.cam.Pos)
	before := s.awayFromCenter(space, p, size, scale, t.PrevPose().Pos, s.res.cam.PrevPose().Pos)
	for i, img := range p.Images() {
		if img.ID.IsZero() {
			continue
		}
		look, step := img.Look, img.Look.Scroll.Mul(dt)
		// The step is taken off before the wrap, so that the tick of a wrap
		// moves the image like any other.
		moved := p.Scrolled[i].Add(step)
		out.Images[i] = render.PanelImage{
			Sprite:     img.ID,
			Offset:     look.Offset.Add(moved).Add(parallaxShift(now, look.Parallax)),
			PrevOffset: look.Offset.Add(moved.Sub(step)).Add(parallaxShift(before, look.Parallax)),
			RepeatX:    look.RepeatX || moved.X != 0 || look.Scroll.X != 0,
			RepeatY:    look.RepeatY || moved.Y != 0 || look.Scroll.Y != 0,
			Color:      look.Tint,
		}
		p.Scrolled[i] = wrap(moved, s.sizeOf(img.ID))
	}
	// Where the frame is during the tick: at the current and the last pose.
	frame := frameAt(t.Pos, p.Origin, size, scale).Union(frameAt(t.PrevPose().Pos, p.Origin, size, scale))
	if out.Clip.Empty() || !frame.Overlaps(out.Clip) {
		s.res.queue.AddCulled(1)
		return
	}
	s.res.queue.PushPanel(item, out)
}

// awayFromCenter is how far the camera at cam is from the center of the panel
// at pos, in panel pixels; zero in screen space, which has no camera.
func (s *ParallaxPanelExtract) awayFromCenter(space render.Space, p *gfx.ParallaxPanel, size, scale, pos, cam gfx.Vec2) gfx.Vec2 {
	if space == render.ScreenSpace {
		return gfx.Vec2{}
	}
	d := cam.Sub(frameAt(pos, p.Origin, size, scale).Center())
	return gfx.Vec2{X: d.X / scale.X, Y: d.Y / scale.Y}
}

// parallaxShift moves an image with the given parallax for a camera that is
// away from the panel's center.
func parallaxShift(away, parallax gfx.Vec2) gfx.Vec2 {
	return gfx.Vec2{X: away.X * (1 - parallax.X), Y: away.Y * (1 - parallax.Y)}
}

func frameAt(pos, origin, size, scale gfx.Vec2) gfx.Rect {
	drawn := gfx.Vec2{X: size.X * scale.X, Y: size.Y * scale.Y}
	min := pos.Sub(gfx.Vec2{X: origin.X * drawn.X, Y: origin.Y * drawn.Y})
	return gfx.Rect{Min: min, Max: min.Add(drawn)}
}

// wrap takes whole images off a scrolled distance, so that it stays small and
// exact however long the game runs.
func wrap(d, size gfx.Vec2) gfx.Vec2 {
	if size.X > 0 {
		d.X = float32(math.Mod(float64(d.X), float64(size.X)))
	}
	if size.Y > 0 {
		d.Y = float32(math.Mod(float64(d.Y), float64(size.Y)))
	}
	return d
}
