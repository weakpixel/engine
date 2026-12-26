package tilemap

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file is the room adapter: it turns one room of a native world
// document (key "<file>.world.json#<room>") into the neutral mapSpec that
// buildMap consumes. Map.Layers[i] is the world's i-th tile or image layer
// (worldfile.File.MapLayers), data-only and empty layers included, so
// callers can pair them by index.

// roomMapFile is the decoded room plus its dependencies.
type roomMapFile struct {
	file *worldfile.File
	room *worldfile.Room
	// tilesets is parallel to file.Tilesets: every tileset of the world, so
	// that tile ids (First) are the same in every room of the world.
	tilesets []asset.DepRef[Tileset]
	images   map[string]asset.DepRef[render.Sprite]
	shaders  map[string]asset.DepRef[render.Shader]
}

// decodeRoom decodes the room ctx.Key.Sub of the world document data, the
// document itself through docs (decoded once while its bytes stay the same).
func decodeRoom(ctx *asset.DecodeContext, docs *worldDocs, data []byte) (roomMapFile, error) {
	if ctx.Key.Sub == "" {
		return roomMapFile{}, errors.New(`a world document is not a map: name a room, like "forest.world.json#start"`)
	}
	f, err := docs.decode(ctx.Key.Path, data)
	if err != nil {
		return roomMapFile{}, err
	}
	r, err := f.Room(ctx.Key.Sub)
	if err != nil {
		return roomMapFile{}, err
	}
	dec := roomMapFile{
		file: f, room: r, tilesets: make([]asset.DepRef[Tileset], len(f.Tilesets)),
		images: map[string]asset.DepRef[render.Sprite]{}, shaders: map[string]asset.DepRef[render.Shader]{},
	}
	for i, ts := range f.Tilesets {
		dec.tilesets[i] = asset.OptionalDep[Tileset](ctx, worldfile.DepPath(ctx.Key.Path, ts.Source))
	}
	for _, l := range f.MapLayers() {
		if img := r.ImageOf(l); l.Kind == worldfile.KindImage && img != "" {
			if _, ok := dec.images[img]; !ok {
				dec.images[img] = asset.OptionalDep[render.Sprite](ctx, worldfile.DepPath(ctx.Key.Path, img))
			}
		}
		if l.Shader != "" {
			if _, ok := dec.shaders[l.Shader]; !ok {
				dec.shaders[l.Shader] = asset.OptionalDep[render.Shader](ctx, worldfile.DepPath(ctx.Key.Path, l.Shader))
			}
		}
	}
	return dec, nil
}

func (l mapLoader) finishRoom(ctx *asset.FinishContext, dec roomMapFile) (Map, error) {
	f, r := dec.file, dec.room
	sets := make([]specTileset, len(f.Tilesets))
	next := uint32(1)
	for i, ts := range f.Tilesets {
		h := TilesetHandle{Ref: asset.Resolve(ctx, dec.tilesets[i]).Ref()}
		if asset.DepErr(ctx, dec.tilesets[i]) != nil {
			// A tileset that failed to load (its own error is the report)
			// stands in with placeholder tiles for the ids the world uses.
			tiles := placeholderTiles(usedTiles(f, ts.ID))
			sets[i] = specTileset{first: next, name: ts.ID, handle: h, tiles: tiles}
			next += uint32(len(tiles))
			continue
		}
		built := l.tilesets.Get(h)
		sets[i] = specTileset{first: next, name: ts.ID, handle: h, tiles: built.Tiles, gridScale: built.GridScale}
		next += uint32(len(built.Tiles))
	}

	var errs []error
	world := f.MapLayers()
	layers := make([]Layer, len(world))
	for i, src := range world {
		p := fmt.Sprintf("rooms[%s].layers[%s]", r.ID, src.ID)
		ml, err := l.roomLayer(ctx, dec, sets, src, p)
		if err != nil {
			errs = append(errs, err)
		}
		layers[i] = ml
	}
	if err := errors.Join(errs...); err != nil {
		return Map{}, err
	}
	return buildMap(mapSpec{
		tileW: f.TileSize.X, tileH: f.TileSize.Y,
		tilesets: sets,
		layers:   layers,
		bounds:   gfx.Rect{Max: gfx.Vec2{X: float32(r.Size.X), Y: float32(r.Size.Y)}},

		digest: f.Digest(),

		placeholderSize: l.sprites.Get(gfx.SpriteHandle{}).Size,
	})
}

