package api

import "github.com/weakpixel/engine/xmath"

// The rect namespace makes Rect values (xmath.Rect); what scripts ask of a
// rectangle are its methods, in package script. A rectangle a function
// returns is a new value: it allocates.

// rectXYWH returns the rectangle with corner (x, y) and size (w, h).
//
// +script:export:ns=rect,name=XYWH
func rectXYWH(x, y, w, h float32) xmath.Rect { return xmath.RectXYWH(x, y, w, h) }

// rectCentered returns the rectangle of size around c.
//
// +script:export:ns=rect,name=Centered
func rectCentered(c, size xmath.Vec2) xmath.Rect { return xmath.RectCentered(c, size) }
