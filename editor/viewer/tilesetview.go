package viewer

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// tickDuration is how far the animation clock moves each tick; the shell
// runs the engine at its fixed rate.
const tickDuration = time.Second / 60

// Colors of the tileset overlay.
var (
	colCollision = color.RGBA{R: 255, G: 90, B: 90, A: 255}
	colBorder    = color.RGBA{R: 70, G: 190, B: 220, A: 220}
	colAnimMark  = color.RGBA{R: 90, G: 255, B: 160, A: 255}
)

// animMarkPx is the side of the mark on an animated tile, in window pixels.
const animMarkPx = 4

// tileEntity is a sprite entity of a tileset tile.
type tileEntity struct {
	id     int
	entity ecs.Entity
}

// shownText is a text of the host in the overlay, and the scope that holds
// its tileset; zero while the view shows the file.
type shownText struct {
	key   string
	scope *asset.Scope
}

// tilesetView shows every tile of a tileset, one sprite entity per tile: the
// tiles of a single image where they are in it, with the pixels no tile uses
// darkened around them, and those of an image collection on a grid.
//
// It shows the text the host has of the file, saved or not (ShowText). Each
// text is served from the shell's overlay file system under a key of its own
// beside the file, so the engine's loaders read it as they read a file. It is
// not a reload of one key: that keeps the sprites a tileset published, and
// reports each one a grid with fewer tiles no longer has as an error.
type tilesetView struct {
	tiledBase
	handle  tilemap.TilesetHandle
	version uint32
	tiles   []tileEntity
	// cols and rows are the grid, cell the size of a cell in pixels.
	cols, rows int
	cell       gfx.Vec2
	// margin is the border around the grid, spacing the gap between cells;
	// both are 0 for a collection.
	margin, spacing float32
	// size is the size of the image, zero for a collection and for an image
	// that failed to load, and unused the parts of it outside the cells.
	size      image.Point
	unused    []image.Rectangle
	clock     time.Duration
	ids       bool
	collision bool
	animate   bool
	borders   bool
	// text is what is loaded of the host's text, texts how many there were.
	text  shownText
	texts int
	// hover and sel are tile ids, -1 for none.
	hover, sel int
}

// CapTilesetTiles is the tileset preview's capability: the control
// [ControlTile] holds the selected tile and tile.prop.* its custom
// properties, so a host that edits the file can show them in a place of its
// own.
const CapTilesetTiles = "tileset.tiles"

// CapTilesetCollisionCategory is the tileset preview's capability: the engine
// reads the reserved property "collisionCategory" of a tile
// (tiled.ReservedTileProperties), so a host can offer a field for it.
const CapTilesetCollisionCategory = "tileset.collision-category"

// ControlTile is the hidden readout with the local id of the selected tile,
// "" for none ([CapTilesetTiles]).
const ControlTile = "tile.id"

var _ toolshell.Capable = (*tilesetView)(nil)

// Capabilities implements [toolshell.Capable].
func (*tilesetView) Capabilities() []string {
	return []string{CapTilesetCollisionCategory, CapTilesetTiles}
}

// tileset is the loaded tileset.
func (v *tilesetView) tileset() *tilemap.Tileset {
	return v.shell.Engine().Stores().Tilesets().Get(v.handle)
}

// Open implements [toolshell.Tool].
func (v *tilesetView) Open(s *toolshell.Shell, key string) error {
	v.shell, v.key = s, key
	v.hover, v.sel = -1, -1
	v.ids, v.collision, v.animate, v.borders = true, true, true, true
	if v.WantsText() {
		if _, err := fs.Stat(s.FS(), key); errors.Is(err, fs.ErrNotExist) {
			return nil // a tileset the host has not saved yet: its text comes next
		}
	}
	return v.load()
}

// load loads the file and frames it.
func (v *tilesetView) load() error {
	h, err := tilemap.LoadTilesetSync(v.scope, v.key)
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.handle = h
	v.spawn()
	v.ready = true
	v.shell.Frame(v.bounds())
	return nil
}

// WantsText implements [toolshell.TextPreviewer]: true with a host, which
// sends the text, and an overlay to serve it from.
func (v *tilesetView) WantsText() bool { return v.shell.Hosted() && v.shell.Overlay() != nil }

