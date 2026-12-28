package tilesetedit

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/tiled"
)

// formats are the test's tileset in both formats.
var formats = map[string]string{"tsj": jsonText, "tsx": xmlText, "tsx crlf": strings.ReplaceAll(xmlText, "\n", "\r\n")}

func decode(t *testing.T, doc []byte) *tiled.Tileset {
	t.Helper()
	ts, err := tiled.DecodeTileset(doc)
	if err != nil {
		t.Fatalf("%v\n%s", err, doc)
	}
	return ts
}

// gridText is a tileset's image, grid and count.
func gridText(ts *tiled.Tileset) string {
	return fmt.Sprintf("%s %dx%d %+v %d/%d", ts.Image, ts.ImageWidth, ts.ImageHeight, ts.Grid(), ts.TileCount, ts.Columns)
}

func TestNew(t *testing.T) {
	doc, err := New("cave & co", "../img/cave.png", image.Pt(71, 37), tiled.Grid{TileWidth: 16, TileHeight: 16, Margin: 2, Spacing: 1})
	if err != nil {
		t.Fatal(err)
	}
	ts := decode(t, doc)
	if got, want := gridText(ts), "../img/cave.png 71x37 {TileWidth:16 TileHeight:16 Margin:2 Spacing:1} 8/4"; got != want || ts.Name != "cave & co" {
		t.Errorf("%q %s, want %s", ts.Name, got, want)
	}
	if !strings.HasSuffix(string(doc), "\n") || !strings.Contains(string(doc), `"type": "tileset"`) {
		t.Errorf("%s", doc)
	}
	if _, err := New("a", "a.png", image.Pt(8, 8), tiled.Grid{TileWidth: 16, TileHeight: 16}); err == nil || !strings.Contains(err.Error(), "tilesetedit: no tile of 16x16 fits") {
		t.Error(err)
	}
	if _, err := New("a", "", image.Pt(8, 8), tiled.Grid{TileWidth: 8, TileHeight: 8}); err == nil {
		t.Error("no image was accepted")
	}
}

func TestSetGrid(t *testing.T) {
	size := image.Pt(64, 32)
	for _, tt := range []struct {
		name string
		grid tiled.Grid
		size image.Point
		want string
		lost Lost
		ids  []int // the tiles with an entry after
	}{
		{"same", tiled.Grid{TileWidth: 16, TileHeight: 16}, size, "t.png 64x32 {TileWidth:16 TileHeight:16 Margin:0 Spacing:0} 8/4", Lost{}, []int{1, 3, 5}},
		{"smaller tiles", tiled.Grid{TileWidth: 8, TileHeight: 8}, size, "t.png 64x32 {TileWidth:8 TileHeight:8 Margin:0 Spacing:0} 32/8", Lost{}, []int{1, 3, 5}},
		{"margin and spacing", tiled.Grid{TileWidth: 15, TileHeight: 15, Margin: 1, Spacing: 1}, size, "t.png 64x32 {TileWidth:15 TileHeight:15 Margin:1 Spacing:1} 8/4", Lost{}, []int{1, 3, 5}},
		{"larger tiles", tiled.Grid{TileWidth: 32, TileHeight: 16}, size, "t.png 64x32 {TileWidth:32 TileHeight:16 Margin:0 Spacing:0} 4/2", Lost{Tiles: []int{5}}, []int{1, 3}},
		{"one tile", tiled.Grid{TileWidth: 64, TileHeight: 32}, size, "t.png 64x32 {TileWidth:64 TileHeight:32 Margin:0 Spacing:0} 1/1", Lost{Tiles: []int{1, 3, 5}}, nil},
		{"larger image", tiled.Grid{TileWidth: 16, TileHeight: 16}, image.Pt(64, 48), "t.png 64x48 {TileWidth:16 TileHeight:16 Margin:0 Spacing:0} 12/4", Lost{}, []int{1, 3, 5}},
	} {
		for format, text := range formats {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				out, lost, err := SetGrid([]byte(text), tt.grid, tt.size)
				if err != nil {
					t.Fatal(err)
				}
				ts := decode(t, out)
				if got := gridText(ts); got != tt.want {
					t.Errorf("%s, want %s\n%s", got, tt.want, out)
				}
				if !slices.Equal(lost.Tiles, tt.lost.Tiles) || len(lost.Animations) > 0 || lost.Any() != tt.lost.Any() {
					t.Errorf("lost %+v, want %+v", lost, tt.lost)
				}
				var ids []int
				for _, tile := range ts.Tiles {
					ids = append(ids, tile.ID)
				}
				if !slices.Equal(ids, tt.ids) {
					t.Errorf("tiles %v, want %v\n%s", ids, tt.ids, out)
				}
				if tt.name == "same" && string(out) != text {
					t.Errorf("the text changed:\n%s", out)
				}
				if format == "tsx crlf" && strings.Count(string(out), "\n") != strings.Count(string(out), "\r\n") {
					t.Error("mixed line endings")
				}
			})
		}
	}
}

