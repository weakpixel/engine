package worldfile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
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

// fieldPath is the path of a field of the object at path ("" is the root).
func fieldPath(path, field string) string {
	if path == "" {
		return field
	}
	return path + "." + field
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
	f.Camera.check(&e, "camera")
	if f.Camera != nil && f.Camera.Anchor != nil {
		e.add("camera.anchor", "only a room's camera block can set it, because rooms have different sizes")
	}
	checkBorders(&e, "borders", f.Borders)
	checkScript(&e, "script", f.Script)
	f.Props.check(&e, "props")
	if len(f.Layers) > MaxLayers {
		e.add("layers", "%d layers, at most %d", len(f.Layers), MaxLayers)
	}
	checkIDs(&e, "layers", len(f.Layers), func(i int) string { return f.Layers[i].ID })
	checkIDs(&e, "tilesets", len(f.Tilesets), func(i int) string { return f.Tilesets[i].ID })
	for i := range f.Layers {
		f.checkLayer(&e, itemPath("layers", f.Layers[i].ID, i), &f.Layers[i])
	}
	for i, t := range f.Tilesets {
		if t.Source == "" {
			e.add(itemPath("tilesets", t.ID, i)+".source", "missing")
		}
	}
	checkIDs(&e, "rooms", len(f.Rooms), func(i int) string { return f.Rooms[i].ID })
	for i, r := range f.Rooms {
		checkBorders(&e, roomPath(r.ID, i)+".borders", r.Borders)
	}
	f.checkEffectRanges(&e)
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

// Check reports what is wrong with the values of fx, each error starting
// with the field ("blend: ...").
func (fx *Effect) Check() error {
	var e errs
	checkEffect(&e, "", fx)
	return errors.Join(e...)
}

func checkEffect(e *errs, path string, fx *Effect) {
	if fx.Blend != "" && !slices.Contains(BlendNames, fx.Blend) {
		e.add(fieldPath(path, "blend"), "unknown blend %q", fx.Blend)
	}
	if _, err := ParseColor(fx.Clear); err != nil {
		e.add(fieldPath(path, "clear"), "%v", err)
	}
	if fx.Glow != nil {
		fx.Glow.check(e, fieldPath(path, "glow"))
	}
}

// checkLayer validates one layer: its kind and the fields its kind allows.
func (f *File) checkLayer(e *errs, path string, l *Layer) {
	l.Props.check(e, path+".props")
	if l.Effect != nil {
		checkEffect(e, path+".effect", l.Effect)
	}
	switch l.Kind {
	case KindTiles, KindImage, KindObjects:
	case "":
		e.add(path+".kind", "missing: every layer has a kind (%s), and rooms fill the world's layers (the old world format had none, see worlds.md)", strings.Join(Kinds, ", "))
		return
	default:
		e.add(path+".kind", "unknown kind %q, want %s", l.Kind, strings.Join(Kinds, ", "))
		return
	}
	only := func(field, kind string, set bool) {
		if set && l.Kind != kind {
			e.add(path+"."+field, "only %s layers have it", kind)
		}
	}
	only("ySort", KindObjects, l.YSort)
	only("screen", KindObjects, l.Screen)
	only("tilesets", KindTiles, len(l.Tilesets) > 0)
	only("collisionCategory", KindTiles, l.CollisionCategory != "")
	only("oneWay", KindTiles, l.OneWay != "")
	only("chunked", KindTiles, l.Chunked != nil)
	only("dataOnly", KindTiles, l.DataOnly)
	only("image", KindImage, l.Image != "")
	only("repeatX", KindImage, l.RepeatX)
	only("repeatY", KindImage, l.RepeatY)
	only("scroll", KindImage, l.Scroll != (Vec{}))
	if l.Kind == KindObjects {
		drawn := l.Offset != (Vec{}) || l.Opacity != nil || l.Parallax != nil ||
			l.Tint != "" || l.Shader != "" || l.ShaderParams != [4]float32{}
		if drawn {
			e.add(path, "objects layers have no offset, opacity, parallax, tint or shader")
		}
		return
	}
	if o := l.OpacityOr1(); o < 0 || o > 1 {
		e.add(path+".opacity", "%g outside 0..1", o)
	}
	if _, err := ParseColor(l.Tint); err != nil {
		e.add(path+".tint", "%v", err)
	}
	if l.Kind != KindTiles {
		return
	}
	switch {
	case l.OneWay == "":
	case !slices.Contains(OneWays, l.OneWay):
		e.add(path+".oneWay", "unknown side %q, want %s", l.OneWay, strings.Join(OneWays, ", "))
	}
	if len(l.Tilesets) == 0 {
		e.add(path+".tilesets", "missing: a tile layer uses at least one tileset")
	}
	seen := map[string]bool{}
	for _, ts := range l.Tilesets {
		switch _, ok := f.TilesetIndex(ts); {
		case !ok:
			e.add(path+".tilesets", "unknown tileset %q", ts)
		case seen[ts]:
			e.add(path+".tilesets", "tileset %q listed twice", ts)
		}
		seen[ts] = true
	}
}

// checkRoom validates a decoded room against the world.
func (f *File) checkRoom(r *Room) error {
	var e errs
	path := roomPath(r.ID, 0)
	if r.oldFormat {
		e.add(path+".mapLayers", "the old world format: layers are defined once in the world's \"layers\", and a room fills them in its \"layers\" (see worlds.md)")
	}
	if r.Size.X <= 0 || r.Size.Y <= 0 {
		e.add(path+".size", "must be positive, got %gx%g", r.Size.X, r.Size.Y)
	}
	r.Camera.check(&e, path+".camera")
	r.Props.check(&e, path+".props")
	for _, id := range slices.Sorted(maps.Keys(r.Layers)) {
		c := r.Layers[id]
		f.checkContent(&e, path+".layers["+id+"]", id, &c)
	}
	f.checkRoomEffects(&e, path, r)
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
			switch l, ok := f.Layer(o.Layer); {
			case !ok:
				e.add(op+".layer", "unknown layer %q", o.Layer)
			case l.Kind != KindObjects:
				e.add(op+".layer", "layer %q is a %s layer; objects go on objects layers", o.Layer, l.Kind)
			}
		}
	}
	return errors.Join(e...)
}

