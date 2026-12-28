package tilemap

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

const testKage = `//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src) * color
}
`

// shaderEnv is an env whose plainMap layer "l" carries a shader and params,
// which Spawn copies.
func shaderEnv(t *testing.T) *xenv {
	t.Helper()
	props := `,"shader":"fx/w.kage","shaderParams":[2,3,0,0]`
	e := newXEnv(t, map[string]string{mWorld: plainMap(props), "fx/w.kage": testKage})
	return e
}

func TestSpawnCopiesLayerShader(t *testing.T) {
	e := shaderEnv(t)
	es := e.spawnTiles(mRoom, SpawnOptions{})
	h, _ := LoadMapSync(e.srv.Global(), mRoom)
	m := MapStoreOf(e.srv).Get(h)
	tls, _ := spawned(t, e.w, es)
	if tls[0].Shader.IsZero() || tls[0].Shader != m.Layers[0].Shader || tls[0].Params != ([4]float32{2, 3}) {
		t.Fatalf("TileLayer = %+v, want the layer's shader and params", tls[0])
	}
}

func TestUnchunkedTileItemsCarryShader(t *testing.T) {
	e := shaderEnv(t)
	e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	items := e.items()
	if len(items) == 0 {
		t.Fatal("no items")
	}
	for i, it := range items {
		if it.Shader.IsZero() || it.Params != ([4]float32{2, 3}) {
			t.Errorf("item %d shader %v params %v", i, it.Shader, it.Params)
		}
	}
}

func TestChunkedItemsCarryShader(t *testing.T) {
	e := shaderEnv(t)
	e.spawn(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 16, Y: 12})
	e.run(150 * time.Millisecond)
	items := e.items()
	if len(items) != 2 || items[0].Kind != render.KindCanvas {
		t.Fatalf("got %+v, want the chunk and then the animated tile", items)
	}
	for i, it := range items {
		if it.Shader.IsZero() || it.Params != ([4]float32{2, 3}) {
			t.Errorf("item %d (%v) shader %v params %v", i, it.Kind, it.Shader, it.Params)
		}
	}
}

// TestPlainLayersDropShader: chunks, tiles and animated tiles lose the layer's
// shader while the layers draw plain, and have it again afterwards.
func TestPlainLayersDropShader(t *testing.T) {
	e := shaderEnv(t)
	layers := &render.LayerConfig{}
	ecs.SetResource(e.w, layers)
	e.ex.Init(&system.Context{World: e.w})
	tls := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 16, Y: 12})
	e.run(150 * time.Millisecond)
	for _, chunked := range []bool{true, false} {
		tileLayerOf(e, tls[0]).Chunked = chunked
		for _, plain := range []bool{true, false} {
			layers.SetPlain(plain)
			e.run(0)
			if len(e.items()) == 0 {
				t.Fatal("no items")
			}
			for i, it := range e.items() {
				if it.Shader.IsZero() != plain {
					t.Errorf("chunked %v, plain %v: item %d has shader %v", chunked, plain, i, it.Shader)
				}
			}
		}
	}
}

func TestRuntimeShaderChange(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap(""), "fx/w.kage": testKage})
	es := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	for _, it := range e.items() {
		if !it.Shader.IsZero() || it.Params != ([4]float32{}) {
			t.Fatalf("layer without shader queued %+v", it)
		}
	}
	tl := tileLayerOf(e, es[0])
	tl.Shader, tl.Params = shaderHandle(t, e), [4]float32{1}
	e.run(0)
	for _, it := range e.items() {
		if it.Shader.IsZero() || it.Params[0] != 1 {
			t.Fatalf("after the field write the item is %+v", it)
		}
	}
}

func tileLayerOf(e *xenv, en ecs.Entity) *TileLayer { return ecs.GetComp[TileLayer](e.w, en) }