// An animation with a frame past the last tile goes; the tile stays when it
// has more.
func TestSetGridAnimation(t *testing.T) {
	for format, text := range formats {
		text = strings.NewReplacer(`"tileid":3`, `"tileid":7`, `<frame tileid="3"`, `<frame tileid="7"`).Replace(text)
		for _, class := range []string{"", "torch"} {
			doc, err := SetTileClass([]byte(text), 3, class)
			if err != nil {
				t.Fatal(err)
			}
			out, lost, err := SetGrid(doc, tiled.Grid{TileWidth: 16, TileHeight: 32}, image.Pt(64, 32))
			if err != nil || !slices.Equal(lost.Animations, []int{3}) || !slices.Equal(lost.Tiles, []int{5}) {
				t.Fatalf("%s: lost %+v, %v", format, lost, err)
			}
			tile, ok := decode(t, out).Tile(3)
			if ok != (class != "") || ok && (tile.Class != class || tile.Animation != nil) {
				t.Errorf("%s: tile 3 %+v\n%s", format, tile, out)
			}
		}
	}
}

// A grid and its way back leave a file of Tiled as it was.
func TestSetGridTiledFiles(t *testing.T) {
	for _, name := range []string{"temple.tsj", "temple.tsx"} {
		text, err := os.ReadFile(filepath.Join("..", "tiled", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		ts := decode(t, text)
		size, g := image.Pt(ts.ImageWidth, ts.ImageHeight), ts.Grid()
		if cols, rows, _ := g.Count(size.X, size.Y); cols != ts.Columns || cols*rows != ts.TileCount {
			t.Fatalf("%s: Tiled counts %d/%d, Count %d*%d", name, ts.TileCount, ts.Columns, cols, rows)
		}
		small := g
		small.TileWidth--
		out, _, err := SetGrid(text, small, size)
		if err != nil {
			t.Fatal(err)
		}
		back, _, err := SetGrid(out, g, size)
		if err != nil || string(back) != string(text) {
			t.Errorf("%s: %v\n%s", name, err, back)
		}
	}
}

func TestSetImage(t *testing.T) {
	for format, text := range formats {
		out, lost, err := SetImage([]byte(text), "a&b.png", image.Pt(32, 32))
		if err != nil || !slices.Equal(lost.Tiles, []int{5}) {
			t.Fatalf("%s: %+v %v", format, lost, err)
		}
		if got, want := gridText(decode(t, out)), "a&b.png 32x32 {TileWidth:16 TileHeight:16 Margin:0 Spacing:0} 4/2"; got != want {
			t.Errorf("%s: %s, want %s\n%s", format, got, want, out)
		}
		if _, _, err := SetImage([]byte(text), "", image.Pt(32, 32)); err == nil {
			t.Error("no image was accepted")
		}
	}
}

func TestSetSettings(t *testing.T) {
	want := Settings{Name: `a "b"`, Class: "ground", ScaleToCell: true, Offset: tiled.Point{X: 4, Y: -2}}
	for format, text := range formats {
		t.Run(format, func(t *testing.T) {
			out, err := SetSettings([]byte(text), want)
			if err != nil {
				t.Fatal(err)
			}
			if got := SettingsOf(decode(t, out)); got != want {
				t.Errorf("%+v, want %+v\n%s", got, want, out)
			}
			moved := want
			moved.Offset.X = 5
			if out, err = SetSettings(out, moved); err != nil || SettingsOf(decode(t, out)) != moved {
				t.Errorf("moved: %v\n%s", err, out)
			}
			back, err := SetSettings(out, Settings{Name: "t"})
			if err != nil || string(back) != text {
				t.Errorf("taken back (%v):\n%s", err, back)
			}
		})
	}
}

func TestTilesetProps(t *testing.T) {
	list := func(doc []byte) string {
		var out []string
		for _, p := range decode(t, doc).Props {
			out = append(out, fmt.Sprintf("%s:%s=%v", p.Name, p.Type, p.Value))
		}
		return strings.Join(out, " ")
	}
	for format, text := range formats {
		t.Run(format, func(t *testing.T) {
			doc, err := SetProp([]byte(text), tiled.Property{Name: "biome", Value: "cave"})
			if err != nil {
				t.Fatal(err)
			}
			if doc, err = SetProp(doc, tiled.Property{Name: "wet", Type: "bool", Value: true}); err != nil {
				t.Fatal(err)
			}
			if doc, err = RenameProp(doc, "biome", "zone"); err != nil {
				t.Fatal(err)
			}
			if got, want := list(doc), "zone:string=cave wet:bool=true"; got != want {
				t.Errorf("%q, want %q\n%s", got, want, doc)
			}
			if got := propText(t, doc, 1); got != "kind:string=mud"+drop {
				t.Errorf("tile 1 is %q", got)
			}
			if _, err := RenameProp(doc, "gone", "a"); err == nil || !strings.Contains(err.Error(), `the tileset has no property "gone"`) {
				t.Error(err)
			}
			for _, name := range []string{"zone", "gone", "wet"} {
				if doc, err = RemoveProp(doc, name); err != nil {
					t.Fatal(err)
				}
			}
			if string(doc) != text {
				t.Errorf("after removing all:\n%s", doc)
			}
		})
	}
	// Tiled's order: after the offset, before the image.
	doc, err := SetSettings([]byte(xmlText), Settings{Name: "t", Offset: tiled.Point{X: 1}})
	if err == nil {
		doc, err = SetProp(doc, tiled.Property{Name: "a", Value: "1"})
	}
	want := " <tileoffset x=\"1\" y=\"0\"/>\n <properties>\n  <property name=\"a\" value=\"1\"/>\n </properties>\n <image "
	if err != nil || !strings.Contains(string(doc), want) {
		t.Errorf("%v\n%s", err, doc)
	}
}

func TestSetTileClass(t *testing.T) {
	class := func(doc []byte, id int) string {
		if tile, ok := decode(t, doc).Tile(id); ok {
			return tile.Class
		}
		return ""
	}
	for format, text := range formats {
		for _, id := range []int{0, 1, 3, 7} {
			t.Run(fmt.Sprint(format, " ", id), func(t *testing.T) {
				out, err := SetTileClass([]byte(text), id, "wall")
				if err != nil || class(out, id) != "wall" {
					t.Fatalf("%v\n%s", err, out)
				}
				back, err := SetTileClass(out, id, "")
				if err != nil || string(back) != text {
					t.Errorf("taken back (%v):\n%s", err, back)
				}
			})
		}
	}
	for name, text := range map[string]string{
		"tsj": strings.Replace(jsonText, `"id":3`, `"class":"a","type":"b","id":3`, 1),
		"tsx": strings.Replace(xmlText, `<tile id="3"`, `<tile id="3" class="a" type="b"`, 1),
	} {
		for _, to := range []string{"c", ""} {
			out, err := SetTileClass([]byte(text), 3, to)
			if err != nil || class(out, 3) != to {
				t.Errorf("%s with both, to %q: %v\n%s", name, to, err, out)
			}
		}
	}
}

func TestCollectionHasNoGrid(t *testing.T) {
	text := []byte(`{"tilecount":1,"columns":0,"tilewidth":16,"tileheight":16,"tiles":[{"id":2,"image":"a.png","imagewidth":16,"imageheight":16}]}`)
	if _, _, err := SetGrid(text, tiled.Grid{TileWidth: 8, TileHeight: 8}, image.Pt(16, 16)); err == nil || !strings.Contains(err.Error(), "image collection") {
		t.Error(err)
	}
	if _, _, err := SetImage(text, "b.png", image.Pt(16, 16)); err == nil {
		t.Error("an image was accepted")
	}
	if out, err := SetSettings(text, Settings{Name: "c", ScaleToCell: true}); err != nil || !decode(t, out).IsCollection() {
		t.Error(err)
	}
}