// ShowText implements [toolshell.TextPreviewer]. A text that does not load
// leaves the one before.
func (v *tilesetView) ShowText(text []byte) error {
	if _, err := tiled.DecodeTileset(text); err != nil {
		return fmt.Errorf("view: %s: %w", path.Base(v.key), err)
	}
	s := v.shell
	v.texts++
	next := shownText{
		key:   path.Join(path.Dir(v.key), fmt.Sprintf("~%d-%s", v.texts, path.Base(v.key))),
		scope: s.Engine().Assets().NewScope("tileset text"),
	}
	s.Overlay().Set(next.key, text)
	h, err := tilemap.LoadTilesetSync(next.scope, next.key)
	if err != nil {
		next.release(s)
		return fmt.Errorf("view: %w", err)
	}
	v.despawn(s)
	v.text.release(s)
	first := !v.ready
	v.text, v.handle, v.ready = next, h, true
	v.show()
	if first {
		s.Frame(v.bounds())
	}
	return nil
}

// release unloads the tileset of the text and stops serving it.
func (t shownText) release(s *toolshell.Shell) {
	if t.scope != nil {
		t.scope.Release()
		s.Overlay().Remove(t.key)
	}
}

// show spawns the tiles of the loaded tileset again.
func (v *tilesetView) show() {
	v.spawn()
	v.shell.SetContent(v.bounds())
	if v.sel >= len(v.tileset().Tiles) {
		v.sel = -1
	}
	v.hover = -1
}

// gridOf returns the columns and rows of the layout of a tileset: its own
// columns for a single image, else a square-ish grid.
func gridOf(file *tiled.Tileset, n int) (cols, rows int) {
	cols = file.Columns
	if cols <= 0 {
		cols = max(int(math.Ceil(math.Sqrt(float64(n)))), 1)
	}
	return cols, max((n+cols-1)/cols, 1)
}

// spawn puts one sprite entity per tile on the grid.
func (v *tilesetView) spawn() {
	ts := v.tileset()
	v.cell = ts.TileSize
	if v.cell.X <= 0 || v.cell.Y <= 0 {
		v.cell = gfx.Vec2{X: 16, Y: 16}
	}
	v.cols, v.rows = gridOf(ts.File, len(ts.Tiles))
	v.margin, v.spacing, v.size, v.unused = 0, 0, image.Point{}, nil
	if !ts.File.IsCollection() {
		v.margin, v.spacing = float32(ts.File.Margin), float32(ts.File.Spacing)
		if tex := v.texture(); tex != nil {
			v.size = tex.Size
			v.unused = unusedParts(ts.File, v.rows, tex.Size)
		}
	}
	w := v.shell.Engine().World()
	v.tiles = v.tiles[:0]
	for id := range ts.Tiles {
		t := &ts.Tiles[id]
		if t.Sprite.IsZero() {
			continue
		}
		// A sprite's default pivot is its center.
		pos := v.cellOrigin(id).Add(t.Size.Mul(0.5))
		en := ecs.NewEntity2(w, gfx.Transform{Pos: pos}, gfx.Sprite{ID: t.Sprite})
		v.tiles = append(v.tiles, tileEntity{id: id, entity: en})
	}
	v.version = v.tilesetVersion()
	v.clock = 0
}

// tilesetVersion is the version of the tileset in its store.
func (v *tilesetView) tilesetVersion() uint32 {
	return v.shell.Engine().Stores().Tilesets().Generic().Version(asset.HandleOf[tilemap.Tileset](v.handle.Ref))
}

// cellOrigin is the top-left corner of the cell of tile id.
func (v *tilesetView) cellOrigin(id int) gfx.Vec2 {
	return gfx.Vec2{
		X: v.margin + float32(id%v.cols)*(v.cell.X+v.spacing),
		Y: v.margin + float32(id/v.cols)*(v.cell.Y+v.spacing),
	}
}

// grid is the rectangle from the first cell to the last.
func (v *tilesetView) grid() gfx.Rect {
	return gfx.Rect{Min: v.cellOrigin(0), Max: v.cellOrigin(v.cols*v.rows - 1).Add(v.cell)}
}

// bounds is the rectangle of the whole image, or of the grid when there is
// no single image.
func (v *tilesetView) bounds() gfx.Rect {
	if v.size != (image.Point{}) {
		return gfx.Rect{Max: gfx.Vec2{X: float32(v.size.X), Y: float32(v.size.Y)}}
	}
	return gfx.Rect{Max: v.grid().Max}
}

