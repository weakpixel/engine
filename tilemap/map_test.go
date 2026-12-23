package tilemap

import (
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }

// TestMapLayersAndTiles loads a room with an image layer, tile layers and
// two tilesets.
func TestMapLayersAndTiles(t *testing.T) {
	srv := newServer(t, testassets.Lib())
	h, err := LoadMapSync(srv.Global(), testassets.World+"#level-1")
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	if m.TileW != 16 || m.TileH != 16 || m.Bounds() != (gfx.Rect{Max: gfx.Vec2{X: 96, Y: 64}}) {
		t.Fatalf("map = %+v", m)
	}
	var names []string
	for _, l := range m.Layers {
		names = append(names, l.Name)
	}
	if want := testassets.WorldLayers[:5]; !slices.Equal(names, want) {
		t.Fatalf("layers = %v, want %v", names, want)
	}

	img := m.Layers[0]
	if img.Kind != Image || img.Image.IsZero() || img.ImageSize != (gfx.Vec2{X: 128, Y: 64}) || img.Offset != (gfx.Vec2{X: -16}) {
		t.Errorf("image layer = %+v", img)
	}
	if !render.SpriteStoreOf(srv).Ready(img.Image) {
		t.Error("the invisible image layer's image did not load")
	}
	if ct, ok := m.LayerByName("collider-tiles"); !ok || !near(ct.Opacity, 0.2) {
		t.Errorf("collider-tiles = %+v", ct)
	}

	// Tiles 1-8 are temple, 9-11 colliders.
	wall, ok := m.Tile(9)
	if !ok || wall.Class != "wall" || len(wall.Shapes) != 1 || wall.Shapes[0].W != 16 || wall.Shapes[0].H != 16 {
		t.Fatalf("Tile(9) = %+v", wall)
	}
	if st, ok := wall.Props.Bool("static"); !ok || !st {
		t.Error("static")
	}
	if _, ok := m.Tile(0); ok {
		t.Error("Tile(0)")
	}
	if _, ok := m.Tile(12); ok {
		t.Error("Tile(12) is past the last tileset")
	}
	if t3, _ := m.Tile(3); t3.Sprite != TilesetStoreOf(srv).Get(m.Tilesets[0].Tileset).Tiles[2].Sprite {
		t.Error("tile 3 is not local tile 2 of temple")
	}

	main, _ := m.LayerByName("main")
	nonEmpty := 0
	for cy := range main.H {
		for cx := range main.W {
			id, _, ok := m.Cell(main, cx, cy)
			if !ok {
				t.Fatalf("Cell(%d,%d) not ok", cx, cy)
			}
			if id != 0 {
				nonEmpty++
			}
		}
	}
	if nonEmpty != testassets.Level1MainTiles {
		t.Errorf("main has %d tiles, want %d", nonEmpty, testassets.Level1MainTiles)
	}
	if _, _, ok := m.Cell(main, main.W, 0); ok {
		t.Error("Cell outside the grid is ok")
	}
	if _, _, ok := m.Cell(&Layer{Kind: Image}, 0, 0); ok {
		t.Error("Cell of an image layer is ok")
	}
}

// Cells left of and above the room's corner have negative coordinates.
func TestMapCells(t *testing.T) {
	files := tilesetFiles(t)
	files[mWorld] = textFile(oneRoom(2, 2, 8, []string{"t.tsj"}, tilesLayer("l", "t", ""),
		`"l":{"cellOrigin":{"x":-4,"y":-2},"width":3,"height":2,"tiles":[0,1,{"id":2,"flip":["horizontal"]}, null,3,null]}`))
	srv := newServer(t, files)
	h, err := LoadMapSync(srv.Global(), mRoom)
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	l := &m.Layers[0]
	for _, tc := range []struct {
		cx, cy int
		id     uint32
		flip   Flip
		ok     bool
	}{
		{-4, -2, 1, 0, true}, {-2, -2, 3, FlipH, true}, {-3, -1, 4, 0, true},
		{-4, -1, 0, 0, true}, {-1, -2, 0, 0, false}, {-5, -2, 0, 0, false}, {-4, 0, 0, 0, false},
	} {
		id, flip, ok := m.Cell(l, tc.cx, tc.cy)
		if id != tc.id || flip != tc.flip || ok != tc.ok {
			t.Errorf("Cell(%d,%d) = %d %b %v, want %d %b %v", tc.cx, tc.cy, id, flip, ok, tc.id, tc.flip, tc.ok)
		}
	}
	// Pixels floor to cells: (-25,-9) is in cell (-4,-2), (-17,-1) in (-3,-1).
	if id, _, _ := m.CellAt(l, gfx.Vec2{X: -25, Y: -9}); id != 1 {
		t.Errorf("CellAt(-25,-9) = %d, want 1", id)
	}
	if id, _, _ := m.CellAt(l, gfx.Vec2{X: -17, Y: -1}); id != 4 {
		t.Errorf("CellAt(-17,-1) = %d, want 4", id)
	}
}

func TestMapsShareTilesets(t *testing.T) {
	srv := newServer(t, testassets.Lib())
	sc := srv.NewScope("rooms")
	h1 := LoadMap(sc, testassets.World+"#level-1")
	h2 := LoadMap(sc, testassets.World+"#level-2")
	for !sc.Done() {
		srv.Update()
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	maps := MapStoreOf(srv)
	m1, m2 := maps.Get(h1), maps.Get(h2)
	for i := range 2 {
		if m1.Tilesets[i].Tileset != m2.Tilesets[i].Tileset || m1.Tilesets[i].Tileset.IsZero() {
			t.Errorf("tileset %d: %v vs %v", i, m1.Tilesets[i].Tileset, m2.Tilesets[i].Tileset)
		}
	}
	if n := TilesetStoreOf(srv).Generic().Len(); n != 2 {
		t.Errorf("%d tilesets loaded, want 2", n)
	}
	if n := render.AtlasStoreOf(srv).Generic().Len(); n != 2 {
		t.Errorf("%d atlases loaded, want 2", n)
	}
	if n := asset.StoreOf[render.Texture](srv).Len(); n != 3 {
		t.Errorf("%d textures loaded, want 3 (two tilesets, one background)", n)
	}
}

func TestGridRenderSizeAndOverhang(t *testing.T) {
	srv := newServer(t, fstest.MapFS{
		mWorld: textFile(oneRoom(1, 1, 16, []string{"big.tsj", "tall.tsj"},
			tilesLayer("t", "tall", ""), roomTiles("t", 1, 1, "0"))),
		"big.tsj":  textFile(`{"image":"b.png","tilewidth":32,"tileheight":32,"columns":1,"tilecount":1,"tilerendersize":"grid"}`),
		"b.png":    pngFile(t, 32, 32),
		"tall.tsj": textFile(`{"image":"c.png","tilewidth":16,"tileheight":48,"columns":1,"tilecount":1,"tileoffset":{"x":0,"y":-4}}`),
		"c.png":    pngFile(t, 16, 48),
	})
	h, err := LoadMapSync(srv.Global(), mRoom)
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	if big, _ := m.Tile(1); big.Scale != (gfx.Vec2{X: 0.5, Y: 0.5}) {
		t.Errorf("grid scale = %v", big.Scale)
	}
	if tall, _ := m.Tile(2); tall.Scale != (gfx.Vec2{X: 1, Y: 1}) || tall.Offset != (gfx.Vec2{Y: -4}) {
		t.Errorf("tall = %+v", tall)
	}
	if m.overhang != 48-16+4 {
		t.Errorf("overhang = %v, want 36", m.overhang)
	}
}