func shaderHandle(t *testing.T, e *xenv) gfx.ShaderHandle {
	t.Helper()
	h, err := render.LoadShaderSync(e.srv.Global(), "fx/w.kage")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// reloadMapShader replaces m.tmj and reloads it.
func reloadMapShader(e *xenv, files fstest.MapFS, props string) {
	files[mWorld] = textFile(plainMap(props))
	e.srv.Changed(mWorld)
	for range 10 {
		e.srv.Update()
	}
}

func TestLayerFollowsMapReload(t *testing.T) {
	const props = `,"shader":"fx/w.kage","shaderParams":[%s,0,0]`
	files := tilesetFiles(t)
	files["fx/w.kage"] = textFile(testKage)
	files[mWorld] = textFile(plainMap(fmt.Sprintf(props, "2,3")))
	e := newXEnvFS(t, files, image.Pt(16, 16), 1)
	es := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	tl := tileLayerOf(e, es[0])
	shader := tl.Shader

	// A new shaderParams reaches the spawned layer.
	reloadMapShader(e, files, fmt.Sprintf(props, "5,6"))
	e.run(0)
	if tl.Params != ([4]float32{5, 6}) || tl.Shader != shader {
		t.Fatalf("after reload: shader %v params %v, want %v and 5,6", tl.Shader, tl.Params, shader)
	}
	for _, it := range e.items() {
		if it.Params != ([4]float32{5, 6}) {
			t.Fatalf("item params %v, want 5,6", it.Params)
		}
	}

	// Params that game code wrote are kept; the shader (not written) follows.
	tl.Params = [4]float32{9}
	reloadMapShader(e, files, fmt.Sprintf(props, "7,8"))
	e.run(0)
	if tl.Params != ([4]float32{9}) {
		t.Fatalf("params = %v, want the game's 9", tl.Params)
	}

	// Removing the property from the map clears the shader of a layer that
	// still holds the map's.
	reloadMapShader(e, files, "")
	e.run(0)
	if !tl.Shader.IsZero() {
		t.Fatalf("shader = %v, want none", tl.Shader)
	}
}

func TestLayerChunkedFollowsMapReload(t *testing.T) {
	files := tilesetFiles(t)
	files[mWorld] = textFile(plainMap(""))
	e := newXEnvFS(t, files, image.Pt(16, 16), 1)
	es := e.spawn(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	tl := tileLayerOf(e, es[0])
	if !tl.Chunked {
		t.Fatal("a tile layer does not spawn chunked")
	}
	for _, want := range []bool{false, true} {
		reloadMapShader(e, files, fmt.Sprintf(`,"chunked":%v`, want))
		e.run(0)
		if tl.Chunked != want {
			t.Errorf("after a reload with chunked %v: %v", want, tl.Chunked)
		}
	}
	// What game code wrote stays.
	tl.Chunked = false
	reloadMapShader(e, files, "")
	e.run(0)
	if tl.Chunked {
		t.Error("a reload took back the game's Chunked")
	}
}

func TestLayerShaderFollowsShaderFileReload(t *testing.T) {
	files := tilesetFiles(t)
	files["fx/w.kage"] = textFile(testKage)
	files[mWorld] = textFile(plainMap(`,"shader":"fx/w.kage"`))
	e := newXEnvFS(t, files, image.Pt(16, 16), 1)
	es := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	tl := tileLayerOf(e, es[0])
	shader := tl.Shader
	h, _ := LoadMapSync(e.srv.Global(), mRoom)
	maps := MapStoreOf(e.srv).Generic()
	before := maps.Version(asset.HandleOf[Map](h.Ref))
	shaders := render.ShaderStoreOf(e.srv)
	old := shaders.Get(shader).Shader

	// Editing the .kage swaps the compiled shader under the same handle.
	files["fx/w.kage"] = textFile(strings.Replace(testKage, "* color", "* color * 1.0", 1))
	e.srv.Changed("fx/w.kage")
	for range 10 {
		e.srv.Update()
	}
	e.run(0)
	if tl.Shader != shader || shaders.Get(shader).Shader == old || shaders.Get(shader).Shader == nil {
		t.Fatal("the layer's shader was not swapped in place")
	}
	if after := maps.Version(asset.HandleOf[Map](h.Ref)); after == before {
		t.Errorf("map version %d not bumped by its shader's reload", after)
	}
}