// texture is the loaded image of a single-image tileset, else nil.
func (v *tilesetView) texture() *render.Texture {
	e, ts := v.shell.Engine(), v.tileset()
	if ts.Atlas.IsZero() {
		return nil
	}
	return asset.StoreOf[render.Texture](e.Assets()).Get(e.Stores().Atlases().Get(ts.Atlas).Texture)
}

// unusedParts returns the parts of an image of size pixels that no cell of
// the grid of file covers, as bands across the image. Bands may cross.
func unusedParts(file *tiled.Tileset, rows int, size image.Point) []image.Rectangle {
	var out []image.Rectangle
	add := func(x0, y0, x1, y1 int) {
		if r := image.Rect(x0, y0, x1, y1).Intersect(image.Rectangle{Max: size}); x0 < x1 && y0 < y1 && !r.Empty() {
			out = append(out, r)
		}
	}
	stepX, stepY := file.TileWidth+file.Spacing, file.TileHeight+file.Spacing
	right, bottom := file.Margin+file.Columns*stepX-file.Spacing, file.Margin+rows*stepY-file.Spacing
	add(0, 0, file.Margin, size.Y)
	add(0, 0, size.X, file.Margin)
	for c := 1; c < file.Columns; c++ {
		x := file.Margin + c*stepX
		add(x-file.Spacing, 0, x, size.Y)
	}
	for r := 1; r < rows; r++ {
		y := file.Margin + r*stepY
		add(0, y-file.Spacing, size.X, y)
	}
	add(right, 0, size.X, size.Y)
	add(0, bottom, size.X, size.Y)
	if last := file.TileCount - (rows-1)*file.Columns; last < file.Columns { // a last row that is not full
		add(file.Margin+last*stepX, bottom-file.TileHeight, right, bottom)
	}
	return out
}

// tileAt returns the id of the tile whose cell holds world position p, or -1
// for no cell or a cell without a tile.
func (v *tilesetView) tileAt(p gfx.Vec2) int {
	if !v.grid().Contains(p) {
		return -1
	}
	col := int((p.X - v.margin) / (v.cell.X + v.spacing))
	row := int((p.Y - v.margin) / (v.cell.Y + v.spacing))
	id := row*v.cols + col
	if o := v.cellOrigin(id); !(gfx.Rect{Min: o, Max: o.Add(v.cell)}).Contains(p) {
		return -1 // between two cells
	}
	ts := v.tileset()
	if id >= len(ts.Tiles) || ts.Tiles[id].Sprite.IsZero() {
		return -1
	}
	return id
}

// close removes the tile entities and goes back to the file on disk.
func (v *tilesetView) close(s *toolshell.Shell) {
	v.despawn(s)
	v.text.release(s)
	v.text, v.ready = shownText{}, false
}

// despawn removes the tile entities.
func (v *tilesetView) despawn(s *toolshell.Shell) {
	w := s.Engine().World()
	for _, t := range v.tiles {
		if w.IsAlive(t.entity) {
			w.DeleteEntity(t.entity)
		}
	}
	v.tiles = v.tiles[:0]
}

// Sync implements [toolshell.Syncer]: animated tiles show the frame of the
// clock, or their first frame when Animate is off.
func (v *tilesetView) Sync(s *toolshell.Shell) {
	if !v.ready {
		return
	}
	if v.animate {
		v.clock += tickDuration
	} else {
		v.clock = 0
	}
	ts, w := v.tileset(), s.Engine().World()
	for _, t := range v.tiles {
		tile := &ts.Tiles[t.id]
		if tile.AnimTotal <= 0 {
			continue
		}
		if sp := ecs.GetCompOrNil[gfx.Sprite](w, t.entity); sp != nil {
			sp.ID = tile.FrameAt(v.clock)
		}
	}
}

// Update implements [toolshell.Tool]: a reloaded tileset, the tile under the
// mouse and a click that selects it.
func (v *tilesetView) Update(s *toolshell.Shell) {
	if !v.ready {
		return
	}
	if v.tilesetVersion() != v.version {
		v.despawn(s)
		v.show()
	}
	v.hover = v.tileAt(s.MouseWorld())
	if click, _ := v.ptr.update(s); click {
		if v.hover == v.sel {
			v.sel = -1
		} else {
			v.sel = v.hover
		}
	}
}

