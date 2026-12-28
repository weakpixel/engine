// Package tiledimport converts a Tiled map (*.tmj, *.tmx) into the text of a native
// world with one room (see doc/guide/engine/worlds.md). The editor previews a
// Tiled map this way; games load native worlds only and never link this
// package. It imports the standard library and the engine's
// standard-library-only format packages.
package tiledimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/formats/worldfile"
)

// RoomID is the id of the one room of a converted map.
const RoomID = "map"

// Layer properties of a Tiled map that put a tile or image layer through a
// shader. They become the world layer's shader and shaderParams.
const (
	// PropShader is the .kage key of the layer's shader, relative to the map
	// file like an image layer's image.
	PropShader = "shader"
	// PropShaderParams is up to four comma-separated numbers for the
	// shader's Params uniform; missing ones are 0.
	PropShaderParams = "shaderParams"
)

// Result is a converted map.
type Result struct {
	// World is the text of the native world. It passes worldfile.Validate.
	World []byte
	// Map is the decoded Tiled map, for what a world has no place for.
	Map *tiled.Map
	// Layers are every layer of the map in draw order: depth-first, bottom
	// to top, a group before its children.
	Layers []Layer
	// Position is the room's position in the world: the top-left corner of
	// the map in map pixels, (0, 0) unless the map is infinite. World pixels
	// are therefore map pixels.
	Position worldfile.Vec
	// Size is the room's size in pixels.
	Size worldfile.Vec
	// Warnings say what the world shows or keeps differently, one line each.
	Warnings []string
}

// Layer is one layer of the Tiled map, drawable or not.
type Layer struct {
	*tiled.Layer
	// Path is the names of the enclosing groups and the layer, joined by
	// '/': "entity-group/entities". Paths need not be unique.
	Path string
	// Parent is the index in Result.Layers of the enclosing group, or -1.
	Parent int
	// Offset is the layer's offset composed with those of its groups, in
	// pixels.
	Offset tiled.Point
	// WorldLayer is the id of the world layer this one became, "" for
	// object and group layers and for a tile layer of a map without a usable
	// tileset. It is also the Name of the layer in the room's tilemap.Map.
	WorldLayer string
}

// Convert converts the Tiled map data, whose asset key is key; paths inside
// the map become asset keys relative to the asset root. It never reads
// another file, so a tileset or an image that is missing shows only when the
// world loads.
//
// Tile and image layers become world layers in draw order, with the offset,
// opacity, tint, parallax and visibility of their groups composed in. What a
// world cannot hold is a warning. A map package tiled rejects is an error, and
// so is one that is no valid world (more than worldfile.MaxLayers layers); all
// problems are reported together.
func Convert(key string, data []byte) (*Result, error) {
	m, err := tiled.DecodeMap(data)
	if err != nil {
		return nil, err
	}
	c := &converter{key: key, m: m, res: &Result{Map: m}}
	c.addTilesets()
	c.setBounds()
	c.walk(m.Layers, inherited{parent: -1, opacity: 1, tint: white, parallax: worldfile.Vec{X: 1, Y: 1}, visible: true})
	c.warnMap()
	if err := errors.Join(c.errs...); err != nil {
		return nil, err
	}
	if c.res.World, err = c.text(); err != nil {
		return nil, err
	}
	return c.res, nil
}

// converter holds the world while it is built.
type converter struct {
	key  string
	m    *tiled.Map
	res  *Result
	errs []error

	// sets are the world's tilesets; tilesetIDs is parallel to m.Tilesets
	// and "" for an embedded tileset, which no world can name.
	sets       []worldfile.Tileset
	tilesetIDs []string
	layers     []worldfile.Layer
	content    map[string]worldfile.RoomLayer
	// origin is the cell of the room's top-left corner.
	origin image.Point
}

func (c *converter) warnf(format string, args ...any) {
	c.res.Warnings = append(c.res.Warnings, fmt.Sprintf(format, args...))
}

// assetKey turns a path relative to the map into an asset key.
func (c *converter) assetKey(p string) string { return path.Join(path.Dir(c.key), p) }

// addTilesets gives every external tileset of the map an id: its file name
// without the suffix, numbered when two are equal.
func (c *converter) addTilesets() {
	taken := map[string]bool{}
	for _, ts := range c.m.Tilesets {
		if ts.Embedded != nil {
			c.warnf("tileset %q is stored in the map: its tiles are left out, export it to a .tsj or .tsx file", ts.Embedded.Name)
			c.tilesetIDs = append(c.tilesetIDs, "")
			continue
		}
		id := unique(withoutSuffix(path.Base(ts.Source), fileformat.KindTileset), "tileset", taken)
		c.tilesetIDs = append(c.tilesetIDs, id)
		c.sets = append(c.sets, worldfile.Tileset{ID: id, Source: c.assetKey(ts.Source)})
	}
}

