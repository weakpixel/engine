package tiledimport

import (
	"fmt"
	"math"

	"github.com/weakpixel/engine/formats/tiled"
)

// color is a tint as factors in [0, 1]: red, green, blue, alpha. Groups
// multiply theirs, so rounding waits until the end.
type color [4]float64

var white = color{1, 1, 1, 1}

// tintOf returns a layer's own tint; the zero Tiled color means none.
func tintOf(c tiled.Color) color {
	if c == 0 {
		return white
	}
	r, g, b, a := c.RGBA()
	return color{float64(r) / 255, float64(g) / 255, float64(b) / 255, float64(a) / 255}
}

func (c color) times(o color) color {
	for i := range c {
		c[i] *= o[i]
	}
	return c
}

// text is the color as a world writes it, "" for white: no tint.
func (c color) text() string {
	if c == white {
		return ""
	}
	b := func(i int) int { return int(math.Round(c[i] * 255)) }
	return fmt.Sprintf("#%02x%02x%02x%02x", b(0), b(1), b(2), b(3))
}

// worldColor is a Tiled color as a world writes it, "#rrggbbaa".
func worldColor(c tiled.Color) string { return fmt.Sprintf("#%08x", uint32(c)) }
