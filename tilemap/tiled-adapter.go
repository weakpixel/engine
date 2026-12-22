package tilemap

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/tiled"
)

// This file is the Tiled adapter: it turns a decoded tiled.Map into the
// neutral [mapSpec] that [buildMap] consumes, plus the [TiledData] that keeps
// what the tile model has no place for. Nothing else in the package reads
// Tiled's file model, apart from the tileset loader.

// tiledMapFile is Decode's result: the decoded file plus its dependencies.
type tiledMapFile struct {
	file *tiled.Map
	// tilesets is parallel to file.Tilesets: the external tileset, or the
	// images of an embedded collection.
	tilesets []mapTilesetDeps
	// images maps image-layer image paths to their sprites.
	images map[string]asset.DepRef[render.Sprite]
	// shaders maps layer shader keys to their shaders.
	shaders map[string]asset.DepRef[render.Shader]
}

type mapTilesetDeps struct {
	external asset.DepRef[Tileset]
	images   []asset.DepRef[render.Sprite]
}

// decodeTiled decodes the file with package tiled and declares its
// dependencies; finishTiled runs the adapter and the builder.
func decodeTiled(ctx *asset.DecodeContext, data []byte) (tiledMapFile, error) {
	file, err := tiled.DecodeMap(data)
	if err != nil {
		return tiledMapFile{}, err
	}
	spec := tiledMapFile{file: file, tilesets: make([]mapTilesetDeps, len(file.Tilesets)), images: map[string]asset.DepRef[render.Sprite]{},
		shaders: map[string]asset.DepRef[render.Shader]{}}
	for i, ts := range file.Tilesets {
		if ts.Embedded != nil {
			spec.tilesets[i].images = declareImages(ctx, ts.Embedded)
		} else {
			spec.tilesets[i].external = asset.OptionalDep[Tileset](ctx, ts.Source)
		}
	}
	// Image-layer images load even for invisible layers: the game may show
	// them later.
	var walk func([]tiled.Layer)
	walk = func(ls []tiled.Layer) {
		for i := range ls {
			l := &ls[i]
			if l.Kind == tiled.ImageLayer && l.Image != "" {
				if _, ok := spec.images[l.Image]; !ok {
					spec.images[l.Image] = asset.OptionalDep[render.Sprite](ctx, l.Image)
				}
			}
			if key := layerShaderKey(l); key != "" {
				if _, ok := spec.shaders[key]; !ok {
					spec.shaders[key] = asset.OptionalDep[render.Shader](ctx, key)
				}
			}
			walk(l.Layers)
		}
	}
	walk(file.Layers)
	return spec, nil
}

func (l mapLoader) finishTiled(ctx *asset.FinishContext, dec tiledMapFile) (Map, error) {
	f := dec.file
	sets, remap, err := l.buildTilesets(ctx, dec)
	if err != nil {
		return Map{}, err
	}
	images := make(map[string]gfx.SpriteHandle, len(dec.images))
	for p, ref := range dec.images {
		if asset.DepErr(ctx, ref) == nil { // a missing image draws nothing
			images[p] = gfx.SpriteHandle{Ref: asset.Resolve(ctx, ref).Ref()}
		}
	}
	shaders := make(map[string]gfx.ShaderHandle, len(dec.shaders))
	for k, ref := range dec.shaders {
		if asset.DepErr(ctx, ref) == nil { // a missing shader draws the layer plain
			shaders[k] = gfx.ShaderHandle{Ref: asset.Resolve(ctx, ref).Ref()}
		}
	}

	td := &TiledData{
		Infinite: f.Infinite, Width: f.Width, Height: f.Height,
		Background: gfx.Color(f.Background), Class: f.Class, Props: f.Props,
	}
	fl := flattener{images: images, shaders: shaders, sprites: l.sprites, remap: remap, td: td}
	fl.walk(f.Layers, inherited{parent: -1, opacity: 1, parallax: gfx.Vec2{X: 1, Y: 1}, visible: true})
	if err := errors.Join(fl.errs...); err != nil {
		return Map{}, err
	}

	spec := mapSpec{
		tileW: f.TileWidth, tileH: f.TileHeight,
		renderOrder:    renderOrders[f.RenderOrder],
		parallaxOrigin: vec(f.ParallaxOrigin),
		tilesets:       sets,
		layers:         fl.layers,

		placeholderSize: l.sprites.Get(gfx.SpriteHandle{}).Size,
	}
	spec.bounds = tiledBounds(f, fl.layers)
	m, err := buildMap(spec)
	if err != nil {
		return Map{}, err
	}
	m.Tiled = td
	return m, nil
}

