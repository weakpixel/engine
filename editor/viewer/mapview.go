package viewer

import (
	"encoding/json"
	"fmt"
	"image/color"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/editor/viewkit"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/support/tiledimport"
	"github.com/weakpixel/engine/formats/worldfile"
)

// objRef points at an object: a layer of the converted map and an index in
// its Objects. layer is -1 for none.
type objRef struct{ layer, obj int }

var noObject = objRef{layer: -1}

func (r objRef) ok() bool { return r.layer >= 0 }

// mapView shows a Tiled map, converted in memory to a native world with one
// room: its tile and image layers are the engine's own TileLayer entities,
// its objects are outlines over them, and the panel lists the layers with a
// checkbox each.
type mapView struct {
	tiledBase
	// file is the converted map, room the tile map of the world's one room.
	file asset.Handle[tiledimport.Result]
	room tilemap.MapHandle
	// fileVersion and roomVersion are the versions on screen; a hot reload
	// raises them.
	fileVersion, roomVersion uint32
	ents                     []ecs.Entity
	// user holds the toggles the user made, by layer path, so they survive a
	// reload.
	user  map[string]bool
	names bool
	// hover and sel are the object under the mouse and the clicked one.
	hover, sel objRef
	// selPath and selID find the clicked object again after a reload: the
	// path of its layer and its id.
	selPath string
	selID   int
}

// convertLoader loads a Tiled map as the world it converts to. Loading it as
// an asset gives the preview hot reload, and keeps the last good map while
// the file is broken.
type convertLoader struct{}

func (convertLoader) Decode(ctx *asset.DecodeContext, data []byte) (*tiledimport.Result, error) {
	return tiledimport.Convert(ctx.Key.Path, data)
}

func (convertLoader) Finish(_ *asset.FinishContext, r *tiledimport.Result) (tiledimport.Result, error) {
	return *r, nil
}

func (convertLoader) Unload(*tiledimport.Result) {}

// worldKeyOf is the key the preview gives the converted world. No file has
// it: the text lives in the engine only (game.Engine.SetWorldData).
func worldKeyOf(mapKey string) string { return mapKey + worldfile.Suffix }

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
	var err error
	if v.file, err = asset.LoadSync[tiledimport.Result](v.scope, key); err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.setWorld()
	if v.room, err = tilemap.LoadMapSync(v.scope, worldKeyOf(key)+"#"+tiledimport.RoomID); err != nil {
		return fmt.Errorf("view: %w", err)
	}
	if err := v.spawn(); err != nil {
		return err
	}
	v.ready = true
	s.Frame(v.bounds())
	return nil
}

// files is the store of the converted maps.
func (v *mapView) files() *asset.Store[tiledimport.Result] {
	return asset.StoreOf[tiledimport.Result](v.shell.Engine().Assets())
}

// data is the converted map.
func (v *mapView) data() *tiledimport.Result { return v.files().Get(v.file) }

// setWorld hands the converted world to the engine, which reloads the room.
func (v *mapView) setWorld() {
	v.fileVersion = v.files().Version(v.file)
	v.shell.Engine().SetWorldData(worldKeyOf(v.key), v.data().World)
}

// roomMap is the loaded tile map.
func (v *mapView) roomMap() *tilemap.Map { return v.shell.Engine().Stores().Maps().Get(v.room) }

// loadedRoom is the version of the tile map in its store.
func (v *mapView) loadedRoom() uint32 {
	return v.shell.Engine().Stores().Maps().Generic().Version(asset.HandleOf[tilemap.Map](v.room.Ref))
}

// origin is the world position of the map's top-left corner.
func (v *mapView) origin() gfx.Vec2 {
	p := v.data().Position
	return gfx.Vec2{X: float32(p.X), Y: float32(p.Y)}
}

// bounds is the map's rectangle in the world.
func (v *mapView) bounds() gfx.Rect {
	size, at := v.data().Size, v.origin()
	return gfx.Rect{Min: at, Max: at.Add(gfx.Vec2{X: float32(size.X), Y: float32(size.Y)})}
}

// spawn creates the layer entities of the current map.
func (v *mapView) spawn() error {
	e := v.shell.Engine()
	ents, err := tilemap.Spawn(e.World(), e.Stores().Maps(), v.room, tilemap.SpawnOptions{Pos: v.origin()})
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.ents, v.roomVersion = ents, v.loadedRoom()
	v.applyVisibility()
	return nil
}