// withoutSuffix returns the file name without a suffix of its kind.
func withoutSuffix(name string, kind fileformat.Kind) string {
	for _, suffix := range kind.Suffixes() {
		name = fileformat.TrimSuffix(name, suffix)
	}
	return name
}

// unique returns name, or other when it is empty, with a number when it is
// taken already, and takes it.
func unique(name, other string, taken map[string]bool) string {
	if name == "" {
		name = other
	}
	id := name
	for n := 2; taken[id]; n++ {
		id = name + "-" + strconv.Itoa(n)
	}
	taken[id] = true
	return id
}

// setBounds sets the room's rectangle: Width x Height cells for a finite
// map; for an infinite one the union of its tile layers' cells, or Width x
// Height when it has none.
func (c *converter) setBounds() {
	r := image.Rect(0, 0, c.m.Width, c.m.Height)
	if c.m.Infinite {
		var cells image.Rectangle
		var walk func([]tiled.Layer)
		walk = func(ls []tiled.Layer) {
			for i := range ls {
				cells = cells.Union(chunkBounds(&ls[i]))
				walk(ls[i].Layers)
			}
		}
		walk(c.m.Layers)
		if !cells.Empty() {
			r = cells
		}
	}
	c.origin = r.Min
	tw, th := float64(c.m.TileWidth), float64(c.m.TileHeight)
	c.res.Position = worldfile.Vec{X: float64(r.Min.X) * tw, Y: float64(r.Min.Y) * th}
	c.res.Size = worldfile.Vec{X: float64(r.Dx()) * tw, Y: float64(r.Dy()) * th}
}

// chunkBounds is the union of a layer's chunks, in cells.
func chunkBounds(l *tiled.Layer) image.Rectangle {
	var r image.Rectangle
	for _, ch := range l.Chunks {
		r = r.Union(image.Rect(ch.X, ch.Y, ch.X+ch.Width, ch.Y+ch.Height))
	}
	return r
}

// inherited is what a group passes on to its children: Tiled composes
// offsets by adding, opacity, tint and parallax by multiplying, and
// visibility by "and".
type inherited struct {
	parent   int
	path     string
	offset   tiled.Point
	opacity  float64
	tint     color
	parallax worldfile.Vec
	visible  bool
}

func (c *converter) walk(tree []tiled.Layer, in inherited) {
	for i := range tree {
		src := &tree[i]
		eff := inherited{
			path:     in.path + src.Name,
			offset:   tiled.Point{X: in.offset.X + src.Offset.X, Y: in.offset.Y + src.Offset.Y},
			opacity:  in.opacity * src.Opacity,
			tint:     in.tint.times(tintOf(src.Tint)),
			parallax: worldfile.Vec{X: in.parallax.X * src.Parallax.X, Y: in.parallax.Y * src.Parallax.Y},
			visible:  in.visible && src.Visible,
		}
		l := Layer{Layer: src, Path: eff.path, Parent: in.parent, Offset: eff.offset}
		switch src.Kind {
		case tiled.TileLayer:
			l.WorldLayer = c.addTiles(src, eff)
		case tiled.ImageLayer:
			l.WorldLayer = c.addImage(src, eff)
		}
		if l.WorldLayer == "" && len(src.Props) > 0 {
			c.warnf("layer %q: custom properties are left out: no world layer stands for it", eff.path)
		}
		c.res.Layers = append(c.res.Layers, l)
		eff.parent = len(c.res.Layers) - 1
		eff.path += "/"
		c.walk(src.Layers, eff)
	}
}

// props converts the custom properties of what (a layer or the map). A world
// holds plain values: object references and classes are left out with a
// warning. Colors take the world's format and files become asset keys.
func (c *converter) props(src tiled.Properties, what string) worldfile.Props {
	var out worldfile.Props
	var left []string
	for _, p := range src {
		var value any
		switch v := p.Value.(type) {
		case string:
			value = v
			if p.Type == "file" && v != "" {
				value = c.assetKey(v)
			}
		case tiled.Color:
			value = worldColor(v)
		case int, float64, bool:
			value = v
		}
		if value == nil || p.Name == "" || p.Type == "object" {
			left = append(left, strconv.Quote(p.Name))
			continue
		}
		out = append(out, worldfile.Prop{Name: p.Name, Value: value})
	}
	if len(left) > 0 {
		c.warnf("%s: custom properties without a plain value are left out: %s", what, strings.Join(left, ", "))
	}
	return out
}

