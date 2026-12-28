package tilemap

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

// spawned returns the TileLayer and Transform of each entity.
func spawned(t *testing.T, w *ecs.World, es []ecs.Entity) ([]TileLayer, []gfx.Transform) {
	t.Helper()
	var tls []TileLayer
	var trs []gfx.Transform
	for _, e := range es {
		tls = append(tls, *ecs.GetComp[TileLayer](w, e))
		trs = append(trs, *ecs.GetComp[gfx.Transform](w, e))
	}
	return tls, trs
}

func TestSpawn(t *testing.T) {
	srv := newServer(t, testassets.Lib())
	h, err := LoadMapSync(srv.Global(), testassets.World+"#level-1")
	if err != nil {
		t.Fatal(err)
	}
	maps := MapStoreOf(srv)
	m := maps.Get(h)
	w := ecs.NewWorld()
	pos := gfx.Vec2{X: 10, Y: 20}
	es, err := Spawn(w, maps, h, SpawnOptions{Pos: pos, BaseLayer: 3})
	if err != nil {
		t.Fatal(err)
	}
	tls, trs := spawned(t, w, es)
	names := []string{"bg", "main", "entities", "front", "collider-tiles"}
	if len(tls) != len(names) {
		t.Fatalf("%d layers spawned, want %d", len(tls), len(names))
	}
	for i, tl := range tls {
		l := &m.Layers[tl.Index]
		if l.Name != names[i] || tl.Layer != 3+int16(i) || tl.Map != h {
			t.Errorf("entity %d: layer %q render layer %d", i, l.Name, tl.Layer)
		}
		if trs[i].Pos != pos || trs[i].Prev.Set {
			t.Errorf("entity %d: transform %+v", i, trs[i])
		}
	}
	// collider-tiles has opacity 0.2: white with alpha 51.
	if tls[4].Tint != gfx.RGBA(255, 255, 255, 51) || tls[1].Tint != 0 {
		t.Errorf("tints %#x %#x", uint32(tls[4].Tint), uint32(tls[1].Tint))
	}

	// LayerFor skips and renumbers.
	w = ecs.NewWorld()
	es, err = Spawn(w, maps, h, SpawnOptions{LayerFor: func(_ *Map, l *Layer, i int) (int16, bool) {
		if l.Name == "collider-tiles" {
			return 0, false
		}
		return int16(100 - i), true
	}})
	if err != nil {
		t.Fatal(err)
	}
	tls, _ = spawned(t, w, es)
	if len(tls) != 4 || tls[0].Layer != 100 || tls[3].Layer != 97 {
		t.Errorf("LayerFor: %+v", tls)
	}
}

func TestSpawnNotReady(t *testing.T) {
	srv := newServer(t, fstest.MapFS{"bad.world.json": textFile(`{`)})
	maps := MapStoreOf(srv)
	w := ecs.NewWorld()
	if _, err := Spawn(w, maps, MapHandle{}, SpawnOptions{}); err == nil {
		t.Error("zero handle spawned")
	}
	h := LoadMap(srv.Global(), "bad.world.json#r")
	_, err := Spawn(w, maps, h, SpawnOptions{})
	mustContain(t, err, `tilemap: map "bad.world.json#r" is not ready (queued)`)
	LoadMapSync(srv.Global(), "bad.world.json#r")
	_, err = Spawn(w, maps, h, SpawnOptions{})
	mustContain(t, err, "tilemap: map bad.world.json#r failed", "unexpected EOF")
	n := 0
	for range ecs.NewView1[TileLayer](w).Each() {
		n++
	}
	if n != 0 {
		t.Errorf("%d layers created", n)
	}
}
