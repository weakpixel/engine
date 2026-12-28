package tilemap

import "github.com/weakpixel/engine/gfx"

// mulColor multiplies two colors channel by channel. The zero Color means
// "no tint" (white); the product of two such is zero again.
func mulColor(a, b gfx.Color) gfx.Color {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	var out gfx.Color
	for shift := 0; shift < 32; shift += 8 {
		ca, cb := uint32(a>>shift&0xff), uint32(b>>shift&0xff)
		out |= gfx.Color((ca*cb+127)/255) << shift
	}
	return out
}

// withOpacity returns c with its alpha multiplied by opacity. The zero Color
// counts as opaque white.
func withOpacity(c gfx.Color, opacity float32) gfx.Color {
	if opacity >= 1 {
		return c
	}
	if c == 0 {
		c = gfx.White
	}
	a := float32(c&0xff) * max(opacity, 0)
	out := c&^0xff | gfx.Color(uint8(a+0.5))
	if out == 0 {
		// Fully transparent black would read as "no tint"; keep it
		// transparent.
		out = gfx.RGBA(255, 255, 255, 0)
	}
	return out
}
