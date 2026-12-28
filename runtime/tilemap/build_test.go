package tilemap

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// TestBuildMapNeutral builds a Map from a hand-written spec and draws it through the extract's cell pipeline.
func TestBuildMapNeutral(t *testing.T) {
	e := newXEnv(t, nil)
	th, err := LoadTilesetSync(e.srv.Global(), "t.tsj")
	if err != nil {
		t.Fatal(err)
	}
	ts := TilesetStoreOf(e.srv).Get(th)
	m, err := buildMap(mapSpec{
		tileW: 8, tileH: 8,
		tilesets: []specTileset{{first: 1, name: "t", handle: th, tiles: ts.Tiles}},
		layers: []Layer{{
			Kind: Tiles, Name: "l", Opacity: 1, Parallax: gfx.Vec2{X: 1, Y: 1}, Visible: true,
			W: 3, H: 1, Cells: []Cell{MakeCell(2, 0), 0, MakeCell(3, FlipH)},
		}},
		bounds: gfx.Rect{Max: gfx.Vec2{X: 24, Y: 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Bounds() != (gfx.Rect{Max: gfx.Vec2{X: 24, Y: 8}}) || m.Tilesets[0].First != 1 {
		t.Fatalf("map = %+v", m)
	}
	if tile, ok := m.Tile(3); !ok || tile.Sprite != e.sprite(2) {
		t.Errorf("Tile(3) = %+v", tile)
	}

	e.queue.Reset()
	e.ex.pushCells(&m, &m.Layers[0], &TileLayer{}, placement{}, 0, 3, 0, 1)
	items := e.items()
	if len(items) != 2 || items[0].Sprite != e.sprite(1) || items[1].Sprite != e.sprite(2) || !items[1].FlipX || items[0].FlipX {
		t.Fatalf("items = %+v", items)
	}
}

func TestBuildMapErrors(t *testing.T) {
	e := newXEnv(t, nil)
	th, err := LoadTilesetSync(e.srv.Global(), "t.tsj")
	if err != nil {
		t.Fatal(err)
	}
	tiles := TilesetStoreOf(e.srv).Get(th).Tiles
	layer := Layer{Kind: Tiles, Name: "l", W: 2, H: 1, Cells: []Cell{MakeCell(1, 0), MakeCell(9, 0)}}
	_, err = buildMap(mapSpec{tileW: 8, tileH: 8, tilesets: []specTileset{{first: 1, tiles: tiles}}, layers: []Layer{layer}})
	mustContain(t, err, `layer "l": cell (1,0): tile 9 is not a tile of any tileset`)
	_, err = buildMap(mapSpec{tileW: 8, tileH: 8, tilesets: []specTileset{{first: 1, name: "a", tiles: tiles}, {first: 3, name: "b", tiles: tiles}}})
	mustContain(t, err, `tileset "a" (first tile 1) overlaps tileset "b" (first tile 3)`)
}

// TestPlaceholderTiles builds a Map whose second tileset is made of
// placeholder tiles: they are tiles of the map, draw the sprite placeholder
// at one cell's size, and have no collision.
func TestPlaceholderTiles(t *testing.T) {
	e := newXEnv(t, nil)
	th, err := LoadTilesetSync(e.srv.Global(), "t.tsj")
	if err != nil {
		t.Fatal(err)
	}
	real := TilesetStoreOf(e.srv).Get(th).Tiles // four tiles, 8x8
	ph := render.SpriteStoreOf(e.srv).Get(gfx.SpriteHandle{}).Size
	m, err := buildMap(mapSpec{
		tileW: 8, tileH: 8, placeholderSize: ph,
		tilesets: []specTileset{
			{first: 1, name: "t", handle: th, tiles: real},
			{first: 5, name: "gone", tiles: placeholderTiles(3)},
		},
		layers: []Layer{{
			Kind: Tiles, Name: "l", Opacity: 1, Parallax: gfx.Vec2{X: 1, Y: 1}, Visible: true,
			W: 3, H: 1, Cells: []Cell{MakeCell(2, 0), MakeCell(5, 0), MakeCell(7, FlipH)},
		}},
		bounds: gfx.Rect{Max: gfx.Vec2{X: 24, Y: 8}},
	})
	if err != nil {
		t.Fatalf("placeholder cells are no bad cells: %v", err)
	}
	tile, ok := m.Tile(7)
	if !ok || !tile.Placeholder || !tile.Sprite.IsZero() || len(tile.Shapes) != 0 {
		t.Fatalf("Tile(7) = %+v, %v", tile, ok)
	}
	if _, ok := m.Tile(8); ok {
		t.Error("an id past the placeholders is a tile")
	}
	if got := tile.Size.X * tile.Scale.X; got != 8 || tile.Size.Y*tile.Scale.Y != 8 {
		t.Errorf("placeholder fills %vx%v px, want one 8x8 cell", got, tile.Size.Y*tile.Scale.Y)
	}

	e.queue.Reset()
	e.ex.pushCells(&m, &m.Layers[0], &TileLayer{}, placement{}, 0, 3, 0, 1)
	items := e.items()
	if len(items) != 3 || items[0].Sprite != e.sprite(1) || !items[1].Sprite.IsZero() || !items[2].Sprite.IsZero() || !items[2].FlipX {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Scale != tile.Scale {
		t.Errorf("item scale %v, want the tile's %v", items[1].Scale, tile.Scale)
	}
	if testing.CoverMode() == "" && !raceEnabled { // instrumentation allocates
		if n := testing.AllocsPerRun(50, func() {
			e.queue.Reset()
			e.ex.pushCells(&m, &m.Layers[0], &TileLayer{}, placement{}, 0, 3, 0, 1)
		}); n != 0 {
			t.Errorf("pushCells with placeholder tiles allocates %v", n)
		}
	}

	if g := NewCollisionGrid(&m); strings.Contains(gridString(g), "#") {
		t.Errorf("placeholder tiles collide:\n%s", gridString(g))
	}
}
