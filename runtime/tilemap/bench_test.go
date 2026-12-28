package tilemap

import (
	"image"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// BenchmarkTilemapExtract measures one TilemapExtract.Run (queue reset
// included) on a 640x360 screen:
//
//   - level: a 40x40 map of 16 px tiles with 6 full layers at zoom 3, the
//     size of a typical level.
//   - large: a 256x256 map of 16 px tiles with 4 full layers at zoom 1, the
//     camera in the middle (about 41x23 cells per layer on screen).
//   - room: a 120x68 room of 16 px tiles at zoom 1 with a full ground and
//     three layers with fewer tiles (30, 12 and 5 percent of the cells).
//   - room-shader: the same with a shader on the ground.
//
// The -chunked variants draw in chunks, as Spawn sets it, and measure the
// steady state, every visible chunk baked.
func BenchmarkTilemapExtract(b *testing.B) {
	for _, sc := range benchScenes {
		for _, chunked := range []bool{false, true} {
			name := sc.name
			if chunked {
				name += "-chunked"
			}
			b.Run(name, func(b *testing.B) {
				e := sc.env(b, chunked)
				benchRun(b, e)
			})
		}
	}
}

// benchScene is a map, a camera and a 640x360 screen for benchmarks.
type benchScene struct {
	name string
	env  func(b *testing.B, chunked bool) *xenv
}

var benchScenes = []benchScene{
	{"level", func(b *testing.B, chunked bool) *xenv {
		e := newXEnvFS(b, mapFiles(b, largeMap(40, 6)), image.Pt(640, 360), 3)
		e.spawnAs("large.world.json#r", chunked)
		e.look(gfx.Vec2{X: 20 * 16, Y: 20 * 16})
		return e
	}},
	{"large", func(b *testing.B, chunked bool) *xenv {
		e := newXEnvFS(b, mapFiles(b, largeMap(256, 4)), image.Pt(640, 360), 1)
		e.spawnAs("large.world.json#r", chunked)
		e.look(gfx.Vec2{X: 128 * 16, Y: 128 * 16})
		return e
	}},
	{"runtime/room", func(b *testing.B, chunked bool) *xenv { return roomScene(b, chunked, "") }},
	{"room-shader", func(b *testing.B, chunked bool) *xenv { return roomScene(b, chunked, `,"shader":"w.kage"`) }},
}

// roomScene is a room as games build them; ground holds more fields of its
// lowest layer.
func roomScene(b *testing.B, chunked bool, ground string) *xenv {
	const w, h = 120, 68
	var defs, content []string
	for i, percent := range []int{100, 30, 12, 5} {
		id := "l" + strconv.Itoa(i)
		defs = append(defs, tilesLayer(id, "t16", ground))
		content = append(content, roomTiles(id, w, h, scatter(w, h, percent)))
		ground = ""
	}
	files := mapFiles(b, oneRoom(w, h, 16, []string{"t16.tsj"}, strings.Join(defs, ","), strings.Join(content, ",")))
	files["w.kage"] = textFile(testKage)
	e := newXEnvFS(b, files, image.Pt(640, 360), 1)
	e.spawnAs("large.world.json#r", chunked)
	e.look(gfx.Vec2{X: w * 8, Y: h * 8})
	return e
}

// scatter is w x h cells of tiles 0 to 15 with percent of them set, the same
// on every run.
func scatter(w, h, percent int) string {
	cells := make([]string, 0, w*h)
	for y := range h {
		for x := range w {
			n := (uint32(x*73856093) ^ uint32(y*19349663)) * 2654435761 >> 7
			if int(n%100) < percent {
				cells = append(cells, strconv.Itoa(int(n>>8)%16))
			} else {
				cells = append(cells, "null")
			}
		}
	}
	return strings.Join(cells, ",")
}

// warmUp runs enough ticks for the queue to reach its steady size and for
// every visible chunk to be baked.
func (e *xenv) warmUp() {
	for range 16 {
		e.run(time.Millisecond)
	}
}

func benchRun(b *testing.B, e *xenv) {
	e.warmUp()
	b.ReportAllocs()
	for b.Loop() {
		e.run(16 * time.Millisecond)
	}
	b.ReportMetric(float64(e.queue.Len()), "items/op")
}

// mapFiles is the 16-tile tileset t16.tsj plus world as large.world.json.
func mapFiles(b *testing.B, world string) fstest.MapFS {
	files := tilesetFiles(b)
	files["t16.tsj"] = textFile(`{"name":"t16","image":"t16.png","tilewidth":16,"tileheight":16,"columns":4,"tilecount":16}`)
	files["t16.png"] = pngFile(b, 64, 64)
	files["large.world.json"] = textFile(world)
	return files
}

// largeMap is an n x n room of t16.tsj with the given number of tile layers,
// every cell set.
func largeMap(n, layers int) string {
	tiles := make([]string, n*n)
	for i := range tiles {
		tiles[i] = strconv.Itoa(i % 16)
	}
	data := strings.Join(tiles, ",")
	defs, content := make([]string, layers), make([]string, layers)
	for l := range layers {
		id := "l" + strconv.Itoa(l)
		defs[l], content[l] = tilesLayer(id, "t16", ""), roomTiles(id, n, n, data)
	}
	return oneRoom(n, n, 16, []string{"t16.tsj"}, strings.Join(defs, ","), strings.Join(content, ","))
}
