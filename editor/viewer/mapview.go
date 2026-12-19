package viewer

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/editor/viewkit"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tiled"
	"github.com/weakpixel/engine/tilemap"
)

// objRef points at an object: a layer of the map's Tiled data and an index in
// its Objects. layer is -1 for none.
type objRef struct{ layer, obj int }

var noObject = objRef{layer: -1}

func (r objRef) ok() bool { return r.layer >= 0 }

// mapView shows a Tiled map: its tile and image layers are the engine's own
// TileLayer entities, its objects are outlines over them, and the panel
// lists the layers with a checkbox each.
type mapView struct {
	tiledBase
	handle  tilemap.MapHandle
	version uint32
	ents    []ecs.Entity
	// own is Tiled's own visibility of each layer, parallel to Map.Layers
	// (the drawable layer's Visible is composed with the groups). user holds the
	// toggles the user made, by layer path, so they survive a reload.
	own   []bool
	user  map[string]bool
	names bool
	// hover and sel are the object under the mouse and the clicked one.
	hover, sel objRef
	levels     []string
}

// CapMapLayers is the map preview's capability: its controls
// [idObjectNames] and "layer.<n>" are documented in
// doc/design/tool-protocol.md#capabilities.
const CapMapLayers = "map.layers"

// idObjectNames shows the names of the map's objects.
const idObjectNames = "objects.names"

// Capabilities implements [toolshell.Capable].
func (*mapView) Capabilities() []string { return []string{CapMapLayers} }

// Open implements [toolshell.Tool].
func (v *mapView) Open(s *toolshell.Shell, key string) error {
	v.shell, v.key = s, key
	v.hover, v.sel = noObject, noObject
	v.user, v.names = map[string]bool{}, true
	h, err := tilemap.LoadMapSync(v.scope, key)
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.handle = h
	v.levels = levelsOfMap(lookupOf(s), key)
	if err := v.spawn(); err != nil {
		return err
	}
	v.ready = true
	s.Frame(v.mapData().Bounds())
	return nil
}

// mapData is the loaded map.
func (v *mapView) mapData() *tilemap.Map { return v.shell.Engine().Stores().Maps().Get(v.handle) }

// mapVersion is the version of the map in its store; a hot reload raises it.
func (v *mapView) mapVersion() uint32 {
	return v.shell.Engine().Stores().Maps().Generic().Version(asset.HandleOf[tilemap.Map](v.handle.Ref))
}

// spawn creates the layer entities of the current map and reads Tiled's own
// visibility of the layers.
func (v *mapView) spawn() error {
	e := v.shell.Engine()
	ents, err := tilemap.Spawn(e.World(), e.Stores().Maps(), v.handle, tilemap.SpawnOptions{})
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.ents, v.version = ents, v.mapVersion()
	v.own = ownVisibility(v.shell.FS(), v.key, len(v.mapData().Tiled.Layers))
	v.applyVisibility()
	return nil
}

// ownVisibility reads the file again for each layer's own "visible" flag, in
// the order of Map.Layers (depth first, a group before its children). The
// loaded map only has the flag composed with the groups, which would leave
// the children of a hidden group unchecked after the group is checked. It
// returns nil when the file cannot be read, and the caller then falls back
// to the composed flag.
func ownVisibility(fsys fs.FS, key string, n int) []bool {
	if fsys == nil {
		return nil
	}
	data, err := fs.ReadFile(fsys, key)
	if err != nil {
		return nil
	}
	m, err := tiled.DecodeMap(data)
	if err != nil {
		return nil
	}
	var out []bool
	var walk func([]tiled.Layer)
	walk = func(ls []tiled.Layer) {
		for i := range ls {
			out = append(out, ls[i].Visible)
			walk(ls[i].Layers)
		}
	}
	walk(m.Layers)
	if len(out) != n {
		return nil
	}
	return out
}

// on is the state of the checkbox of layer i.
func (v *mapView) on(i int) bool {
	m := v.mapData()
	l := &m.Tiled.Layers[i]
	if on, ok := v.user[l.Path]; ok {
		return on
	}
	if v.own != nil {
		return v.own[i]
	}
	if l.MapLayer >= 0 {
		return m.Layers[l.MapLayer].Visible
	}
	return true
}

