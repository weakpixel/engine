package worldmap

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/xmath"
)

// ease is a change of a layer's effect that takes time: from what the layer
// showed when the active room changed to what it shall show now. The zero
// ease is over.
type ease struct {
	from look
	// left and total are seconds; the ease is over when left is zero.
	left, total float32
}

// step returns the look between e.from and to at the time of e. The target
// may move while the ease runs, as when a script changes the effect.
//
// Only numbers can be eased: the params, the clear color and the glow. A change to
// another shader or blend mode shows at once, and so does an effect with a
// shader that comes or goes: nothing says which params make it invisible.
func (e *ease) step(to look) look {
	if e.left <= 0 {
		return to
	}
	from, l := e.from, to
	switch {
	case from.off && to.off:
		return to
	case from.off:
		from = to.neutral()
	case to.off:
		l = from.neutral()
	}
	if from.off || l.off || from.shader != l.shader || from.blend != l.blend {
		return to
	}
	t := 1 - e.left/e.total
	for i := range l.params {
		l.params[i] = xmath.Lerp(from.params[i], l.params[i], t)
	}
	l.clear = easeColor(from.clear, l.clear, t)
	l.glow = easeGlow(from.glow, l.glow, t)
	return l
}

// neutral returns l without a glow and with the clear color that leaves the
// picture below as it is, for easing a tint or a darkness in and out. It is off for an effect
// with a shader.
func (l look) neutral() look {
	if l.shader != (gfx.ShaderHandle{}) {
		return look{off: true}
	}
	l.glow.Strength = 0
	l.clear = gfx.RGBA(0, 0, 0, 0)
	if l.blend == render.BlendMultiply {
		l.clear = gfx.RGBA(255, 255, 255, 255)
	}
	return l
}

// easeGlow returns the glow t of the way from a to b. One without strength
// takes the other's threshold and radius: only the strength fades then.
func easeGlow(a, b render.Glow, t float32) render.Glow {
	if a.Strength <= 0 {
		a.Threshold, a.Radius = b.Threshold, b.Radius
	} else if b.Strength <= 0 {
		b.Threshold, b.Radius = a.Threshold, a.Radius
	}
	return render.Glow{
		Threshold: xmath.Lerp(a.Threshold, b.Threshold, t),
		Strength:  xmath.Lerp(a.Strength, b.Strength, t),
		Radius:    xmath.Lerp(a.Radius, b.Radius, t),
	}
}

// easeColor returns the color t of the way from a to b, not premultiplied.
// A transparent color takes the other's red, green and blue, so a fade does
// not pass through black. Unlike tween.LerpColor it reads the zero color as
// transparent, which it is for a clear color.
func easeColor(a, b gfx.Color, t float32) gfx.Color {
	const alpha = 0xff
	if a&alpha == 0 {
		a = b &^ alpha
	} else if b&alpha == 0 {
		b = a &^ alpha
	}
	channel := func(shift int) uint8 {
		return uint8(xmath.Lerp(float32(uint8(a>>shift)), float32(uint8(b>>shift)), t) + 0.5)
	}
	return gfx.RGBA(channel(24), channel(16), channel(8), channel(0))
}
