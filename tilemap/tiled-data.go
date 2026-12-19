package tilemap

import (
	"iter"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tiled"
)

// TiledData is what a map loaded from a Tiled file has beyond the tile
// model: the layers that do not draw (objects, groups), every layer's path,
// class and custom properties, and the map's own attributes. The engine
// gives none of it a meaning; it is data for game code. It is read-only and
// lives in [Map.Tiled], which is nil for maps that did not come from Tiled.
//
// The query methods are safe to call on a nil *TiledData: they find nothing.
type TiledData struct {
	// Infinite reports an infinite (chunked) Tiled map. Width and Height are
	// the Tiled map's size in cells; for an infinite map they are
	// informational, each tile layer's Origin, W and H bound its cells.
	Infinite      bool
	Width, Height int
	// Background is the map's background color; zero means none. The engine
	// does not draw it.
	Background gfx.Color
	Class      string
	Props      tiled.Properties
	// Layers are every Tiled layer in draw order: depth-first, bottom to
	// top, a group before its children.
	Layers []TiledLayer
}

// TiledLayer is one layer of a Tiled map, drawable or not.
type TiledLayer struct {
	// Kind is [Tiles], [Objects], [Image] or [Group].
	Kind LayerKind
	ID   int
	Name string
	// Path is the names of the enclosing groups and the layer, joined by
	// '/': "entity-group/entities". Paths need not be unique.
	Path string
	// Parent is the index in TiledData.Layers of the enclosing group, or -1.
	Parent int
	Class  string
	// Props are the layer's own properties; Tiled does not inherit
	// properties from groups.
	Props tiled.Properties
	// Offset is the effective offset, composed with every group the layer is
	// in, in pixels.
	Offset gfx.Vec2
	// Objects are the objects of an object layer in file order, in map
	// pixels relative to the layer (see [ObjectPos]). DrawOrder is "topdown"
	// or "index".
	Objects   []tiled.Object
	DrawOrder string
	// MapLayer is the index in Map.Layers of the drawable layer this one
	// became, or -1 for object and group layers.
	MapLayer int
}

// LayerOf returns the Tiled layer l came from, or nil if td is nil or l is
// not a layer made from td. l must be a pointer into the same map's Layers.
func (td *TiledData) LayerOf(l *Layer) *TiledLayer {
	if td == nil || l.tiled <= 0 || int(l.tiled) > len(td.Layers) {
		return nil
	}
	return &td.Layers[l.tiled-1]
}

// LayerByPath returns the first layer in draw order whose Path is path
// ("entity-group/entities"). Tiled allows equal names, so a group may hold a
// tile layer and an object layer of the same name; use
// [TiledData.LayerByPathKind] to tell them apart.
func (td *TiledData) LayerByPath(path string) (*TiledLayer, bool) {
	if td == nil {
		return nil, false
	}
	for i := range td.Layers {
		if td.Layers[i].Path == path {
			return &td.Layers[i], true
		}
	}
	return nil, false
}

// LayerByPathKind is [TiledData.LayerByPath] restricted to layers of kind k.
func (td *TiledData) LayerByPathKind(path string, k LayerKind) (*TiledLayer, bool) {
	if td == nil {
		return nil, false
	}
	for i := range td.Layers {
		if l := &td.Layers[i]; l.Path == path && l.Kind == k {
			return l, true
		}
	}
	return nil, false
}

// Objects yields every object of every object layer, in draw order of the
// layers and file order inside a layer. It does not allocate except the
// iterator's closure.
func (td *TiledData) Objects() iter.Seq2[*TiledLayer, *tiled.Object] {
	return func(yield func(*TiledLayer, *tiled.Object) bool) {
		if td == nil {
			return
		}
		for i := range td.Layers {
			l := &td.Layers[i]
			for j := range l.Objects {
				if !yield(l, &l.Objects[j]) {
					return
				}
			}
		}
	}
}

// FindObject returns the first object called name, with its layer.
func (td *TiledData) FindObject(name string) (*TiledLayer, *tiled.Object, bool) {
	for l, o := range td.Objects() {
		if o.Name == name {
			return l, o, true
		}
	}
	return nil, nil, false
}

// ObjectsOfClass yields the objects whose Class is class, with their layers.
func (td *TiledData) ObjectsOfClass(class string) iter.Seq2[*TiledLayer, *tiled.Object] {
	return func(yield func(*TiledLayer, *tiled.Object) bool) {
		for l, o := range td.Objects() {
			if o.Class == class && !yield(l, o) {
				return
			}
		}
	}
}

// ObjectPos returns the world position of object o of layer l for a map
// spawned at mapPos: mapPos + the layer's Offset + the object's X, Y. It is
// the top-left corner of rectangles, ellipses and text, the point of points,
// polygons and polylines, and the bottom-left corner of tile objects (Tiled's
// convention). Parallax is ignored: objects are gameplay data.
func ObjectPos(l *TiledLayer, o *tiled.Object, mapPos gfx.Vec2) gfx.Vec2 {
	return mapPos.Add(l.Offset).Add(gfx.Vec2{X: float32(o.X), Y: float32(o.Y)})
}
