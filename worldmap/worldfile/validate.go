package worldfile

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// Color is an 8-bit RGBA color, not premultiplied.
type Color struct{ R, G, B, A uint8 }

// ParseColor reads "#rrggbb" (opaque) or "#rrggbbaa", in any case, the
// format of GOD colors. "" is the zero color (none).
func ParseColor(s string) (Color, error) {
	if s == "" {
		return Color{}, nil
	}
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return Color{}, fmt.Errorf("color %q: want #rrggbb or #rrggbbaa", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("color %q: want #rrggbb or #rrggbbaa", s)
	}
	if len(s) == 7 {
		v = v<<8 | 0xff
	}
	return Color{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, nil
}

// errs collects problems with their JSON paths.
type errs []error

func (e *errs) add(path, format string, args ...any) {
	*e = append(*e, fmt.Errorf("%s: %s", path, fmt.Sprintf(format, args...)))
}

// itemPath names the i-th element of a list by its id, or by its index when
// it has none: "layers[actors]", "layers[2]".
func itemPath(list, id string, i int) string {
	if id == "" {
		return list + "[" + strconv.Itoa(i) + "]"
	}
	return list + "[" + id + "]"
}

func roomPath(id string, i int) string { return itemPath("rooms", id, i) }

// check validates everything but the rooms' contents.
func (f *File) check() error {
	var e errs
	if f.Format != Format {
		e.add("format", "want %q, got %q", Format, f.Format)
	}
	if f.Version != Version {
		e.add("version", "want %d, got %d", Version, f.Version)
	}
	if f.TileSize.X <= 0 || f.TileSize.Y <= 0 {
		e.add("tileSize", "must be positive, got %dx%d", f.TileSize.X, f.TileSize.Y)
	}
	if len(f.Layers) > MaxLayers {
		e.add("layers", "%d layers, at most %d", len(f.Layers), MaxLayers)
	}
	checkIDs(&e, "layers", len(f.Layers), func(i int) string { return f.Layers[i].ID })
	for i, l := range f.Layers {
		if l.Effect != nil {
			checkEffect(&e, itemPath("layers", l.ID, i)+".effect", l.Effect)
		}
	}
	checkIDs(&e, "tilesets", len(f.Tilesets), func(i int) string { return f.Tilesets[i].ID })
	for i, t := range f.Tilesets {
		if t.Source == "" {
			e.add(itemPath("tilesets", t.ID, i)+".source", "missing")
		}
	}
	checkIDs(&e, "rooms", len(f.Rooms), func(i int) string { return f.Rooms[i].ID })
	switch _, ok := f.RoomRef(f.DefaultRoom); {
	case f.DefaultRoom == "":
		e.add("defaultRoom", "missing")
	case !ok:
		e.add("defaultRoom", "unknown room %q", f.DefaultRoom)
	}
	return errors.Join(e...)
}

// checkIDs reports missing and duplicate ids of a list.
func checkIDs(e *errs, list string, n int, id func(int) string) {
	seen := make(map[string]bool, n)
	for i := range n {
		switch s := id(i); {
		case s == "":
			e.add(itemPath(list, "", i)+".id", "missing")
		case seen[s]:
			e.add(itemPath(list, s, i), "duplicate id")
		default:
			seen[s] = true
		}
	}
}

func checkEffect(e *errs, path string, fx *Effect) {
	if fx.Blend != "" && !slices.Contains(BlendNames, fx.Blend) {
		e.add(path+".blend", "unknown blend %q", fx.Blend)
	}
	if _, err := ParseColor(fx.Clear); err != nil {
		e.add(path+".clear", "%v", err)
	}
}

// checkRoom validates a decoded room against the world.
func (f *File) checkRoom(r *Room) error {
	var e errs
	path := roomPath(r.ID, 0)
	if r.Size.X <= 0 || r.Size.Y <= 0 {
		e.add(path+".size", "must be positive, got %gx%g", r.Size.X, r.Size.Y)
	}
	checkIDs(&e, path+".mapLayers", len(r.MapLayers), func(i int) string { return r.MapLayers[i].ID })
	for i := range r.MapLayers {
		f.checkMapLayer(&e, itemPath(path+".mapLayers", r.MapLayers[i].ID, i), &r.MapLayers[i])
	}
	seen := make(map[string]bool, len(r.Objects))
	for i, o := range r.Objects {
		op := itemPath(path+".objects", o.ID, i)
		if o.bad != "" {
			e.add(op, "%s", o.bad)
		}
		if o.ID != "" {
			if seen[o.ID] {
				e.add(op, "duplicate id")
			}
			seen[o.ID] = true
		}
		if o.Layer != "" {
			if _, ok := f.LayerIndex(o.Layer); !ok {
				e.add(op+".layer", "unknown layer %q", o.Layer)
			}
		}
	}
	return errors.Join(e...)
}

func (f *File) checkMapLayer(e *errs, path string, l *MapLayer) {
	if l.Layer != "" {
		if _, ok := f.LayerIndex(l.Layer); !ok {
			e.add(path+".layer", "unknown layer %q", l.Layer)
		}
	}
	if l.Sublayer < 0 || l.Sublayer >= Sublayers {
		e.add(path+".sublayer", "%d outside 0..%d", l.Sublayer, Sublayers-1)
	}
	if o := l.OpacityOr1(); o < 0 || o > 1 {
		e.add(path+".opacity", "%g outside 0..1", o)
	}
	if _, err := ParseColor(l.Tint); err != nil {
		e.add(path+".tint", "%v", err)
	}
	switch l.Kind {
	case KindTiles:
		f.checkTiles(e, path, l)
	case KindImage:
		if l.CollisionLayer != "" {
			e.add(path+".collisionLayer", "only tile layers collide")
		}
	case "":
		e.add(path+".kind", "missing")
	default:
		e.add(path+".kind", "unknown kind %q", l.Kind)
	}
}

func (f *File) checkTiles(e *errs, path string, l *MapLayer) {
	if l.Tileset == "" {
		e.add(path+".tileset", "missing")
	} else if _, ok := f.TilesetIndex(l.Tileset); !ok {
		e.add(path+".tileset", "unknown tileset %q", l.Tileset)
	}
	if l.Width < 0 || l.Height < 0 {
		e.add(path, "negative size %dx%d", l.Width, l.Height)
		return
	}
	if n := l.Width * l.Height; len(l.Tiles) != n {
		e.add(path+".tiles", "%d entries, want width*height = %d", len(l.Tiles), n)
	}
	for i, t := range l.Tiles {
		if t.bad != "" {
			e.add(path+".tiles["+strconv.Itoa(i)+"]", "%s", t.bad)
		}
	}
}
