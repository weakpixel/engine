package tilemap

// convexParts splits the simple polygon pts into convex polygons. A convex
// polygon comes back as is. The polygon is triangulated by ear clipping and
// the triangles are merged back along shared edges while the union stays
// convex (Hertel and Mehlhorn), so a concave tile outline gives few parts.
// It returns nil for a polygon without area, or one ear clipping cannot
// finish (self-intersecting input): the caller falls back to the bounding box.
//
// Polygons of a tile have a handful of corners, so the cubic merge is cheap;
// this runs once per tile shape when a [CollisionGrid] is built.
func convexParts(pts []vec2f) [][]vec2f {
	if len(pts) < 3 {
		return nil
	}
	pts = counterClockwise(pts)
	if pts == nil {
		return nil
	}
	if isConvex(pts) {
		return [][]vec2f{pts}
	}
	tris := earClip(pts)
	if tris == nil {
		return nil
	}
	return mergeConvex(tris)
}

// counterClockwise returns pts with positive signed area (in the y-down
// frame the cross product is positive), reversed if needed, without
// repeated neighbors; nil without area.
func counterClockwise(pts []vec2f) []vec2f {
	out := make([]vec2f, 0, len(pts))
	for _, p := range pts {
		if len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	if len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	if len(out) < 3 {
		return nil
	}
	var area float64
	for i, p := range out {
		q := out[(i+1)%len(out)]
		area += p.x*q.y - q.x*p.y
	}
	if area == 0 {
		return nil
	}
	if area < 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

func cross(o, a, b vec2f) float64 { return (a.x-o.x)*(b.y-o.y) - (a.y-o.y)*(b.x-o.x) }

// isConvex reports whether the counterclockwise polygon never turns right.
func isConvex(pts []vec2f) bool {
	n := len(pts)
	for i := range pts {
		if cross(pts[i], pts[(i+1)%n], pts[(i+2)%n]) < 0 {
			return false
		}
	}
	return true
}

// earClip triangulates the counterclockwise polygon.
func earClip(pts []vec2f) [][]vec2f {
	idx := make([]int, len(pts))
	for i := range idx {
		idx[i] = i
	}
	var tris [][]vec2f
	for len(idx) > 3 {
		clipped := false
		for i := range idx {
			n := len(idx)
			a, b, c := pts[idx[(i+n-1)%n]], pts[idx[i]], pts[idx[(i+1)%n]]
			if cross(a, b, c) <= 0 || containsOther(pts, idx, a, b, c) {
				continue
			}
			tris = append(tris, []vec2f{a, b, c})
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}
		if !clipped {
			return nil
		}
	}
	return append(tris, []vec2f{pts[idx[0]], pts[idx[1]], pts[idx[2]]})
}

// containsOther reports whether a corner of the polygon other than a, b and
// c lies inside or on the triangle abc.
func containsOther(pts []vec2f, idx []int, a, b, c vec2f) bool {
	for _, i := range idx {
		p := pts[i]
		if p == a || p == b || p == c {
			continue
		}
		if cross(a, b, p) >= 0 && cross(b, c, p) >= 0 && cross(c, a, p) >= 0 {
			return true
		}
	}
	return false
}

// mergeConvex joins polygons that share an edge while the result is convex.
func mergeConvex(parts [][]vec2f) [][]vec2f {
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(parts) && !merged; i++ {
			for j := i + 1; j < len(parts) && !merged; j++ {
				if m := mergeAcrossEdge(parts[i], parts[j]); m != nil {
					parts[i] = m
					parts = append(parts[:j], parts[j+1:]...)
					merged = true
				}
			}
		}
	}
	return parts
}

// mergeAcrossEdge returns the union of a and b if they share an edge (b runs
// it the other way) and the union is convex, else nil.
func mergeAcrossEdge(a, b []vec2f) []vec2f {
	for i := range a {
		p, q := a[i], a[(i+1)%len(a)]
		for j := range b {
			if b[j] != q || b[(j+1)%len(b)] != p {
				continue
			}
			// a from q around to p, then b from p's successor to before q.
			out := make([]vec2f, 0, len(a)+len(b)-2)
			for k := 1; k <= len(a); k++ {
				out = append(out, a[(i+k)%len(a)])
			}
			for k := 2; k < len(b); k++ {
				out = append(out, b[(j+k)%len(b)])
			}
			out = dropStraight(out)
			if isConvex(out) {
				return out
			}
			return nil
		}
	}
	return nil
}

// dropStraight removes corners that lie on the line between their neighbors.
func dropStraight(pts []vec2f) []vec2f {
	out := pts[:0:0]
	n := len(pts)
	for i, p := range pts {
		if cross(pts[(i+n-1)%n], p, pts[(i+1)%n]) != 0 {
			out = append(out, p)
		}
	}
	return out
}
