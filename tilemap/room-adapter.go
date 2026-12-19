package tilemap

import (
	"errors"
	"fmt"
	"image"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file is the room adapter: it turns one room of a native world
// document (key "<file>.world.json#<room>") into the neutral mapSpec that
// buildMap consumes. Map.Layers[i] is the room's mapLayers[i], data-only
// layers included, so callers can pair them by index; Map.Tiled is nil.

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
		dec.tilesets[i] = asset.Dep[Tileset](ctx, worldfile.DepPath(ctx.Key.Path, ts.Source))
	}
	for _, l := range r.MapLayers {
		if l.Kind == worldfile.KindImage && l.Image != "" {
			if _, ok := dec.images[l.Image]; !ok {
				dec.images[l.Image] = asset.Dep[render.Sprite](ctx, worldfile.DepPath(ctx.Key.Path, l.Image))
			}
		}
		if l.Shader != "" {
			if _, ok := dec.shaders[l.Shader]; !ok {
				dec.shaders[l.Shader] = asset.Dep[render.Shader](ctx, worldfile.DepPath(ctx.Key.Path, l.Shader))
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
		built := l.tilesets.Get(h)
		sets[i] = specTileset{first: next, name: ts.ID, handle: h, tiles: built.Tiles, gridScale: built.GridScale}
		next += uint32(len(built.Tiles))
	}

	var errs []error
	layers := make([]Layer, len(r.MapLayers))
	for i := range r.MapLayers {
		src := &r.MapLayers[i]
		p := fmt.Sprintf("rooms[%s].mapLayers[%s]", r.ID, src.ID)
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
		renderOrder: RightDown,
		tilesets:    sets,
		layers:      layers,
		bounds:      gfx.Rect{Max: gfx.Vec2{X: float32(r.Size.X), Y: float32(r.Size.Y)}},
	})
}

// roomLayer converts one map layer. p is its JSON path, for errors.
func (l mapLoader) roomLayer(ctx *asset.FinishContext, dec roomMapFile, sets []specTileset, src *worldfile.MapLayer, p string) (Layer, error) {
	tint, _ := worldfile.ParseColor(src.Tint) // checked by worldfile
	par := src.ParallaxOr1()
	out := Layer{
		Name:     src.ID,
		Offset:   gfx.Vec2{X: float32(src.Offset.X), Y: float32(src.Offset.Y)},
		Opacity:  float32(src.OpacityOr1()),
		Tint:     gfx.RGBA(tint.R, tint.G, tint.B, tint.A),
		Parallax: gfx.Vec2{X: float32(par.X), Y: float32(par.Y)},
		Visible:  src.IsVisible(),
		Params:   src.ShaderParams,
		DataOnly: src.Layer == "",
	}
	if src.Shader != "" {
		out.Shader = gfx.ShaderHandle{Ref: asset.Resolve(ctx, dec.shaders[src.Shader]).Ref()}
	}
	switch src.Kind {
	case worldfile.KindImage:
		out.Kind = Image
		out.RepeatX, out.RepeatY = src.RepeatX, src.RepeatY
		if src.Image != "" {
			h := gfx.SpriteHandle{Ref: asset.Resolve(ctx, dec.images[src.Image]).Ref()}
			out.Image, out.ImageSize = h, l.sprites.Get(h).Size
		}
		return out, nil
	default: // worldfile.KindTiles; Decode rejected other kinds
		out.Kind = Tiles
		out.Origin = image.Pt(src.CellOrigin.X, src.CellOrigin.Y)
		out.W, out.H = src.Width, src.Height
		i, _ := dec.file.TilesetIndex(src.Tileset)
		cells, err := roomCells(src.Tiles, sets[i], p)
		out.Cells = cells
		return out, err
	}
}

// roomCells converts a room's tile entries (local tile ids of one tileset)
// into cells with map-wide ids.
func roomCells(tiles []worldfile.Tile, ts specTileset, p string) ([]Cell, error) {
	cells := make([]Cell, len(tiles))
	var errs []error
	bad := 0
	for j, t := range tiles {
		if t.Empty {
			continue
		}
		if t.ID >= len(ts.tiles) || ts.tiles[t.ID].Sprite.IsZero() {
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