// layerProps are the custom properties of a layer without those that name
// its shader.
func (c *converter) layerProps(l *tiled.Layer, p string) worldfile.Props {
	own := slices.DeleteFunc(slices.Clone(l.Props), func(p tiled.Property) bool {
		return p.Name == PropShader || p.Name == PropShaderParams
	})
	return c.props(own, fmt.Sprintf("layer %q", p))
}

// warnMap names what the map itself sets and a world does not have.
func (c *converter) warnMap() {
	if c.m.RenderOrder != "right-down" {
		c.warnf("render order %q: a world draws right-down", c.m.RenderOrder)
	}
	if c.m.Background != 0 {
		c.warnf("background color %s is left out", c.m.Background)
	}
}

// addLayer appends the world layer of src with the draw options eff and
// returns it for the fields of its kind. The pointer is valid until the next
// addLayer.
func (c *converter) addLayer(src *tiled.Layer, eff inherited, kind string) *worldfile.Layer {
	taken := map[string]bool{}
	for i := range c.layers {
		taken[c.layers[i].ID] = true
	}
	l := worldfile.Layer{ID: unique(src.Name, "layer", taken), Kind: kind, Props: c.layerProps(src, eff.path), Offset: c.offset(eff), Tint: eff.tint.text()}
	if eff.opacity != 1 {
		l.Opacity = &eff.opacity
	}
	if eff.parallax != (worldfile.Vec{X: 1, Y: 1}) {
		l.Parallax = &eff.parallax
	}
	if !eff.visible {
		l.Visible = &eff.visible
	}
	if shader, ok := src.Props.String(PropShader); ok && shader != "" {
		l.Shader = c.assetKey(shader)
	}
	params, err := shaderParams(src.Props, eff.path)
	if err != nil {
		c.errs = append(c.errs, err)
	}
	l.ShaderParams = params
	c.layers = append(c.layers, l)
	return &c.layers[len(c.layers)-1]
}

// offset is the world layer's offset. A parallax layer lines up with the
// others at the map's parallax origin in Tiled and at the room's corner in a
// world, so the difference goes into the offset.
func (c *converter) offset(eff inherited) worldfile.Vec {
	return worldfile.Vec{
		X: eff.offset.X + (c.res.Position.X-c.m.ParallaxOrigin.X)*(1-eff.parallax.X),
		Y: eff.offset.Y + (c.res.Position.Y-c.m.ParallaxOrigin.Y)*(1-eff.parallax.Y),
	}
}

func (c *converter) addImage(src *tiled.Layer, eff inherited) string {
	l := c.addLayer(src, eff, worldfile.KindImage)
	if src.Image != "" {
		l.Image = c.assetKey(src.Image)
	}
	l.RepeatX, l.RepeatY = src.RepeatX, src.RepeatY
	// Images hang on the room's corner, cells on their cell origin.
	l.Offset.X -= c.res.Position.X
	l.Offset.Y -= c.res.Position.Y
	return l.ID
}

// addTiles adds a tile layer and the room's cells of it. A map without an
// external tileset has no tile a world could name: the layer is left out.
func (c *converter) addTiles(src *tiled.Layer, eff inherited) string {
	if len(c.sets) == 0 {
		return ""
	}
	raw, rect := gids(src)
	cells, used := c.cells(raw, rect, eff.path)
	if len(used) == 0 { // an empty layer still needs a tileset
		used = []string{c.sets[0].ID}
	}
	l := c.addLayer(src, eff, worldfile.KindTiles)
	l.Tilesets = used
	for i := range cells {
		if cells[i].Set == used[0] {
			cells[i].Set = "" // the layer's first tileset is the default
		}
	}
	if c.content == nil {
		c.content = map[string]worldfile.RoomLayer{}
	}
	c.content[l.ID] = worldfile.RoomLayer{
		CellOrigin: worldfile.Point{X: rect.Min.X - c.origin.X, Y: rect.Min.Y - c.origin.Y},
		Width:      rect.Dx(), Height: rect.Dy(), Tiles: cells,
	}
	return l.ID
}

// gids returns a tile layer's raw GIDs as one dense grid and its rectangle
// in cells. The chunks of an infinite layer are merged into their union.
func gids(l *tiled.Layer) ([]uint32, image.Rectangle) {
	if l.Chunks == nil {
		return l.Data, image.Rect(0, 0, l.Width, l.Height)
	}
	r := chunkBounds(l)
	raw := make([]uint32, r.Dx()*r.Dy())
	for _, ch := range l.Chunks {
		for y := range ch.Height {
			row := (ch.Y-r.Min.Y+y)*r.Dx() + ch.X - r.Min.X
			copy(raw[row:row+ch.Width], ch.Data[y*ch.Width:(y+1)*ch.Width])
		}
	}
	return raw, r
}

// maxBadCells is how many bad cells of a layer are named before they are
// only counted.
const maxBadCells = 5

