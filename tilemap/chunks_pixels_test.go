//go:build ebitentest

package tilemap

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

// patternFile is a w x h PNG whose every pixel differs from its neighbors,
// so a tile drawn from the wrong texel, place or orientation shows.
func patternFile(t testing.TB, w, h int) *fstest.MapFile {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 37), G: uint8(y * 23), B: uint8((x ^ y) * 11), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: buf.Bytes()}
}

// drawFrame runs the extract on a fresh env, sorts the queue and draws it.
// It returns the pixels and the number of canvas items drawn.
func drawFrame(t testing.TB, e *xenv, size image.Point) ([]byte, int) {
	t.Helper()
	e.warmUp()
	e.run(16 * time.Millisecond)
	st := render.StoresOf(e.srv)
	e.queue.Sort(nil, st.Sprites)
	canvases := 0
	for i := range e.queue.Len() {
		if e.queue.At(i).Kind == render.KindCanvas {
			canvases++
		}
	}
	r := render.NewRenderer(st)
	r.SetCanvases(e.canvases)
	dst := ebiten.NewImage(size.X, size.Y)
	r.Draw(dst, e.queue, e.cam, 1)
	pix := make([]byte, 4*size.X*size.Y)
	dst.ReadPixels(pix)
	return pix, canvases
}

// pixelDiff counts the pixels that differ and returns the first, -1 for none.
func pixelDiff(a, b []byte) (diff, first int) {
	first = -1
	for i := 0; i < len(a); i += 4 {
		if !bytes.Equal(a[i:i+4], b[i:i+4]) {
			if first < 0 {
				first = i / 4
			}
			diff++
		}
	}
	return diff, first
}

// TestChunkedMatchesTiles draws scenes tile by tile and chunked and
// compares every pixel: pre-rendering must not change the picture.
func TestChunkedMatchesTiles(t *testing.T) {
	lib := testassets.Lib()
	lib["temple/temple.png"] = patternFile(t, 64, 32)
	lib["temple/colliders.png"] = patternFile(t, 48, 16)
	small := tilesetFiles(t)
	small["t.png"] = patternFile(t, 16, 16)
	small["tall.png"] = patternFile(t, 8, 24)
	// The flips of plainMap and the tall tile (overhang 16 px) of the
	// second layer, which reaches into the chunk padding.
	small["flips.world.json"] = textFile(oneRoom(4, 3, 8, []string{"t.tsj", "tall.tsj"},
		tilesLayer("l", "t", "")+","+tilesLayer("tall", "tall", ""),
		roomTiles("l", 4, 3, plainRoomTiles)+","+roomTiles("tall", 4, 3, "null,null,null,null, null,null,null,null, null,0,null,0")))
	// A room at a position with an image layer under the same cells.
	small["w/forest.world.json"] = textFile(plainWorld())
	small["bg.png"] = patternFile(t, 16, 16)

	tests := []struct {
		name   string
		files  fstest.MapFS
		key    string
		screen image.Point
		zoom   float32
		look   gfx.Vec2
	}{
		{"level zoom 3", lib, testassets.World + "#level-2", image.Pt(160, 120), 3, gfx.Vec2{X: 30, Y: 28}},
		{"level sub-pixel camera", lib, testassets.World + "#level-2", image.Pt(96, 64), 2, gfx.Vec2{X: 30.25, Y: 20.5}},
		{"level 1 whole", lib, testassets.World + "#level-1", image.Pt(96, 64), 1, gfx.Vec2{X: 48, Y: 32}},
		{"flips and overhang", small, "flips.world.json#r", image.Pt(64, 64), 2, gfx.Vec2{X: 16, Y: 12}},
		{"native room", small, "w/forest.world.json#start", image.Pt(64, 64), 2, gfx.Vec2{X: 16, Y: 12}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := func(chunked bool) *xenv {
				e := newXEnvFS(t, tc.files, tc.screen, tc.zoom)
				e.spawnAs(tc.key, chunked)
				e.look(tc.look)
				return e
			}
			want, _ := drawFrame(t, env(false), tc.screen)
			got, canvases := drawFrame(t, env(true), tc.screen)
			if canvases == 0 {
				t.Fatal("the chunked frame drew no canvas")
			}
			if diff, first := pixelDiff(want, got); diff > 0 {
				x, y := first%tc.screen.X, first/tc.screen.X
				t.Fatalf("%d pixels differ; first at %d,%d: tiles %v, chunked %v",
					diff, x, y, want[4*first:4*first+4], got[4*first:4*first+4])
			}
		})
	}
}

// Kage shaders of tile layers: one that reads its own texel and the place on
// the screen, and one that uses the place inside its image.
const (
	texelKage = `//kage:unit pixels

package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src) * color
	return vec4(c.b, c.r, c.g, c.a) * (0.6 + 0.4*sin((dst.x-imageDstOrigin().x)*0.2))
}
`
	localKage = `//kage:unit pixels

package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	p := (src - imageSrc0Origin()) / imageSrc0Size()
	return imageSrc0At(src) * vec4(p.x, p.y, 1, 1)
}
`
)

