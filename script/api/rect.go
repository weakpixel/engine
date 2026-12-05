package api

import "github.com/weakpixel/engine/xmath"

// The rect namespace makes and tests xmath.Rect values (fields Min and
// Max). A rectangle a function returns is a new value: it allocates.

// rectXYWH returns the rectangle with corner (x, y) and size (w, h).
//
// +script:export:ns=rect,name=XYWH
func rectXYWH(x, y, w, h float32) xmath.Rect { return xmath.RectXYWH(x, y, w, h) }

// rectCentered returns the rectangle of size around c.
//
// +script:export:ns=rect,name=Centered
func rectCentered(c, size xmath.Vec2) xmath.Rect { return xmath.RectCentered(c, size) }

// rectContains reports whether p lies inside r (Min in, Max out).
//
// +script:export:ns=rect,name=Contains
func rectContains(r xmath.Rect, p xmath.Vec2) bool { return r.Contains(p) }

// rectOverlaps reports whether a and b share an area.
//
// +script:export:ns=rect,name=Overlaps
func rectOverlaps(a, b xmath.Rect) bool { return a.Overlaps(b) }

// rectCenter returns the middle point of r.
//
// +script:export:ns=rect,name=Center
func rectCenter(r xmath.Rect) xmath.Vec2 { return r.Center() }

// rectSize returns Max - Min.
//
// +script:export:ns=rect,name=Size
func rectSize(r xmath.Rect) xmath.Vec2 { return r.Size() }