// Draw implements [toolshell.Tool]: tile ids, collision shapes and the mark
// of animated tiles.
func (v *tilesetView) Draw(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if !v.ready {
		return
	}
	b := s.WindowRect(v.bounds()).Grow(1)
	s.StrokePolyline(screen, []gfx.Vec2{b.Min, {X: b.Max.X, Y: b.Min.Y}, b.Max, {X: b.Min.X, Y: b.Max.Y}}, true, 1, outline)
	v.drawUnused(s, screen)
	if v.borders {
		v.drawBorders(s, screen)
	}
	sw, sh := float32(screen.Bounds().Dx()), float32(screen.Bounds().Dy())
	ts := v.tileset()
	for _, t := range v.tiles {
		tile := &ts.Tiles[t.id]
		r := s.WindowRect(gfx.Rect{Min: v.cellOrigin(t.id), Max: v.cellOrigin(t.id).Add(v.cell)})
		if r.Max.X < 0 || r.Max.Y < 0 || r.Min.X > sw || r.Min.Y > sh {
			continue
		}
		if v.collision {
			for i := range tile.Shapes {
				o := shapeObject(&tile.Shapes[i])
				drawObject(s, screen, &o, v.cellOrigin(t.id).Add(gfx.Vec2{X: float32(o.X), Y: float32(o.Y)}), colCollision, 1)
			}
		}
		if tile.AnimTotal > 0 {
			s.FillRect(screen, r.Max.X-animMarkPx-1, r.Min.Y+1, animMarkPx, animMarkPx, colAnimMark)
		}
		if text := strconv.Itoa(t.id); v.ids && v.cache.Fits(text, r.Max.X-r.Min.X) {
			v.cache.Draw(screen, text, r.Min.X+1, r.Min.Y+1)
		}
	}
	for _, id := range []int{v.hover, v.sel} {
		if id < 0 || id >= len(ts.Tiles) {
			continue
		}
		c := colHoverLine
		if id == v.sel {
			c = colSelLine
		}
		r := s.WindowRect(gfx.Rect{Min: v.cellOrigin(id), Max: v.cellOrigin(id).Add(v.cell)})
		s.StrokePolyline(screen, []gfx.Vec2{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}, true, 2, c)
		v.cache.Draw(screen, strconv.Itoa(id), r.Min.X+1, r.Min.Y+1)
	}
}

// unusedShade is how bright the unused parts of the image are.
const unusedShade = 0.35

// drawUnused draws the parts of the image outside the cells, darkened. They
// stay opaque, so bands that cross look the same where they do.
func (v *tilesetView) drawUnused(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if len(v.unused) == 0 {
		return
	}
	tex := v.texture()
	if tex == nil || tex.Size != v.size {
		return // reloading: the next Update measures it again
	}
	for _, part := range v.unused {
		r := s.WindowRect(gfx.Rect{
			Min: gfx.Vec2{X: float32(part.Min.X), Y: float32(part.Min.Y)},
			Max: gfx.Vec2{X: float32(part.Max.X), Y: float32(part.Max.Y)},
		})
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(float64(r.Max.X-r.Min.X)/float64(part.Dx()), float64(r.Max.Y-r.Min.Y)/float64(part.Dy()))
		op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
		op.ColorScale.Scale(unusedShade, unusedShade, unusedShade, 1)
		screen.DrawImage(tex.Image.SubImage(part.Add(tex.Image.Bounds().Min)).(*ebiten.Image), &op)
	}
}

// minBorderPx is the smallest cell in window pixels that gets a border:
// smaller ones would show nothing but lines.
const minBorderPx = 5

// drawBorders draws the borders of the cells as lines across the grid, one
// between two cells that touch and two where there is a gap.
func (v *tilesetView) drawBorders(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if px := pxPerUnit(s); min(v.cell.X, v.cell.Y)*px < minBorderPx {
		return
	}
	g := s.WindowRect(v.grid())
	line := func(at gfx.Vec2, vertical bool) {
		p := s.WindowPoint(at)
		if vertical {
			s.FillRect(screen, p.X, g.Min.Y, 1, g.Max.Y-g.Min.Y, colBorder)
		} else {
			s.FillRect(screen, g.Min.X, p.Y, g.Max.X-g.Min.X, 1, colBorder)
		}
	}
	lines := func(n, step int, vertical bool) {
		for i := range n {
			o := v.cellOrigin(i * step)
			if i == 0 || v.spacing > 0 {
				line(o, vertical)
			}
			line(o.Add(v.cell), vertical)
		}
	}
	lines(v.cols, 1, true)
	lines(v.rows, v.cols, false)
}

