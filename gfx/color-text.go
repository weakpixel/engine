package gfx

import (
	"fmt"
	"strconv"
)

// MarshalText writes c as "#rrggbbaa" in lowercase. The zero Color (no
// tint, drawn white) is "#00000000", so it reads back as zero.
func (c Color) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "#%08x", uint32(c)), nil
}

// UnmarshalText reads a color written by [Color.MarshalText] or by hand:
// "#rrggbbaa", or "#rrggbb" for an opaque color, in any case. See
// [ParseColor].
func (c *Color) UnmarshalText(text []byte) error {
	v, err := ParseColor(string(text))
	if err != nil {
		return err
	}
	*c = v
	return nil
}

// String returns the text form of c, "#rrggbbaa".
func (c Color) String() string {
	return fmt.Sprintf("#%08x", uint32(c))
}

// ParseColor reads "#rrggbbaa", or "#rrggbb" for an opaque color, in any
// case. "#00000000" is the zero Color, which draws white; write a
// transparent color with other bits set, such as "#ffffff00". The error
// names s.
func ParseColor(s string) (Color, error) {
	if len(s) != 7 && len(s) != 9 || s[0] != '#' {
		return 0, fmt.Errorf("color %q is not #rrggbbaa or #rrggbb", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, fmt.Errorf("color %q is not #rrggbbaa or #rrggbb", s)
	}
	if len(s) == 7 {
		v = v<<8 | 0xff
	}
	return Color(v), nil
}