// shown reports whether layer i is drawn: its checkbox and those of all its
// groups are on.
func (v *mapView) shown(i int) bool {
	m := v.mapData()
	for ; i >= 0; i = m.Tiled.Layers[i].Parent {
		if !v.on(i) {
			return false
		}
	}
	return true
}

// applyVisibility hides the tile and image layers that are not shown.
func (v *mapView) applyVisibility() {
	w := v.shell.Engine().World()
	for _, en := range v.ents {
		if tl := ecs.GetCompOrNil[tilemap.TileLayer](w, en); tl != nil {
			tl.Hidden = !v.shown(v.tiledIndex(int(tl.Index)))
		}
	}
}

// tiledIndex is the index in Tiled.Layers of drawable layer mapLayer (an
// index in Map.Layers), or -1.
func (v *mapView) tiledIndex(mapLayer int) int {
	for i := range v.mapData().Tiled.Layers {
		if v.mapData().Tiled.Layers[i].MapLayer == mapLayer {
			return i
		}
	}
	return -1
}

// close removes the layer entities.
func (v *mapView) close(s *toolshell.Shell) {
	w := s.Engine().World()
	for _, en := range v.ents {
		if w.IsAlive(en) {
			w.DeleteEntity(en)
		}
	}
	v.ents, v.ready = nil, false
}

// anchor is the world position of an object's X, Y.
func anchor(l *tilemap.TiledLayer, o *tiled.Object) gfx.Vec2 {
	return tilemap.ObjectPos(l, o, gfx.Vec2{})
}

// Update implements [toolshell.Tool]: a reloaded map, the object under the
// mouse and a click that selects it.
func (v *mapView) Update(s *toolshell.Shell) {
	if !v.ready {
		return
	}
	if v.mapVersion() != v.version {
		v.reload()
	}
	v.hover = v.objectAt(s.MouseWorld(), hitPx*float32(viewkit.DeviceScale())/pxPerUnit(s))
	if click, _ := v.ptr.update(s); click {
		if v.hover == v.sel {
			v.sel = noObject
		} else {
			v.sel = v.hover
		}
	}
}

// reload spawns the layers again after the map changed on disk. The camera
// and the toggles stay; the selection stays when the same object (by layer
// path and id) is still there.
func (v *mapView) reload() {
	var selPath string
	var selID int
	if v.sel.ok() {
		l, o := v.object(v.sel)
		selPath, selID = l.Path, o.ID
	}
	v.close(v.shell)
	if err := v.spawn(); err != nil {
		v.shell.ReportError(err)
		return
	}
	v.ready = true
	v.hover, v.sel = noObject, noObject
	if selPath != "" {
		m := v.mapData()
		for i := range m.Tiled.Layers {
			if m.Tiled.Layers[i].Path != selPath {
				continue
			}
			for j := range m.Tiled.Layers[i].Objects {
				if m.Tiled.Layers[i].Objects[j].ID == selID {
					v.sel = objRef{i, j}
				}
			}
		}
	}
	v.shell.SetContent(v.mapData().Bounds())
}

// objectAt returns the topmost object of a shown layer under world position
// p; tol is the reach in world units for lines and points.
func (v *mapView) objectAt(p gfx.Vec2, tol float32) objRef {
	m := v.mapData()
	for i := len(m.Tiled.Layers) - 1; i >= 0; i-- {
		l := &m.Tiled.Layers[i]
		if l.Kind != tilemap.Objects || !v.shown(i) {
			continue
		}
		for j := len(l.Objects) - 1; j >= 0; j-- {
			if hit(&l.Objects[j], anchor(l, &l.Objects[j]), p, tol) {
				return objRef{i, j}
			}
		}
	}
	return noObject
}

// object returns the referenced object.
func (v *mapView) object(r objRef) (*tilemap.TiledLayer, *tiled.Object) {
	l := &v.mapData().Tiled.Layers[r.layer]
	return l, &l.Objects[r.obj]
}

// layerColor is the outline colour of object layer i: the palette entry of
// its rank among the object layers.
func (v *mapView) layerColor(i int) color.RGBA {
	rank := 0
	for _, l := range v.mapData().Tiled.Layers[:i] {
		if l.Kind == tilemap.Objects {
			rank++
		}
	}
	return layerPalette[rank%len(layerPalette)]
}