var renderOrders = map[string]RenderOrder{"right-down": RightDown, "right-up": RightUp, "left-down": LeftDown, "left-up": LeftUp}

func vec(p tiled.Point) gfx.Vec2 { return gfx.Vec2{X: float32(p.X), Y: float32(p.Y)} }

// gidRemap turns Tiled GIDs into dense map-wide tile ids. Tiled leaves gaps
// between tilesets (and a collection tileset can skip ids); the tile model's
// ids are one run per tileset, in order.
type gidRemap struct {
	runs []gidRun
	last int // the run of the previous lookup: cells of a layer cluster
}

type gidRun struct {
	gid   uint32 // Tiled's first GID of the tileset
	count uint32
	id    uint32 // the first tile id
}

// tile returns the tile id of a Tiled GID, and false for a GID that is in
// no tileset's range.
func (r *gidRemap) tile(gid uint32) (uint32, bool) {
	if len(r.runs) == 0 {
		return 0, false
	}
	if run := r.runs[r.last]; gid >= run.gid && gid-run.gid < run.count {
		return run.id + gid - run.gid, true
	}
	for i, run := range r.runs {
		if gid >= run.gid && gid-run.gid < run.count {
			r.last = i
			return run.id + gid - run.gid, true
		}
	}
	return 0, false
}

