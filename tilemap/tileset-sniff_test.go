package tilemap

import (
	"testing"
	"testing/fstest"
)

// TestTilesetByContent loads a Tiled tileset saved as a plain *.json: both
// tilemap.LoadTileset and a map whose tileset source has that name read it
// like a *.tsj.
func TestTilesetByContent(t *testing.T) {
	srv := newServer(t, fstest.MapFS{
		"tiles/t.json": textFile(`{"type":"tileset","name":"t","tilewidth":8,"tileheight":8,"tilecount":4,"columns":2,
			"image":"t.png","imagewidth":16,"imageheight":16}`),
		"tiles/t.png": pngFile(t, 16, 16),
		"m.tmj": textFile(`{"orientation":"orthogonal","width":1,"height":1,"tilewidth":8,"tileheight":8,
			"tilesets":[{"firstgid":1,"source":"tiles/t.json"}],
			"layers":[{"type":"tilelayer","name":"l","width":1,"height":1,"data":[2],"opacity":1,"visible":true}]}`),
	})
	h, err := LoadTilesetSync(srv.Global(), "tiles/t.json")
	if err != nil {
		t.Fatal(err)
	}
	if ts := TilesetStoreOf(srv).Get(h); len(ts.Tiles) != 4 {
		t.Errorf("tiles = %d, want 4", len(ts.Tiles))
	}
	mh, err := LoadMapSync(srv.Global(), "m.tmj")
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(mh)
	if _, ok := m.Tile(m.Layers[0].Cells[0].Tile()); !ok {
		t.Error("the map's tile of tiles/t.json is missing")
	}
}