// checkRoomEffects validates the room's own effects of the world's layers.
func (f *File) checkRoomEffects(e *errs, path string, r *Room) {
	for _, id := range slices.Sorted(maps.Keys(r.Effects)) {
		at := path + ".effects[" + id + "]"
		if _, ok := f.Layer(id); !ok {
			e.add(at, "unknown layer %q", id)
		}
		fx := r.Effects[id]
		if fx.Off && fx != (RoomEffect{Off: true}) {
			e.add(at, "off with other fields")
		}
		checkEffect(e, at, &Effect{Blend: fx.Blend, Clear: fx.Clear, Glow: fx.Glow})
	}
}

// checkContent validates a room's content c of the layer id.
func (f *File) checkContent(e *errs, path, id string, c *RoomLayer) {
	l, ok := f.Layer(id)
	if !ok {
		e.add(path, "unknown layer %q", id)
		return
	}
	tiles := c.CellOrigin != (Point{}) || c.Width != 0 || c.Height != 0 || c.Tiles != nil
	switch l.Kind {
	case KindObjects:
		e.add(path, "layer %q is an objects layer: its content is the objects that name it", id)
	case KindImage:
		if tiles {
			e.add(path, "image layer %q has no cells", id)
		}
	case KindTiles:
		if c.Image != "" {
			e.add(path+".image", "tile layer %q has no image", id)
		}
		f.checkTiles(e, path, l, c)
	}
}

func (f *File) checkTiles(e *errs, path string, l *Layer, c *RoomLayer) {
	if c.Width < 0 || c.Height < 0 {
		e.add(path, "negative size %dx%d", c.Width, c.Height)
		return
	}
	if n := c.Width * c.Height; len(c.Tiles) != n {
		e.add(path+".tiles", "%d entries, want width*height = %d", len(c.Tiles), n)
	}
	// The cell's path is built only for a bad cell: a room has thousands
	// of cells, and building it for each would allocate per cell on load.
	tilePath := func(i int) string { return path + ".tiles[" + strconv.Itoa(i) + "]" }
	for i, t := range c.Tiles {
		switch {
		case t.bad != "":
			e.add(tilePath(i), "%s", t.bad)
		case t.Set != "" && !slices.Contains(l.Tilesets, t.Set):
			e.add(tilePath(i)+".set", "tileset %q is not one of layer %q's tilesets", t.Set, l.ID)
		}
	}
}
