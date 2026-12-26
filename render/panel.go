package render

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
)

// Panel is what a KindPanel item draws inside its frame.
type Panel struct {
	// Clip is a rectangle in the item's space, the world or the screen,
	// outside of which nothing is drawn. It also bounds how often an image
	// repeats, so give it what the screen can show at most.
	Clip gfx.Rect
	// Images are drawn in order; those with a zero Sprite are skipped.
	Images [gfx.ParallaxImages]PanelImage
}

// PanelImage is one image of a [Panel], at its own pixel size.
type PanelImage struct {
	Sprite gfx.SpriteHandle
	// Offset is where the image's top-left corner is, in pixels before the
	// item's scale from the frame's top-left corner, and PrevOffset where it
	// was a tick ago: the Renderer blends the two.
	Offset, PrevOffset gfx.Vec2
	// RepeatX and RepeatY repeat the image over the whole frame.
	RepeatX, RepeatY bool
	// Color tints the image, on top of the item's.
	Color gfx.Color
}

// drawPanel draws the images of the item's panel, cropped to its frame and
// its clip. t is the item on screen at alpha a. Every copy of an image is a
// quad of its texture, cut to the exact position, so nothing needs a mask or
// an offscreen image. Only a panel with a shader goes through the scratch
// image: the shader gets the whole frame as one picture.
func (r *Renderer) drawPanel(dst *ebiten.Image, it *Item, a float32, t transform) {
	p := r.queue.PanelOf(it)
	if it.Scale.X <= 0 || it.Scale.Y <= 0 {
		return
	}
	pivot := gfx.Vec2{X: it.Origin.X * it.Size.X, Y: it.Origin.Y * it.Size.Y}
	// The window is what the frame and the clip share, in panel pixels. The
	// frame is not rotated in its space, so the clip is a rectangle there too.
	pos := it.at(a).pos
	toPanel := func(v gfx.Vec2) gfx.Vec2 {
		return gfx.Vec2{X: (v.X-pos.X)/it.Scale.X + pivot.X, Y: (v.Y-pos.Y)/it.Scale.Y + pivot.Y}
	}
	frame := gfx.Rect{Max: it.Size}
	window := frame.Intersect(gfx.Rect{Min: toPanel(p.Clip.Min), Max: toPanel(p.Clip.Max)})
	if window.Empty() {
		return
	}
	if sh := r.shader(it.Shader); sh != nil {
		lo := gfx.Vec2{X: -pivot.X, Y: -pivot.Y}
		if region, at, ok := r.beginScratch(lo, it.Size); ok {
			// The picture has the whole frame, wherever the clip is: a shader
			// that fades the frame's edge must not fade the edge of the
			// screen. The clip crops what the shader paints instead.
			r.drawPanelImages(region, p, a, 0, BlendNormal, frame, pivot, at)
			margin := gfx.Vec2{X: shadeMargin, Y: shadeMargin}
			r.endScratchPart(dst, region, sh, it, t, lo, window.Translate(margin))
			return
		}
	}
	r.drawPanelImages(dst, p, a, it.Color, it.Blend, window, pivot, t)
}

// drawPanelImages draws what shows of the panel's images in window (panel
// pixels), tinted with tint, with the panel's pivot at t.
func (r *Renderer) drawPanelImages(dst *ebiten.Image, p *Panel, a float32, tint gfx.Color, blend Blend, window gfx.Rect, pivot gfx.Vec2, t transform) {
	for i := range p.Images {
		if img := &p.Images[i]; !img.Sprite.IsZero() {
			r.setStyle(tint, blend)
			r.drawPanelImage(dst, img, a, window, pivot, t)
		}
	}
}

// drawPanelImage draws the copies of img that show in window (panel pixels),
// in the current style times the image's own color.
func (r *Renderer) drawPanelImage(dst *ebiten.Image, img *PanelImage, a float32, window gfx.Rect, pivot gfx.Vec2, t transform) {
	sp := r.stores.Sprites.Get(img.Sprite)
	if sp == r.placeholder {
		r.stats.Placeholders++
	}
	if sp.Size.X <= 0 || sp.Size.Y <= 0 {
		return
	}
	cr, cg, cb, ca := img.Color.Floats()
	r.opts.ColorScale.Scale(cr*ca, cg*ca, cb*ca, ca)
	bounds := sp.Image.Bounds()
	art := gfx.Vec2{X: float32(bounds.Dx()), Y: float32(bounds.Dy())}
	corner := gfx.Vec2{X: float32(bounds.Min.X), Y: float32(bounds.Min.Y)}
	at := img.PrevOffset.Lerp(img.Offset, a)
	i0, i1 := copies(at.X, sp.Size.X, window.Min.X, window.Max.X, img.RepeatX)
	j0, j1 := copies(at.Y, sp.Size.Y, window.Min.Y, window.Max.Y, img.RepeatY)
	for j := j0; j < j1; j++ {
		for i := i0; i < i1; i++ {
			// A trimmed frame's art starts at Offset inside the frame.
			min := at.Add(gfx.Vec2{X: float32(i) * sp.Size.X, Y: float32(j) * sp.Size.Y}).Add(sp.Offset)
			part := gfx.Rect{Min: min, Max: min.Add(art)}.Intersect(window)
			if part.Empty() {
				continue
			}
			src := part.Translate(corner.Sub(min))
			geoM(&r.opts.GeoM, part.Min.Sub(pivot), false, false, t)
			r.queueRegion(dst, sp.source(), nil, src, &r.opts.GeoM, &r.opts.ColorScale, r.blend, nil, nil)
			r.stats.Quads++
		}
	}
}

// copies returns the copies [from, to) of an image of the given size that can
// show between lo and hi on one axis, when copy 0 starts at at: only that one
// without repeat.
func copies(at, size, lo, hi float32, repeat bool) (from, to int) {
	if !repeat {
		return 0, 1
	}
	return int(math.Floor(float64((lo - at) / size))), int(math.Ceil(float64((hi - at) / size)))
}
