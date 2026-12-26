package editor

import (
	"image"
	"iter"
)

// The cells of the paint tools, as plain functions of cell coordinates.

// lineCells yields the cells of a line from a to b, both included, each
// touching the one before by a side or a corner.
func lineCells(a, b image.Point) iter.Seq[image.Point] {
	return func(yield func(image.Point) bool) {
		d := b.Sub(a)
		n := max(abs(d.X), abs(d.Y))
		if n == 0 {
			yield(a)
			return
		}
		for i := range n + 1 {
			// Round half up, for both signs alike: (2·i·d + n) / 2n.
			c := image.Pt(floorDiv(2*i*d.X+n, 2*n), floorDiv(2*i*d.Y+n, 2*n))
			if !yield(a.Add(c)) {
				return
			}
		}
	}
}

// dragRect is the rectangle of cells of a drag from a to b, both included.
// With square both sides have the longer one's length; with centered a is
// the center.
func dragRect(a, b image.Point, square, centered bool) image.Rectangle {
	d := b.Sub(a)
	if square {
		n := max(abs(d.X), abs(d.Y))
		d = image.Pt(withSign(n, d.X), withSign(n, d.Y))
	}
	from, to := a, a.Add(d)
	if centered {
		from = a.Sub(d)
	}
	r := image.Rectangle{Min: from, Max: to}.Canon()
	r.Max = r.Max.Add(image.Pt(1, 1))
	return r
}

// rectCells yields the cells of r inside clip, row by row.
func rectCells(r, clip image.Rectangle) iter.Seq[image.Point] {
	r = r.Intersect(clip)
	return func(yield func(image.Point) bool) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if !yield(image.Pt(x, y)) {
					return
				}
			}
		}
	}
}

// ellipseCells yields the cells inside clip whose center lies in the
// ellipse that fills r, row by row.
func ellipseCells(r, clip image.Rectangle) iter.Seq[image.Point] {
	w, h := float64(r.Dx()), float64(r.Dy())
	return func(yield func(image.Point) bool) {
		for c := range rectCells(r, clip) {
			// The center relative to the ellipse's, in radii.
			x := (2*float64(c.X-r.Min.X) + 1 - w) / w
			y := (2*float64(c.Y-r.Min.Y) + 1 - h) / h
			if x*x+y*y <= 1 && !yield(c) {
				return
			}
		}
	}
}

// connectedCells returns the cells of clip that are reached from start over
// their sides through cells for which same is true, start first. It is nil
// when start is outside clip or not the same.
func connectedCells(start image.Point, clip image.Rectangle, same func(image.Point) bool) []image.Point {
	if !start.In(clip) || !same(start) {
		return nil
	}
	seen := make([]bool, clip.Dx()*clip.Dy())
	visit := func(c image.Point) bool {
		if !c.In(clip) {
			return false
		}
		i := (c.Y-clip.Min.Y)*clip.Dx() + c.X - clip.Min.X
		if seen[i] {
			return false
		}
		seen[i] = true
		return same(c)
	}
	visit(start)
	// out is the result and the queue: the cells from i on are not
	// looked around yet.
	out := []image.Point{start}
	for i := 0; i < len(out); i++ {
		for _, d := range [...]image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			if c := out[i].Add(d); visit(c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// runs yields the ranges from..to (to not included) of neighbors in
// min..max-1 for which on is true.
func runs(min, max int, on func(int) bool) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for i := min; i < max; i++ {
			from := i
			for i < max && on(i) {
				i++
			}
			if i > from && !yield(from, i) {
				return
			}
		}
	}
}

// cellHash is a number for cell c that looks random and is always the same
// for a seed (the finalizer of SplitMix64, which spreads neighbors apart).
func cellHash(seed uint64, c image.Point) uint64 {
	h := seed ^ uint64(uint32(c.X))<<32 ^ uint64(uint32(c.Y))
	h += 0x9e3779b97f4a7c15
	h = (h ^ h>>30) * 0xbf58476d1ce4e5b9
	h = (h ^ h>>27) * 0x94d049bb133111eb
	return h ^ h>>31
}

func abs(n int) int { return max(n, -n) }

// withSign is n with the sign of s (positive for 0), for n >= 0.
func withSign(n, s int) int {
	if s < 0 {
		return -n
	}
	return n
}

// floorDiv is a/b rounded down, for b > 0.
func floorDiv(a, b int) int { return (a - floorMod(a, b)) / b }

// floorMod is the remainder of floorDiv, from 0 to b-1.
func floorMod(a, b int) int { return ((a % b) + b) % b }
