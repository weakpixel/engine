package viewer

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/formats/tiled/tilesetedit"
)

// hostLog is a host that keeps the messages.
type hostLog struct{ msgs []string }

func (h *hostLog) Send(msg []byte) { h.msgs = append(h.msgs, string(msg)) }

// hosted opens key in a viewer with a host, as a page does.
func hosted(t *testing.T, files fstest.MapFS, key string) (*Viewer, *hostLog, func(msg string)) {
	t.Helper()
	overlay, host, v := toolshell.NewOverlayFS(files), &hostLog{}, New().(*Viewer)
	sh := toolshell.New(toolshell.Config{Name: "view", Tool: v, Key: key, FS: overlay, Overlay: overlay, Transport: host})
	e := game.New(game.Config{NoAudio: true, InlineAssets: true, Width: 320, Height: 180, FS: overlay, Tool: sh, OnAssetError: sh.ReportError})
	t.Cleanup(e.Close)
	e.Update()
	return v, host, func(msg string) {
		host.msgs = nil
		sh.Receive([]byte(msg))
		for range 5 {
			e.Update()
		}
	}
}

func textMsg(text []byte) string {
	return `{"type":"document","text":` + strconv.Quote(string(text)) + `}`
}

func gridOfText(t *testing.T, text []byte, g tiled.Grid, w, h int) []byte {
	t.Helper()
	out, _, err := tilesetedit.SetGrid(text, g, image.Pt(w, h))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The unsaved text shows, a broken one keeps the picture, and another file
// and the way back show the file on disk.
func TestTilesetShowsUnsavedText(t *testing.T) {
	files := fstest.MapFS{
		"anim.tsj": {Data: []byte(animTileset)},
		"t.png":    {Data: pngBytes(t, 64, 32)},
	}
	v, host, send := hosted(t, files, "anim.tsj")
	if !strings.Contains(host.msgs[0], `"document":true`) {
		t.Errorf("ready %s", host.msgs[0])
	}
	for _, tt := range []struct {
		grid tiled.Grid
		size string
		n    string
	}{
		{tiled.Grid{TileWidth: 8, TileHeight: 8}, "8 × 8 px", "32"},
		{tiled.Grid{TileWidth: 32, TileHeight: 32}, "32 × 32 px", "2"},
		{tiled.Grid{TileWidth: 14, TileHeight: 14, Margin: 1, Spacing: 2}, "14 × 14 px", "8"},
	} {
		send(textMsg(gridOfText(t, []byte(animTileset), tt.grid, 64, 32)))
		if size, n := label(t, v, "tileset.tile"), label(t, v, "tileset.count"); size != tt.size || n != tt.n {
			t.Errorf("%+v shows %s tiles of %s", tt.grid, n, size)
		}
		for _, m := range host.msgs {
			if strings.Contains(m, `"type":"error"`) {
				t.Errorf("%+v: %s", tt.grid, m)
			}
		}
	}
	send(textMsg([]byte(`{`)))
	if !slices.ContainsFunc(host.msgs, func(m string) bool { return strings.Contains(m, "invalid JSON") }) {
		t.Errorf("a broken text gives %v", host.msgs)
	}
	if got := label(t, v, "tileset.tile"); got != "14 × 14 px" {
		t.Errorf("a broken text shows %s", got)
	}
	send(`{"type":"open","path":"t.png"}`)
	send(`{"type":"open","path":"anim.tsj"}`)
	if got := label(t, v, "tileset.tile"); got != "16 × 16 px" {
		t.Errorf("opened again it shows %s, want the file's", got)
	}
}

// A tileset that is not saved yet shows once its text is there.
func TestTilesetWithoutFile(t *testing.T) {
	files := fstest.MapFS{"art/t.png": {Data: pngBytes(t, 64, 32)}}
	v, host, send := hosted(t, files, "art/new.tsj")
	if len(host.msgs) == 0 || !strings.Contains(host.msgs[0], `"document":true`) || strings.Contains(strings.Join(host.msgs, ""), `"type":"error"`) {
		t.Fatalf("a missing file gives %v", host.msgs)
	}
	text, err := tilesetedit.New("new", "t.png", image.Pt(64, 32), tiled.Grid{TileWidth: 16, TileHeight: 16})
	if err != nil {
		t.Fatal(err)
	}
	send(textMsg(text))
	if n := label(t, v, "tileset.count"); n != "8" {
		t.Errorf("%s tiles", n)
	}
	send(textMsg(gridOfText(t, text, tiled.Grid{TileWidth: 32, TileHeight: 16}, 64, 32)))
	if n := label(t, v, "tileset.count"); n != "4" {
		t.Errorf("%s tiles after a change", n)
	}
}

// The tiles are where they are in the image, and gaps are no tile.
func TestTilesetMarginAndSpacing(t *testing.T) {
	text, err := tilesetedit.New("t", "t.png", image.Pt(70, 40), tiled.Grid{TileWidth: 16, TileHeight: 16, Margin: 2, Spacing: 1})
	if err != nil {
		t.Fatal(err)
	}
	e, v, _, _ := openFiles(t, fstest.MapFS{"t.tsj": {Data: text}, "t.png": {Data: pngBytes(t, 70, 40)}}, "t.tsj")
	tv := v.inner.(*tilesetView)
	if tv.cols != 4 || tv.rows != 2 || tv.bounds().Max != (gfx.Vec2{X: 70, Y: 40}) {
		t.Fatalf("%d x %d tiles in %v", tv.cols, tv.rows, tv.bounds())
	}
	if !slices.Contains(tileSprites(e), gfx.Vec2{X: 27, Y: 27}) {
		t.Errorf("no sprite at the center of tile 5: %v", tileSprites(e))
	}
	for p, want := range map[gfx.Vec2]int{
		{X: 1, Y: 5}: -1, {X: 2, Y: 2}: 0, {X: 17.5, Y: 5}: 0, {X: 18.5, Y: 5}: -1, {X: 19, Y: 5}: 1,
		{X: 20, Y: 18.5}: -1, {X: 20, Y: 19}: 5, {X: 69.5, Y: 20}: -1, {X: 20, Y: 38}: -1,
	} {
		if got := tv.tileAt(p); got != want {
			t.Errorf("tile at %v is %d, want %d", p, got, want)
		}
	}
}

func TestUnusedParts(t *testing.T) {
	r := image.Rect
	for _, tt := range []struct {
		name string
		file tiled.Tileset
		rows int
		want []image.Rectangle
	}{
		{"all used", tiled.Tileset{TileWidth: 16, TileHeight: 16, Columns: 2, TileCount: 4}, 2, nil},
		{"left over", tiled.Tileset{TileWidth: 14, TileHeight: 16, Columns: 2, TileCount: 4}, 2, []image.Rectangle{r(28, 0, 32, 32)}},
		{"margin and spacing", tiled.Tileset{TileWidth: 14, TileHeight: 14, Margin: 1, Spacing: 2, Columns: 2, TileCount: 4}, 2,
			[]image.Rectangle{r(0, 0, 1, 32), r(0, 0, 32, 1), r(15, 0, 17, 32), r(0, 15, 32, 17), r(31, 0, 32, 32), r(0, 31, 32, 32)}},
		{"last row not full", tiled.Tileset{TileWidth: 16, TileHeight: 16, Columns: 2, TileCount: 3}, 2, []image.Rectangle{r(16, 16, 32, 32)}},
	} {
		if got := unusedParts(&tt.file, tt.rows, image.Pt(32, 32)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
