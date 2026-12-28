package tilemap

import "github.com/weakpixel/engine/formats/tiled"

// ShapeKind is the kind of a collision [Shape].
type ShapeKind uint8

// Shape kinds.
const (
	// ShapeRect is a rectangle of size W x H whose top-left corner is X, Y.
	ShapeRect ShapeKind = iota
	// ShapeEllipse is an ellipse inscribed in that rectangle.
	ShapeEllipse
	// ShapePolygon is the polygon of Points, relative to X, Y.
	ShapePolygon
	// ShapePoint is the point X, Y.
	ShapePoint
)

// Vertex is a vertex of a [ShapePolygon], in tile pixels.
type Vertex struct{ X, Y float64 }

// Shape is a collision shape of a [Tile], in tile pixels with the origin at
// the tile image's top-left corner. Coordinates are float64: Tiled writes
// sub-pixel noise that the collision grid must absorb exactly.
//
// Rotation is clockwise in degrees about X, Y. Points is set for polygons
// only and shared with the tileset: read-only.
type Shape struct {
	Kind     ShapeKind
	X, Y     float64
	W, H     float64
	Rotation float64
	Points   []Vertex
}

// shapesOf converts a tile's Tiled collision objects. Rectangles, ellipses,
// polygons and points keep their kind. Polylines, text boxes and tile
// objects become polygons with the same bounding box (the collision grid
// uses nothing else): a polyline keeps its points, the others get the corners
// of their box. It returns nil for no objects.
func shapesOf(objs []tiled.Object) []Shape {
	if len(objs) == 0 {
		return nil
	}
	out := make([]Shape, len(objs))
	for i := range objs {
		o := &objs[i]
		s := Shape{X: o.X, Y: o.Y, W: o.Width, H: o.Height, Rotation: o.Rotation}
		switch o.Shape {
		case tiled.ShapeRect:
			s.Kind = ShapeRect
		case tiled.ShapeEllipse:
			s.Kind = ShapeEllipse
		case tiled.ShapePoint:
			s.Kind = ShapePoint
		case tiled.ShapePolygon, tiled.ShapePolyline:
			s.Kind = ShapePolygon
			s.Points = make([]Vertex, len(o.Points))
			for j, p := range o.Points {
				s.Points[j] = Vertex{p.X, p.Y}
			}
		case tiled.ShapeTile:
			// Tile objects are anchored at their bottom-left corner.
			s.Kind = ShapePolygon
			s.Points = boxVertices(0, -o.Height, o.Width, o.Height)
		default: // text
			s.Kind = ShapePolygon
			s.Points = boxVertices(0, 0, o.Width, o.Height)
		}
		out[i] = s
	}
	return out
}

func boxVertices(x, y, w, h float64) []Vertex {
	return []Vertex{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
}