// on is the state of the checkbox of layer i: the user's, else Tiled's own
// visibility of the layer, without that of its groups.
func (v *mapView) on(i int) bool {
	l := &v.data().Layers[i]
	if on, ok := v.user[l.Path]; ok {
		return on
	}
	return l.Visible
}

// shown reports whether layer i is drawn: its checkbox and those of all its
// groups are on.
func (v *mapView) shown(i int) bool {
	layers := v.data().Layers
	for ; i >= 0; i = layers[i].Parent {
		if !v.on(i) {
			return false
		}
	}
	return true
}

// applyVisibility hides the tile and image layers that are not shown. A room
// that has not caught up with a changed file yet can have a layer the file
// has lost: it is hidden.
func (v *mapView) applyVisibility() {
	w := v.shell.Engine().World()
	room := v.roomMap()
	for _, en := range v.ents {
		if tl := ecs.GetCompOrNil[tilemap.TileLayer](w, en); tl != nil {
			i := -1
			if int(tl.Index) < len(room.Layers) {
				i = v.layerIndex(room.Layers[tl.Index].Name)
			}
			tl.Hidden = i < 0 || !v.shown(i)
		}
	}
}

// layerIndex is the index of the layer that became the world layer id, or -1.
func (v *mapView) layerIndex(id string) int {
	return slices.IndexFunc(v.data().Layers, func(l tiledimport.Layer) bool { return l.WorldLayer == id })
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

// anchor is the world position of an object's X, Y: the top-left corner of
// rectangles, ellipses and text, the point of points, polygons and
// polylines, and the bottom-left corner of tile objects (Tiled's convention).
// Parallax is ignored.
func anchor(l *tiledimport.Layer, o *tiled.Object) gfx.Vec2 {
	return gfx.Vec2{X: float32(l.Offset.X + o.X), Y: float32(l.Offset.Y + o.Y)}
}

// Update implements [toolshell.Tool]: a reloaded map, the object under the
// mouse and a click that selects it.
func (v *mapView) Update(s *toolshell.Shell) {
	if !v.ready {
		return
	}
	if v.files().Version(v.file) != v.fileVersion {
		v.reloadFile()
	}
	if v.loadedRoom() != v.roomVersion {
		if v.respawn(); !v.ready {
			return
		}
	}
	v.hover = v.objectAt(s.MouseWorld(), hitPx*float32(viewkit.DeviceScale())/pxPerUnit(s))
	if click, _ := v.ptr.update(s); click {
		v.toggleSelection()
	}
}

// toggleSelection selects the object under the mouse, or nothing when it is
// selected already.
func (v *mapView) toggleSelection() {
	if v.hover == v.sel || !v.hover.ok() {
		v.sel, v.selPath, v.selID = noObject, "", 0
		return
	}
	v.sel = v.hover
	l, o := v.object(v.sel)
	v.selPath, v.selID = l.Path, o.ID
}

// reloadFile takes over the map after it changed on disk; the room follows
// when its assets are loaded. The camera and the toggles stay.
func (v *mapView) reloadFile() {
	v.setWorld()
	v.hover = noObject
	v.sel = v.find(v.selPath, v.selID)
	v.applyVisibility()
	v.shell.SetContent(v.bounds())
}

// find returns the object id of the object layer at path, or noObject.
func (v *mapView) find(path string, id int) objRef {
	for i, l := range v.data().Layers {
		if l.Path != path {
			continue
		}
		for j := range l.Objects {
			if l.Objects[j].ID == id {
				return objRef{i, j}
			}
		}
	}
	return noObject
}

// respawn replaces the layer entities after the room reloaded.
func (v *mapView) respawn() {
	v.close(v.shell)
	if err := v.spawn(); err != nil {
		v.shell.ReportError(err)
		return
	}
	v.ready = true
}

// objectAt returns the topmost object of a shown layer under world position
// p; tol is the reach in world units for lines and points.
func (v *mapView) objectAt(p gfx.Vec2, tol float32) objRef {
	m := v.data()
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := &m.Layers[i]
		if l.Kind != tiled.ObjectLayer || !v.shown(i) {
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
func (v *mapView) object(r objRef) (*tiledimport.Layer, *tiled.Object) {
	l := &v.data().Layers[r.layer]
	return l, &l.Objects[r.obj]
}

// layerColor is the outline colour of object layer i: the palette entry of
// its rank among the object layers.
func (v *mapView) layerColor(i int) color.RGBA {
	rank := 0
	for _, l := range v.data().Layers[:i] {
		if l.Kind == tiled.ObjectLayer {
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
	m := v.data()
	b := s.WindowRect(v.bounds()).Grow(1)
	s.StrokePolyline(screen, []gfx.Vec2{b.Min, {X: b.Max.X, Y: b.Min.Y}, b.Max, {X: b.Min.X, Y: b.Max.Y}}, true, 1, outline)
	scale := pxPerUnit(s)
	for i := range m.Layers {
		l := &m.Layers[i]
		if l.Kind != tiled.ObjectLayer || !v.shown(i) {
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
	m := v.data()
	td := m.Map
	size := "infinite"
	if !td.Infinite {
		size = fmt.Sprintf("%d × %d cells, %d × %d px", td.Width, td.Height, td.Width*td.TileWidth, td.Height*td.TileHeight)
	}
	sets := make([]string, len(td.Tilesets))
	for i, ts := range td.Tilesets {
		if sets[i] = path.Base(ts.Source); ts.Embedded != nil {
			sets[i] = ts.Embedded.Name
		}
	}
	bg := "none"
	if td.Background != 0 {
		bg = td.Background.String()
	}
	info := []toolshell.Control{
		toolshell.Readout("map.size", "Size", size),
		toolshell.Readout("map.cell", "Cell", fmt.Sprintf("%d × %d px", td.TileWidth, td.TileHeight)),
		toolshell.Readout("map.orientation", "Orientation", "orthogonal"),
		toolshell.Readout("map.class", "Class", orDash(td.Class)),
		toolshell.Readout("map.layers", "Layers", fmt.Sprint(len(m.Layers))),
		toolshell.Readout("map.tilesets", "Tilesets", orDash(strings.Join(sets, ", "))),
		toolshell.Readout("map.background", "Background", bg+" (not drawn by the engine)"),
	}
	info = append(info, propFields("map.prop.", td.Props)...)
	layers := make([]toolshell.Control, len(m.Layers))
	for i := range m.Layers {
		l := &m.Layers[i]
		depth := 0
		for q := l.Parent; q >= 0; q = m.Layers[q].Parent {
			depth++
		}
		name := l.Name
		if name == "" {
			name = fmt.Sprintf("(%s layer %d)", kindText(l.Kind), l.ID) // a panel label is never empty
		}
		layers[i] = toolshell.Boolean("layer."+strconv.Itoa(i), strings.Repeat("  ", depth)+name, v.on(i)).WithHint(kindText(l.Kind) + " layer")
	}
	p.Groups = []toolshell.Group{
		{ID: "map", Label: "Map", Controls: info},
		{ID: "layers", Label: "Layers", Controls: layers},
		{ID: "objects", Label: "Objects", Controls: []toolshell.Control{toolshell.Boolean(idObjectNames, "Names", v.names)}},
		{ID: "object", Label: "Object", Controls: v.objectFields()},
		{ID: "warnings", Label: "Warnings", Controls: warningFields(m.Warnings)},
		v.shell.ViewGroup(),
	}
	return p
}

// kindText names a layer kind in the panel.
func kindText(k tiled.LayerKind) string {
	switch k {
	case tiled.TileLayer:
		return "tiles"
	case tiled.ObjectLayer:
		return "objects"
	case tiled.ImageLayer:
		return "image"
	}
	return "group"
}

// warningFields lists what the preview shows differently from Tiled.
func warningFields(warnings []string) []toolshell.Control {
	if len(warnings) == 0 {
		return []toolshell.Control{toolshell.Readout("warnings.none", "Warnings", "none")}
	}
	out := make([]toolshell.Control, len(warnings))
	for i, w := range warnings {
		out[i] = toolshell.Readout("warning."+strconv.Itoa(i), strconv.Itoa(i+1), w)
	}
	return out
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
		if m := v.data(); err != nil || i < 0 || i >= len(m.Layers) {
			return fmt.Errorf("view: unknown control %q", id)
		}
		var on bool
		if err := json.Unmarshal(val, &on); err != nil {
			return fmt.Errorf("view: bad value %s", val)
		}
		v.user[v.data().Layers[i].Path] = on
		v.applyVisibility()
		return nil
	}
	return fmt.Errorf("view: unknown control %q", id)
}

// Invoke implements [toolshell.Tool]: the preview has no action.
func (v *mapView) Invoke(string, json.RawMessage) (json.RawMessage, error) {
	return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
}