// cells converts raw GIDs and returns the ids of the tilesets they use, in
// the order of the map's tilesets. Cells of an embedded tileset are empty. A
// GID below every tileset is an error; one above a tileset's last tile shows
// when the room loads, as the tileset is not read here.
func (c *converter) cells(raw []uint32, rect image.Rectangle, p string) ([]worldfile.Tile, []string) {
	out := make([]worldfile.Tile, len(raw))
	inUse := make([]bool, len(c.m.Tilesets))
	bad := 0
	for i, r := range raw {
		out[i].Empty = true
		gid, flip := tiled.SplitGID(r)
		if gid == 0 {
			continue
		}
		set := c.tilesetOf(gid)
		if set < 0 {
			if bad++; bad <= maxBadCells {
				c.errs = append(c.errs, fmt.Errorf("layer %q: cell (%d,%d): GID %d is not a tile of any tileset",
					p, rect.Min.X+i%rect.Dx(), rect.Min.Y+i/rect.Dx(), gid))
			}
			continue
		}
		if c.tilesetIDs[set] == "" {
			continue
		}
		inUse[set] = true
		out[i] = worldfile.Tile{Set: c.tilesetIDs[set], ID: int(gid - c.m.Tilesets[set].FirstGID), Flip: worldFlip(flip)}
	}
	if bad > maxBadCells {
		c.errs = append(c.errs, fmt.Errorf("layer %q: %d more cells with bad GIDs", p, bad-maxBadCells))
	}
	var used []string
	for i, on := range inUse {
		if on {
			used = append(used, c.tilesetIDs[i])
		}
	}
	return out, used
}

// tilesetOf returns the index of the tileset gid belongs to: the last one
// that starts at or before it, -1 for none. Maps have few tilesets.
func (c *converter) tilesetOf(gid uint32) int {
	for i := len(c.m.Tilesets) - 1; i >= 0; i-- {
		if gid >= c.m.Tilesets[i].FirstGID {
			return i
		}
	}
	return -1
}

// worldFlip converts Tiled's flip flags; the hexagonal bit is dropped.
func worldFlip(f tiled.Flip) worldfile.Flip {
	var out worldfile.Flip
	if f&tiled.FlipH != 0 {
		out |= worldfile.FlipHorizontal
	}
	if f&tiled.FlipV != 0 {
		out |= worldfile.FlipVertical
	}
	if f&tiled.FlipD != 0 {
		out |= worldfile.FlipDiagonal
	}
	return out
}

// text writes the world and checks it.
func (c *converter) text() ([]byte, error) {
	name := withoutSuffix(path.Base(c.key), fileformat.KindMap)
	if c.layers == nil {
		c.layers = []worldfile.Layer{}
	}
	if c.sets == nil {
		c.sets = []worldfile.Tileset{}
	}
	doc := struct {
		Format      string              `json:"format"`
		Version     int                 `json:"version"`
		Name        string              `json:"name,omitempty"`
		DefaultRoom string              `json:"defaultRoom"`
		TileSize    worldfile.Point     `json:"tileSize"`
		Props       worldfile.Props     `json:"props,omitempty"`
		Layers      []worldfile.Layer   `json:"layers"`
		Tilesets    []worldfile.Tileset `json:"tilesets"`
		Rooms       []worldfile.Room    `json:"rooms"`
	}{
		Format: worldfile.Format, Version: worldfile.Version, Name: name, DefaultRoom: RoomID,
		TileSize: worldfile.Point{X: c.m.TileWidth, Y: c.m.TileHeight},
		Props:    c.props(c.m.Props, "the map"),
		Layers:   c.layers, Tilesets: c.sets,
		Rooms: []worldfile.Room{{
			ID: RoomID, Position: c.res.Position, Size: c.res.Size, Layers: c.content, Objects: []worldfile.Object{},
		}},
	}
	text, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("tiledimport: %w", err)
	}
	if err := worldfile.Validate(text); err != nil {
		return nil, fmt.Errorf("the map does not fit a world: %w", err)
	}
	return text, nil
}

// shaderParams parses the shaderParams property of the layer at path p, if
// it has one.
func shaderParams(props tiled.Properties, p string) (out [4]float32, err error) {
	s, ok := props.String(PropShaderParams)
	if !ok || strings.TrimSpace(s) == "" {
		return out, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) > len(out) {
		return out, fmt.Errorf("layer %q: shaderParams %q has %d values, want at most %d", p, s, len(parts), len(out))
	}
	var errs []error
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 32)
		if err != nil {
			errs = append(errs, fmt.Errorf("layer %q: shaderParams %q: value %d is not a number", p, s, i+1))
			continue
		}
		out[i] = float32(v)
	}
	return out, errors.Join(errs...)
}
