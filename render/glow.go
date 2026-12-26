package render

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
)

// Glow lets the bright parts of a layer group shine over what is around them
// ([GroupOptions].Glow). The zero Glow is none.
type Glow struct {
	// Threshold is the brightness (the largest of red, green and blue, 0..1)
	// above which a pixel of the group's image glows; only the part above it
	// does.
	Threshold float32
	// Strength scales the glow that is added. Zero or less is no glow, which
	// costs nothing.
	Strength float32
	// Radius is the distance between the taps of the blur, in pixels of a
	// quarter-size image: 1 blurs over about 8 pixels each way.
	Radius float32
}

func (g Glow) on() bool { return g.Strength > 0 }

// glowImages are the images a glow is blurred in. All groups share them, as
// each glow is finished before the next group is composited. They are
// allocated when the first group glows and when the screen size changes.
type glowImages struct {
	half, quarter, scratch *ebiten.Image
}

// addGlow adds the glow of the group image img onto dst. The passes are
// those of [PostChain.AddBloom], but they run right after the group is
// composited, so that the layers in front of the group cover its glow.
func (r *Renderer) addGlow(dst, img *ebiten.Image, g Glow) {
	scaled := func(slot **ebiten.Image, s int) *ebiten.Image {
		return screenImage(slot, image.Pt((r.screen.X+s-1)/s, (r.screen.Y+s-1)/s))
	}
	half := scaled(&r.glow.half, 2)
	quarter, scratch := scaled(&r.glow.quarter, 4), scaled(&r.glow.scratch, 4)

	r.glowPass(half, img, bloomBright, [2]float32{g.Threshold}, ebiten.BlendCopy)
	r.glowPass(quarter, half, bloomDown, [2]float32{}, ebiten.BlendCopy)
	r.glowPass(scratch, quarter, bloomBlur, [2]float32{g.Radius, 0}, ebiten.BlendCopy)
	r.glowPass(quarter, scratch, bloomBlur, [2]float32{0, g.Radius}, ebiten.BlendCopy)
	r.glowPass(dst, quarter, glowAdd, [2]float32{g.Strength}, ebitenBlend(BlendAdditive))
}

// glowPass draws src through the built-in shader over the whole of dst.
func (r *Renderer) glowPass(dst, src *ebiten.Image, shader builtinShader, params [2]float32, blend ebiten.Blend) {
	so := &r.gsopts
	so.Blend = blend
	so.Images[0], so.Images[1] = src, nil
	// In place, never assign to the map: see newUniforms.
	r.gparams[0], r.gparams[1], r.gparams[2], r.gparams[3] = params[0], params[1], 0, 0
	r.stats.ShaderDraws++
	r.stats.DrawCalls++
	size := r.screen // of dst, unless it is one of the smaller images
	if dst == r.glow.half || dst == r.glow.quarter || dst == r.glow.scratch {
		size = dst.Bounds().Size()
	}
	r.drawShaderQuad(dst, r.builtinShader(shader), so, nil, float32(size.X), float32(size.Y), src.Bounds())
}