// State implements [toolshell.Tool].
func (v *tilesetView) State() toolshell.State {
	p := toolshell.State{Title: path.Base(v.key)}
	if !v.ready {
		return p
	}
	ts := v.tileset()
	kind, columns := "image collection", "-"
	if !ts.File.IsCollection() {
		kind, columns = "single image", strconv.Itoa(ts.File.Columns)
	}
	info := []toolshell.Control{
		toolshell.Readout("tileset.name", "Name", ts.Name),
		toolshell.Readout("tileset.class", "Class", orDash(ts.Class)),
		toolshell.Readout("tileset.tile", "Tile size", fmt.Sprintf("%g × %g px", ts.TileSize.X, ts.TileSize.Y)),
		toolshell.Readout("tileset.count", "Tiles", strconv.Itoa(ts.File.TileCount)),
		toolshell.Readout("tileset.columns", "Columns", columns),
		toolshell.Readout("tileset.kind", "Kind", kind),
		toolshell.Readout("tileset.grid", "Grid scale", fmt.Sprint(ts.GridScale)),
	}
	info = append(info, propFields("tileset.prop.", ts.Props)...)
	show := []toolshell.Control{
		toolshell.Boolean("show.borders", "Tile borders", v.borders),
		toolshell.Boolean("show.ids", "Ids", v.ids),
		toolshell.Boolean("show.collision", "Collision", v.collision),
		toolshell.Boolean("show.animate", "Animate", v.animate),
	}
	p.Groups = []toolshell.Group{
		{ID: "tileset", Label: "Tileset", Controls: info},
		{ID: "show", Label: "Show", Controls: show},
		{ID: "tile", Label: "Tile", Controls: v.tileFields()},
		v.shell.ViewGroup(),
	}
	return p
}

// tileFields describes the selected tile, else the one under the mouse.
func (v *tilesetView) tileFields() []toolshell.Control {
	selected := toolshell.Readout(ControlTile, "Selected tile", "").AsHidden()
	if v.sel >= 0 {
		selected = toolshell.Readout(ControlTile, "Selected tile", strconv.Itoa(v.sel)).AsHidden()
	}
	id, which := v.sel, "selected"
	if id < 0 {
		id, which = v.hover, "hover"
	}
	ts := v.tileset()
	if id < 0 || id >= len(ts.Tiles) {
		return []toolshell.Control{selected, toolshell.Readout("tile.which", "Tile", "click a tile to select it")}
	}
	t := &ts.Tiles[id]
	fields := []toolshell.Control{
		selected,
		toolshell.Readout("tile.which", "Tile", fmt.Sprintf("%d (%s)", id, which)),
		toolshell.Readout("tile.class", "Class", orDash(t.Class)),
		toolshell.Readout("tile.size", "Image size", fmt.Sprintf("%g × %g px", t.Size.X, t.Size.Y)),
		toolshell.Readout("tile.shapes", "Collision shapes", strconv.Itoa(len(t.Shapes))),
	}
	if t.AnimTotal > 0 {
		fields = append(fields, toolshell.Readout("tile.anim", "Animation",
			fmt.Sprintf("%d frames, %s: %s", len(t.Anim), durationText(t.AnimTotal), frameIDs(ts.File, id))))
	}
	return append(fields, propFields("tile.prop.", t.Props)...)
}

// frameIDs lists the tile ids of the frames of tile id's animation.
func frameIDs(file *tiled.Tileset, id int) string {
	ft, ok := file.Tile(id)
	if !ok {
		return ""
	}
	ids := make([]string, len(ft.Animation))
	for i, f := range ft.Animation {
		ids[i] = strconv.Itoa(f.TileID)
	}
	return strings.Join(ids, ", ")
}

// Set implements [toolshell.Tool].
func (v *tilesetView) Set(id string, val json.RawMessage) error {
	var target *bool
	switch id {
	case "show.borders":
		target = &v.borders
	case "show.ids":
		target = &v.ids
	case "show.collision":
		target = &v.collision
	case "show.animate":
		target = &v.animate
	default:
		return fmt.Errorf("view: unknown control %q", id)
	}
	return json.Unmarshal(val, target)
}

// Invoke implements [toolshell.Tool]: the tileset view has no actions.
func (v *tilesetView) Invoke(string, json.RawMessage) (json.RawMessage, error) {
	return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
}