// tileArt is a picture of 4x4 tiles of w x h pixels with a pattern, opaque
// or with soft edges.
func tileArt(t testing.TB, w, h int, soft bool) *fstest.MapFile {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4*w, 4*h))
	for y := range 4 * h {
		for x := range 4 * w {
			c := color.NRGBA{R: uint8(60 + 3*x), G: uint8(80 + 2*y), B: uint8((x ^ y) * 9), A: 255}
			if soft && (x%w < 2 || y%h < 2) {
				c.A = uint8(40 + (x*31+y*17)%180)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: buf.Bytes()}
}

// TestSpawnedLayerMatchesTiles draws a room of 48x40 cells as it spawns and
// with every layer tile by tile. Both must be the same picture, whether the
// layer keeps its chunks or its tiles rule them out (Layer.PerTile); only a
// shader that uses the place inside its image tells a chunk from a tile.
func TestSpawnedLayerMatchesTiles(t *testing.T) {
	const w, h = 48, 40
	screen := image.Pt(320, 180)
	sub := gfx.Vec2{X: 256.37, Y: 251.71}
	tests := []struct {
		name         string
		tileW, tileH int
		tileset      string // more fields of the tileset
		layer        string // more fields of the layer
		zoom         float32
		tiles        bool // draws tile by tile
		differs      bool
	}{
		{name: "plain", zoom: 1},
		{name: "tint and opacity", layer: `,"tint":"#80c0ff","opacity":0.5`, zoom: 1},
		{name: "parallax", layer: `,"parallax":{"x":0.5,"y":0.5}`, zoom: 1},
		{name: "tall", tileH: 32, zoom: 1},
		{name: "wide", tileW: 32, zoom: 1},
		{name: "tall and wide", tileW: 32, tileH: 32, zoom: 1, tiles: true},
		{name: "tall and translucent", tileH: 32, layer: `,"opacity":0.5`, zoom: 1, tiles: true},
		{name: "tall and animated", tileH: 32, tileset: `,"tiles":[{"id":3,"animation":[{"tileid":3,"duration":100},{"tileid":4,"duration":100}]}]`, zoom: 1, tiles: true},
		{name: "scaled", tileW: 32, tileH: 32, tileset: `,"tilerendersize":"grid"`, zoom: 2, tiles: true},
		{name: "shader", layer: `,"shader":"fx/texel.kage"`, zoom: 1},
		{name: "shader with opacity", layer: `,"shader":"fx/texel.kage","opacity":0.5`, zoom: 1},
		{name: "shader of the place in the image", layer: `,"shader":"fx/local.kage"`, zoom: 1, differs: true},
		{name: "the same without chunks", layer: `,"shader":"fx/local.kage","chunked":false`, zoom: 1, tiles: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tw, th := max(tc.tileW, 16), max(tc.tileH, 16)
			files := fstest.MapFS{
				"a.tsj":         textFile(fmt.Sprintf(`{"name":"a","image":"a.png","tilewidth":%d,"tileheight":%d,"columns":4,"tilecount":16%s}`, tw, th, tc.tileset)),
				"a.png":         tileArt(t, tw, th, true),
				"fx/texel.kage": textFile(texelKage), "fx/local.kage": textFile(localKage),
				mWorld: textFile(oneRoom(w, h, 16, []string{"a.tsj"}, tilesLayer("l", "a", tc.layer), roomTiles("l", w, h, scatter(w, h, 70)))),
			}
			frame := func(spawn func(e *xenv)) ([]byte, int) {
				e := newXEnvFS(t, files, screen, tc.zoom)
				spawn(e)
				e.look(sub)
				return drawFrame(t, e, screen)
			}
			want, _ := frame(func(e *xenv) { e.spawnTiles(mRoom, SpawnOptions{}) })
			got, canvases := frame(func(e *xenv) { e.spawn(mRoom, SpawnOptions{}) })
			if tiles := canvases == 0; tiles != tc.tiles {
				t.Errorf("drew tile by tile: %v, want %v", tiles, tc.tiles)
			}
			if diff, first := pixelDiff(want, got); (diff > 0) != tc.differs {
				t.Errorf("%d pixels differ, the first at %d,%d; want a difference: %v", diff, first%screen.X, first/screen.X, tc.differs)
			}
		})
	}
}

// TestChunksLeaveNoGaps: at a fractional zoom a chunk picks other texels than
// its tiles do, but a full layer still covers every pixel, also where two
// chunks meet. (With a rotated camera a single pixel can stay open between
// two quads, between tiles as between chunks.)
func TestChunksLeaveNoGaps(t *testing.T) {
	const w, h = 48, 40
	screen := image.Pt(320, 180)
	files := fstest.MapFS{
		"a.tsj": textFile(`{"name":"a","image":"a.png","tilewidth":16,"tileheight":16,"columns":4,"tilecount":16}`),
		"a.png": tileArt(t, 16, 16, false),
		mWorld:  textFile(oneRoom(w, h, 16, []string{"a.tsj"}, tilesLayer("l", "a", ""), roomTiles("l", w, h, scatter(w, h, 100)))),
	}
	for _, zoom := range []float32{0.7, 1.37, 1.5, 3.3} {
		for step := range 8 {
			e := newXEnvFS(t, files, screen, zoom)
			e.spawn(mRoom, SpawnOptions{})
			// Near the corner of four chunks, at another sub-pixel each time.
			e.look(gfx.Vec2{X: 256.37 + 0.13*float32(step), Y: 251.71 + 0.29*float32(step)})
			pix, canvases := drawFrame(t, e, screen)
			if canvases < 4 {
				t.Fatalf("zoom %g: %d chunks in view, want at least 4", zoom, canvases)
			}
			gaps := 0
			for i := 3; i < len(pix); i += 4 {
				if pix[i] != 255 {
					gaps++
				}
			}
			if gaps > 0 {
				t.Errorf("zoom %g step %d: %d pixels are not covered", zoom, step, gaps)
			}
		}
	}
}
