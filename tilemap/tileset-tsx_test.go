package tilemap

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/render"
)

// TestMapWithTSXTilesets loads a map whose external tilesets are Tiled XML
// (*.tsx): a single-image tileset, cut by the render atlas loader, and an
// image collection.
func TestMapWithTSXTilesets(t *testing.T) {
	srv := newServer(t, fstest.MapFS{
		"tiles/t.tsx": textFile(`<?xml version="1.0" encoding="UTF-8"?>
<tileset version="1.10" name="t" tilewidth="8" tileheight="8" tilecount="4" columns="2">
 <image source="t.png" width="16" height="16"/>
 <tile id="3" type="wall"><objectgroup><object id="1" x="0" y="0" width="8" height="8"/></objectgroup></tile>
</tileset>`),
		"tiles/t.png": pngFile(t, 16, 16),
		"tiles/c.tsx": textFile(`<tileset name="c" tilewidth="16" tileheight="16" tilecount="1" columns="0">
 <tile id="0"><image source="rock.png" width="16" height="16"/></tile>
</tileset>`),
		"tiles/rock.png": pngFile(t, 16, 16),
		"m.tmj": textFile(`{"orientation":"orthogonal","width":2,"height":1,"tilewidth":8,"tileheight":8,
			"tilesets":[{"firstgid":1,"source":"tiles/t.tsx"},{"firstgid":5,"source":"tiles/c.tsx"}],
			"layers":[{"type":"tilelayer","name":"l","width":2,"height":1,"data":[4,5],"opacity":1,"visible":true}]}`),
	})
	h, err := LoadMapSync(srv.Global(), "m.tmj")
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	sprites := render.SpriteStoreOf(srv)
	wall, ok := m.Tile(m.Layers[0].Cells[0].Tile())
	if !ok || wall.Class != "wall" || len(wall.Shapes) != 1 || sprites.Key(wall.Sprite).Sub != "3" {
		t.Errorf("wall = %+v", wall)
	}
	rock, ok := m.Tile(m.Layers[0].Cells[1].Tile())
	if !ok || sprites.Key(rock.Sprite).Path != "tiles/rock.png" {
		t.Errorf("rock = %+v", rock)
	}
}