// roomLayer converts one tile or image layer of the world with the room's
// content of it. p is the content's JSON path, for errors.
func (l mapLoader) roomLayer(ctx *asset.FinishContext, dec roomMapFile, sets []specTileset, src *worldfile.Layer, p string) (Layer, error) {
	tint, _ := worldfile.ParseColor(src.Tint) // checked by worldfile
	par := src.ParallaxOr1()
	out := Layer{
		Name:     src.ID,
		Offset:   gfx.Vec2{X: float32(src.Offset.X), Y: float32(src.Offset.Y)},
		Opacity:  float32(src.OpacityOr1()),
		Tint:     gfx.RGBA(tint.R, tint.G, tint.B, tint.A),
		Parallax: gfx.Vec2{X: float32(par.X), Y: float32(par.Y)},
		// The world layer's visible hides its whole band when the world
		// installs (worldmap.Install), so that game code can show it again.
		Visible:  true,
		Params:   src.ShaderParams,
		DataOnly: src.DataOnly,
		Chunked:  src.IsChunked(),
	}
	if src.Shader != "" && asset.DepErr(ctx, dec.shaders[src.Shader]) == nil { // a missing shader draws the layer plain
		out.Shader = gfx.ShaderHandle{Ref: asset.Resolve(ctx, dec.shaders[src.Shader]).Ref()}
	}
	content := dec.room.Layers[src.ID]
	switch src.Kind {
	case worldfile.KindImage:
		out.Kind = Image
		out.Scroll = gfx.Vec2{X: float32(src.Scroll.X), Y: float32(src.Scroll.Y)}
		out.RepeatX, out.RepeatY = src.RepeatX || out.Scroll.X != 0, src.RepeatY || out.Scroll.Y != 0
		if img := dec.room.ImageOf(src); img != "" && asset.DepErr(ctx, dec.images[img]) == nil { // a missing image draws nothing
			h := gfx.SpriteHandle{Ref: asset.Resolve(ctx, dec.images[img]).Ref()}
			out.Image, out.ImageSize = h, l.sprites.Get(h).Size
		}
		return out, nil
	default: // worldfile.KindTiles; MapLayers has only tiles and images
		out.Kind = Tiles
		out.Origin = image.Pt(content.CellOrigin.X, content.CellOrigin.Y)
		out.W, out.H = content.Width, content.Height
		cells, err := roomCells(content.Tiles, src, dec.file, sets, p)
		out.Cells = cells
		return out, err
	}
}

// roomCells converts a room's tile entries (local tile ids of the layer's
// tilesets) into cells with map-wide ids.
func roomCells(tiles []worldfile.Tile, layer *worldfile.Layer, f *worldfile.File, sets []specTileset, p string) ([]Cell, error) {
	cells := make([]Cell, len(tiles))
	var errs []error
	bad := 0
	for j, t := range tiles {
		if t.Empty {
			continue
		}
		i, _ := f.TilesetIndex(layer.TilesetOf(t)) // checked by worldfile
		ts := sets[i]
		if t.ID >= len(ts.tiles) || !ts.tiles[t.ID].isTile() {
			bad++
			if bad <= maxBadCells {
				errs = append(errs, fmt.Errorf("%s.tiles[%d]: tile %d is not a tile of tileset %q", p, j, t.ID, ts.name))
			}
			continue
		}
		cells[j] = MakeCell(ts.first+uint32(t.ID), roomFlip(t.Flip))
	}
	if bad > maxBadCells {
		errs = append(errs, fmt.Errorf("%s.tiles: %d more cells with bad tiles", p, bad-maxBadCells))
	}
	return cells, errors.Join(errs...)
}

func roomFlip(f worldfile.Flip) Flip {
	var out Flip
	if f&worldfile.FlipHorizontal != 0 {
		out |= FlipH
	}
	if f&worldfile.FlipVertical != 0 {
		out |= FlipV
	}
	if f&worldfile.FlipDiagonal != 0 {
		out |= FlipD
	}
	return out
}

// usedTiles returns how many placeholder tiles stand in for the tileset id
// when it failed to load: one more than the highest tile id any cell of any
// room uses from it, so that the tile numbering of every room of the world is
// the same. It reads every room of the world, which only a failed tileset
// costs. A room that does not decode counts nothing (its own load reports
// it).
func usedTiles(f *worldfile.File, id string) int {
	n := 0
	for _, ref := range f.Rooms {
		r, err := f.Room(ref.ID)
		if err != nil {
			continue
		}
		for _, l := range f.MapLayers() {
			if l.Kind != worldfile.KindTiles || !slices.Contains(l.Tilesets, id) {
				continue
			}
			for _, t := range r.Layers[l.ID].Tiles {
				if !t.Empty && l.TilesetOf(t) == id {
					n = max(n, t.ID+1)
				}
			}
		}
	}
	return n
}