// Draw implements [toolshell.Tool]: the map's border, then the outlines and
// names of the objects of the shown layers.
func (v *mapView) Draw(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if !v.ready {
		return
	}
	m := v.mapData()
	b := s.WindowRect(m.Bounds()).Grow(1)
	s.StrokePolyline(screen, []gfx.Vec2{b.Min, {X: b.Max.X, Y: b.Min.Y}, b.Max, {X: b.Min.X, Y: b.Max.Y}}, true, 1, outline)
	scale := pxPerUnit(s)
	for i := range m.Tiled.Layers {
		l := &m.Tiled.Layers[i]
		if l.Kind != tilemap.Objects || !v.shown(i) {
			continue
		}
		c := v.layerColor(i)
		for j := range l.Objects {
			o := &l.Objects[j]
			oc := c
			if !o.Visible {
				oc = dim(c)
			}
			drawObject(s, screen, o, anchor(l, o), oc, 1)
			if v.names {
				v.drawName(s, screen, o, anchor(l, o), scale, false)
			}
		}
	}
	for _, r := range []objRef{v.hover, v.sel} {
		if !r.ok() {
			continue
		}
		l, o := v.object(r)
		c := colHoverLine
		if r == v.sel {
			c = colSelLine
		}
		drawObject(s, screen, o, anchor(l, o), c, 2)
		v.drawName(s, screen, o, anchor(l, o), scale, true)
	}
}

// objectLabel is the name written on an object: its name, else its class,
// else the GID of a tile object.
func objectLabel(o *tiled.Object) string {
	switch {
	case o.Name != "":
		return o.Name
	case o.Class != "":
		return o.Class
	case o.Shape == tiled.ShapeTile:
		return "gid " + strconv.FormatUint(uint64(o.GID), 10)
	}
	return ""
}

// drawName writes the label of o at the top-left of its outline. Unless
// forced (hover and selection), only when o is big enough on screen to carry
// it: its width must exceed the label's and be at least viewkit.MinLabelPx. A point
// has no size and is labelled once the view is zoomed in to two pixels per
// unit.
func (v *mapView) drawName(s *toolshell.Shell, screen ebiten.FinalScreen, o *tiled.Object, at gfx.Vec2, scale float32, force bool) {
	text := objectLabel(o)
	if text == "" {
		return
	}
	lo, hi := at, at
	for _, pl := range outlines(o, at) {
		for _, p := range pl.pts {
			lo = gfx.Vec2{X: min(lo.X, p.X), Y: min(lo.Y, p.Y)}
			hi = gfx.Vec2{X: max(hi.X, p.X), Y: max(hi.Y, p.Y)}
		}
	}
	w := (hi.X - lo.X) * scale
	if !force {
		fits := v.cache.Fits(text, w)
		if o.Shape == tiled.ShapePoint {
			fits = scale >= 2
		}
		if !fits {
			return
		}
	}
	p := s.WindowPoint(lo)
	b := screen.Bounds()
	if p.X > float32(b.Dx()) || p.Y > float32(b.Dy()) || p.X < -400 || p.Y < -40 {
		return
	}
	v.cache.Draw(screen, text, p.X+1, p.Y+1)
}

