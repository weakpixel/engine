package tilemap

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/render"
)

// pngFile returns a w x h opaque PNG as a MapFS entry.
func pngFile(t testing.TB, w, h int) *fstest.MapFile {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{G: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: buf.Bytes()}
}

func textFile(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

// newServer is a server with the render and tilemap loaders registered.
func newServer(t testing.TB, files fstest.MapFS) *asset.Server {
	t.Helper()
	srv := asset.NewServer(asset.Options{FS: files, OnError: func(error) {}})
	t.Cleanup(srv.Close)
	render.RegisterLoaders(srv, render.LoaderOptions{})
	RegisterLoaders(srv)
	return srv
}

func mustContain(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one containing %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("error %q does not contain %q", err, w)
		}
	}
}

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", r, want)
		}
	}()
	f()
}

// mWorld and mRoom are the keys of [oneRoom]'s world file and its room.
const (
	mWorld = "m.world.json"
	mRoom  = mWorld + "#r"
)

// oneRoom is a world with one room "r" of w x h cells of cell px at the
// origin. tilesets are the world's tilesets by source ("t.tsj" gets the id
// "t"), layers its layers and content the room's content of them.
func oneRoom(w, h, cell int, tilesets []string, layers, content string) string {
	sets := make([]string, len(tilesets))
	for i, src := range tilesets {
		id, _, _ := strings.Cut(path.Base(src), ".")
		sets[i] = fmt.Sprintf(`{"id":%q,"source":%q}`, id, src)
	}
	return fmt.Sprintf(`{"format":"weakpixel.world","version":0,"defaultRoom":"r","tileSize":{"x":%d,"y":%d},
		"tilesets":[%s],"layers":[%s],
		"rooms":[{"id":"r","position":{"x":0,"y":0},"size":{"x":%d,"y":%d},"layers":{%s},"objects":[]}]}`,
		cell, cell, strings.Join(sets, ","), layers, w*cell, h*cell, content)
}

// tilesLayer is a tile layer of the tileset set; fields holds more fields.
func tilesLayer(id, set, fields string) string {
	return fmt.Sprintf(`{"id":%q,"kind":"tiles","tilesets":[%q]%s}`, id, set, fields)
}

// roomTiles is a room's content of a tile layer: w x h cells.
func roomTiles(id string, w, h int, tiles string) string {
	return fmt.Sprintf(`%q:{"width":%d,"height":%d,"tiles":[%s]}`, id, w, h, tiles)
}
