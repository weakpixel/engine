package tilemap

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

func TestWorld(t *testing.T) {
	srv := newServer(t, testassets.Lib())
	h, err := LoadTiledWorldSync(srv.Global(), "world-1/world-1.world")
	if err != nil {
		t.Fatal(err)
	}
	w := TiledWorldStoreOf(srv).Get(h)
	if len(w.Maps) != 2 || w.Maps[0].Pos != (gfx.Vec2{X: -96, Y: 0}) || w.Maps[1].Pos != (gfx.Vec2{}) {
		t.Fatalf("world = %+v", w)
	}
	maps := MapStoreOf(srv)
	for i, name := range []string{"world-1/level-1.tmj", "world-1/level-2.tmj"} {
		if !maps.Ready(w.Maps[i].Map) || maps.Key(w.Maps[i].Map).Path != name {
			t.Errorf("map %d: %v ready=%v", i, maps.Key(w.Maps[i].Map), maps.Ready(w.Maps[i].Map))
		}
	}
}

func TestWorldMissingMap(t *testing.T) {
	files := testassets.Lib()
	delete(files, "world-1/level-2.tmj")
	srv := newServer(t, files)
	_, err := LoadTiledWorldSync(srv.Global(), "world-1/world-1.world")
	mustContain(t, err, "dependency", "world-1/level-2.tmj")
}

// TestWorldListsJSONMap loads a world whose map was imported under a plain
// .json name: the map loads like a .tmj.
func TestWorldListsJSONMap(t *testing.T) {
	files := testassets.Lib()
	files["world-1/level-1.json"] = files["world-1/level-1.tmj"]
	delete(files, "world-1/level-1.tmj")
	files["world-1/world-1.world"] = textFile(`{"maps":[{"fileName":"level-1.json","x":0,"y":0,"width":96,"height":64}]}`)
	srv := newServer(t, files)
	h, err := LoadTiledWorldSync(srv.Global(), "world-1/world-1.world")
	if err != nil {
		t.Fatal(err)
	}
	w := TiledWorldStoreOf(srv).Get(h)
	if len(w.Maps) != 1 || MapStoreOf(srv).Key(w.Maps[0].Map).Path != "world-1/level-1.json" {
		t.Fatalf("world = %+v", w)
	}
}