// State implements [toolshell.Tool].
func (v *mapView) State() toolshell.State {
	p := toolshell.State{Title: path.Base(v.key)}
	if !v.ready {
		return p
	}
	m := v.mapData()
	td := m.Tiled
	size := "infinite"
	if !td.Infinite {
		size = fmt.Sprintf("%d × %d cells, %d × %d px", td.Width, td.Height, td.Width*m.TileW, td.Height*m.TileH)
	}
	var sets []string
	for _, ts := range m.Tilesets {
		sets = append(sets, ts.Name)
	}
	bg := "none"
	if td.Background != 0 {
		bg = tiled.Color(td.Background).String()
	}
	info := []toolshell.Control{
		toolshell.Readout("map.size", "Size", size),
		toolshell.Readout("map.cell", "Cell", fmt.Sprintf("%d × %d px", m.TileW, m.TileH)),
		toolshell.Readout("map.orientation", "Orientation", "orthogonal"),
		toolshell.Readout("map.class", "Class", orDash(td.Class)),
		toolshell.Readout("map.layers", "Layers", fmt.Sprint(len(m.Tiled.Layers))),
		toolshell.Readout("map.tilesets", "Tilesets", orDash(strings.Join(sets, ", "))),
		toolshell.Readout("map.background", "Background", bg+" (not drawn by the engine)"),
	}
	info = append(info, propFields("map.prop.", td.Props)...)
	layers := make([]toolshell.Control, len(m.Tiled.Layers))
	for i := range m.Tiled.Layers {
		l := &m.Tiled.Layers[i]
		depth := 0
		for q := l.Parent; q >= 0; q = m.Tiled.Layers[q].Parent {
			depth++
		}
		name := l.Name
		if name == "" {
			name = fmt.Sprintf("(%s layer %d)", l.Kind, l.ID) // a panel label is never empty
		}
		layers[i] = toolshell.Boolean("layer."+strconv.Itoa(i), strings.Repeat("  ", depth)+name, v.on(i)).WithHint(l.Kind.String() + " layer")
	}
	levels := []toolshell.Control{toolshell.Readout("levels.none", "Levels", "none (no level of the map's package uses it)")}
	if len(v.levels) > 0 {
		levels = levels[:0]
		for i, lv := range v.levels {
			levels = append(levels, toolshell.Action("level."+strconv.Itoa(i), "Open "+path.Base(lv)).WithHint(lv))
		}
	}
	p.Groups = []toolshell.Group{
		{ID: "map", Label: "Map", Controls: info},
		{ID: "layers", Label: "Layers", Controls: layers},
		{ID: "objects", Label: "Objects", Controls: []toolshell.Control{toolshell.Boolean(idObjectNames, "Names", v.names)}},
		{ID: "object", Label: "Object", Controls: v.objectFields()},
		{ID: "levels", Label: "Levels", Controls: levels},
		v.shell.ViewGroup(),
	}
	return p
}

// objectFields describes the selected object, else the one under the mouse.
func (v *mapView) objectFields() []toolshell.Control {
	r, which := v.sel, "selected"
	if !r.ok() {
		r, which = v.hover, "hover"
	}
	if !r.ok() {
		return []toolshell.Control{toolshell.Readout("obj.which", "Object", "click an object to select it")}
	}
	l, o := v.object(r)
	pos := anchor(l, o)
	fields := []toolshell.Control{
		toolshell.Readout("obj.which", "Object", fmt.Sprintf("%d (%s)", o.ID, which)),
		toolshell.Readout("obj.name", "Name", orDash(o.Name)),
		toolshell.Readout("obj.class", "Class", orDash(o.Class)),
		toolshell.Readout("obj.shape", "Shape", o.Shape.String()),
		toolshell.Readout("obj.layer", "Layer", l.Path),
		toolshell.Readout("obj.pos", "Position", viewkit.PointText(pos)),
	}
	if o.Width != 0 || o.Height != 0 {
		fields = append(fields, toolshell.Readout("obj.size", "Size", fmt.Sprintf("%g × %g", o.Width, o.Height)))
	}
	if o.Shape == tiled.ShapeTile {
		fields = append(fields, toolshell.Readout("obj.gid", "GID", fmt.Sprint(o.GID)))
	}
	return append(fields, propFields("obj.prop.", o.Props)...)
}

// Set implements [toolshell.Tool].
func (v *mapView) Set(id string, val json.RawMessage) error {
	switch {
	case id == idObjectNames:
		return json.Unmarshal(val, &v.names)
	case strings.HasPrefix(id, "layer."):
		i, err := strconv.Atoi(strings.TrimPrefix(id, "layer."))
		if m := v.mapData(); err != nil || i < 0 || i >= len(m.Tiled.Layers) {
			return fmt.Errorf("view: unknown control %q", id)
		}
		var on bool
		if err := json.Unmarshal(val, &on); err != nil {
			return fmt.Errorf("view: bad value %s", val)
		}
		v.user[v.mapData().Tiled.Layers[i].Path] = on
		v.applyVisibility()
		return nil
	}
	return fmt.Errorf("view: unknown control %q", id)
}

// Invoke implements [toolshell.Tool]: "level.<i>" opens the i-th level
// that uses the map.
func (v *mapView) Invoke(command string, _ json.RawMessage) (json.RawMessage, error) {
	i, ok := levelIndex(command, len(v.levels))
	if !ok {
		return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
	}
	return nil, v.shell.OpenFile(v.levels[i])
}

// levelIndex parses the action "level.<i>" into i, below n.
func levelIndex(command string, n int) (int, bool) {
	rest, ok := strings.CutPrefix(command, "level.")
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(rest)
	return i, err == nil && i >= 0 && i < n
}