// buildTilesets builds the builder's tilesets from the map's tilesets, with the
// dense ids and the GID remap, and checks that Tiled's ranges do not overlap.
func (l mapLoader) buildTilesets(ctx *asset.FinishContext, dec tiledMapFile) ([]specTileset, *gidRemap, error) {
	f := dec.file
	sets := make([]specTileset, len(f.Tilesets))
	remap := &gidRemap{runs: make([]gidRun, len(f.Tilesets))}
	next := uint32(1)
	for i, mt := range f.Tilesets {
		deps := dec.tilesets[i]
		ts := &sets[i]
		if mt.Embedded != nil {
			sprites, missing := resolveImages(ctx, mt.Embedded, deps.images)
			built := buildTileset(mt.Embedded, render.AtlasHandle{}, sprites, missing, l.sprites)
			*ts = specTileset{name: built.Name, tiles: built.Tiles, gridScale: built.GridScale}
		} else {
			h := TilesetHandle{Ref: asset.Resolve(ctx, deps.external).Ref()}
			if asset.DepErr(ctx, deps.external) != nil {
				// The tileset failed to load (its own error is the report):
				// placeholder tiles stand in for the gids the map's layers use
				// from its range, so the other tilesets keep their gids.
				hi := uint32(math.MaxUint32)
				if i+1 < len(f.Tilesets) {
					hi = f.Tilesets[i+1].FirstGID
				}
				*ts = specTileset{name: mt.Source, handle: h, tiles: placeholderTiles(usedGIDs(f.Layers, mt.FirstGID, hi))}
			} else {
				built := l.tilesets.Get(h)
				*ts = specTileset{name: built.Name, handle: h, tiles: built.Tiles, gridScale: built.GridScale}
			}
		}
		ts.first = next
		remap.runs[i] = gidRun{gid: mt.FirstGID, count: uint32(len(ts.tiles)), id: next}
		next += uint32(len(ts.tiles))
	}
	var errs []error
	for i := 1; i < len(f.Tilesets); i++ {
		if end := f.Tilesets[i-1].FirstGID + remap.runs[i-1].count; end > f.Tilesets[i].FirstGID {
			errs = append(errs, fmt.Errorf("tileset %q (firstgid %d) overlaps tileset %q (firstgid %d)",
				sets[i-1].name, f.Tilesets[i-1].FirstGID, sets[i].name, f.Tilesets[i].FirstGID))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}
	return sets, remap, nil
}

// inherited is what a group passes on to its children: Tiled composes
// offsets by adding, opacity, tint and parallax by multiplying, and
// visibility by "and".
type inherited struct {
	parent   int
	path     string
	offset   gfx.Vec2
	opacity  float32
	tint     gfx.Color
	parallax gfx.Vec2
	visible  bool
}

// flattener lists the Tiled layer tree depth-first, bottom to top, each group
// before its children, into TiledData.Layers (every layer) and layers (the
// drawable ones, with effective values).
type flattener struct {
	images  map[string]gfx.SpriteHandle
	shaders map[string]gfx.ShaderHandle
	sprites render.SpriteStore
	remap   *gidRemap
	td      *TiledData

	layers []Layer
	errs   []error
}

func (fl *flattener) walk(tree []tiled.Layer, in inherited) {
	for i := range tree {
		src := &tree[i]
		tl := TiledLayer{
			ID: src.ID, Name: src.Name, Path: in.path + src.Name, Parent: in.parent,
			Class: src.Class, Props: src.Props, MapLayer: -1,
			Offset: in.offset.Add(vec(src.Offset)),
		}
		eff := Layer{
			Name:     src.Name,
			Offset:   tl.Offset,
			Opacity:  in.opacity * float32(src.Opacity),
			Tint:     mulColor(in.tint, gfx.Color(src.Tint)),
			Parallax: gfx.Vec2{X: in.parallax.X * float32(src.Parallax.X), Y: in.parallax.Y * float32(src.Parallax.Y)},
			Visible:  in.visible && src.Visible,
		}
		switch src.Kind {
		case tiled.TileLayer:
			tl.Kind, eff.Kind = Tiles, Tiles
			eff.Origin, eff.W, eff.H, eff.Cells = fl.cells(src, tl.Path)
		case tiled.ObjectLayer:
			tl.Kind = Objects
			tl.Objects, tl.DrawOrder = src.Objects, src.DrawOrder
		case tiled.ImageLayer:
			tl.Kind, eff.Kind = Image, Image
			eff.RepeatX, eff.RepeatY = src.RepeatX, src.RepeatY
			if h, ok := fl.images[src.Image]; ok {
				eff.Image, eff.ImageSize = h, fl.sprites.Get(h).Size
			}
		case tiled.GroupLayer:
			tl.Kind = Group
		}
		if tl.Kind == Tiles || tl.Kind == Image {
			if key := layerShaderKey(src); key != "" {
				eff.Shader = fl.shaders[key]
			}
			p, err := parseShaderParams(src.Props, tl.Path)
			if err != nil {
				fl.errs = append(fl.errs, err)
			}
			eff.Params = p
			tl.MapLayer = len(fl.layers)
			eff.tiled = int32(len(fl.td.Layers) + 1)
			fl.layers = append(fl.layers, eff)
		}
		fl.td.Layers = append(fl.td.Layers, tl)
		if src.Kind == tiled.GroupLayer {
			fl.walk(src.Layers, inherited{
				parent: len(fl.td.Layers) - 1, path: tl.Path + "/", offset: tl.Offset, opacity: eff.Opacity,
				tint: eff.Tint, parallax: eff.Parallax, visible: eff.Visible,
			})
		}
	}
}

// cells returns a tile layer's cells as one dense grid of tile ids. A finite
// layer's data is used as is. An infinite layer's chunks are merged into a
// grid covering their union, which costs memory for sparse maps but keeps
// cell lookups and the extract's culling a plain index computation. GIDs that
// are in no tileset are reported (at most maxBadCells of a layer, then a
// count) and become empty cells.
func (fl *flattener) cells(l *tiled.Layer, path string) (origin image.Point, w, h int, out []Cell) {
	raw := l.Data
	origin, w, h = image.Point{}, l.Width, l.Height
	if l.Chunks != nil {
		var bounds image.Rectangle
		for _, c := range l.Chunks {
			bounds = bounds.Union(image.Rect(c.X, c.Y, c.X+c.Width, c.Y+c.Height))
		}
		origin, w, h = bounds.Min, bounds.Dx(), bounds.Dy()
		raw = make([]uint32, w*h)
		for _, c := range l.Chunks {
			for y := range c.Height {
				row := (c.Y-bounds.Min.Y+y)*w + c.X - bounds.Min.X
				copy(raw[row:row+c.Width], c.Data[y*c.Width:(y+1)*c.Width])
			}
		}
	}
	out = make([]Cell, len(raw))
	bad := 0
	for j, r := range raw {
		gid, flip := tiled.SplitGID(r)
		if gid == 0 {
			continue
		}
		id, ok := fl.remap.tile(gid)
		if !ok {
			bad++
			if bad <= maxBadCells {
				fl.errs = append(fl.errs, fmt.Errorf("layer %q: cell (%d,%d): GID %d is not a tile of any tileset",
					path, origin.X+j%w, origin.Y+j/w, gid))
			}
			continue
		}
		out[j] = MakeCell(id, fromTiledFlip(flip))
	}
	if bad > maxBadCells {
		fl.errs = append(fl.errs, fmt.Errorf("layer %q: %d more cells with bad GIDs", path, bad-maxBadCells))
	}
	return origin, w, h, out
}

// fromTiledFlip converts Tiled's flip flags; the hexagonal bit is dropped.
func fromTiledFlip(f tiled.Flip) Flip {
	var out Flip
	if f&tiled.FlipH != 0 {
		out |= FlipH
	}
	if f&tiled.FlipV != 0 {
		out |= FlipV
	}
	if f&tiled.FlipD != 0 {
		out |= FlipD
	}
	return out
}

// tiledBounds is the map's rectangle in map pixels: Width x Height cells for
// a finite map; for an infinite one the union of its tile layers' cells, or
// Width x Height when it has none.
func tiledBounds(f *tiled.Map, layers []Layer) gfx.Rect {
	tw, th := float32(f.TileWidth), float32(f.TileHeight)
	full := gfx.Rect{Max: gfx.Vec2{X: float32(f.Width) * tw, Y: float32(f.Height) * th}}
	if !f.Infinite {
		return full
	}
	var r gfx.Rect
	found := false
	for i := range layers {
		l := &layers[i]
		if l.Kind != Tiles || l.W == 0 || l.H == 0 {
			continue
		}
		lr := gfx.Rect{
			Min: gfx.Vec2{X: float32(l.Origin.X) * tw, Y: float32(l.Origin.Y) * th},
			Max: gfx.Vec2{X: float32(l.Origin.X+l.W) * tw, Y: float32(l.Origin.Y+l.H) * th},
		}
		if !found {
			r, found = lr, true
			continue
		}
		r = gfx.Rect{
			Min: gfx.Vec2{X: min(r.Min.X, lr.Min.X), Y: min(r.Min.Y, lr.Min.Y)},
			Max: gfx.Vec2{X: max(r.Max.X, lr.Max.X), Y: max(r.Max.Y, lr.Max.Y)},
		}
	}
	if !found {
		return full
	}
	return r
}

// usedGIDs returns how many placeholder tiles stand in for a tileset that
// failed to load: one more than the highest GID of [lo, hi) that a tile
// layer of the map uses, counted from lo, 0 when none does.
func usedGIDs(layers []tiled.Layer, lo, hi uint32) int {
	n := 0
	note := func(raw []uint32) {
		for _, r := range raw {
			if gid, _ := tiled.SplitGID(r); gid >= lo && gid < hi {
				n = max(n, int(gid-lo)+1)
			}
		}
	}
	var walk func([]tiled.Layer)
	walk = func(ls []tiled.Layer) {
		for i := range ls {
			note(ls[i].Data)
			for _, c := range ls[i].Chunks {
				note(c.Data)
			}
			walk(ls[i].Layers)
		}
	}
	walk(layers)
	return n
}
