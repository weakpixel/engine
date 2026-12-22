package atlasfile

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	tpHash = `{"frames": {
	  "b_second": {"frame": {"x":16,"y":0,"w":16,"h":16}},
	  "a_first": {"frame": {"x":0,"y":0,"w":12,"h":14},
	              "spriteSourceSize": {"x":2,"y":1,"w":12,"h":14},
	              "sourceSize": {"w":16,"h":16}, "pivot": {"x":0.25,"y":1}}},
	  "meta": {"image": "hero.png"}}`
	tpArray = `{"frames": [
	  {"filename": "b_second", "frame": {"x":16,"y":0,"w":16,"h":16}},
	  {"filename": "a_first", "frame": {"x":0,"y":0,"w":12,"h":14},
	   "spriteSourceSize": {"x":2,"y":1,"w":12,"h":14},
	   "sourceSize": {"w":16,"h":16}, "pivot": {"x":0.25,"y":1}}],
	  "meta": {"image": "hero.png"}}`
	atlasXML = `<TextureAtlas imagePath="stale.png">
	  <SubTexture name="coin.png" x="0" y="0" width="16" height="16"/>
	  <SubTexture name="hero.png" x="16" y="0" width="12" height="14" frameX="-2" frameY="-1" frameWidth="16" frameHeight="16" pivotX="4" pivotY="16"/>
	</TextureAtlas>`
	tsj = `{"image":"t.png","tilewidth":8,"tileheight":8,"columns":3,"tilecount":5,"margin":1,"spacing":2}`
)

var (
	first  = Frame{Name: "a_first", Rect: image.Rect(0, 0, 12, 14), Size: Point{16, 16}, Offset: Point{2, 1}, Origin: Point{0.25, 1}}
	second = Frame{Name: "b_second", Rect: image.Rect(16, 0, 32, 16), Size: Point{16, 16}, Origin: Point{0.5, 0.5}}
)

func TestDecode(t *testing.T) {
	tests := map[string]struct {
		path, data string
		image      string
		want       []Frame
	}{
		// File order is kept, even for the hash form (not alphabetical).
		"texturepacker hash":  {"chars/hero.json", tpHash, "hero.png", []Frame{second, first}},
		"texturepacker array": {"chars/hero.json", tpArray, "hero.png", []Frame{second, first}},
		"aseprite export":     {"chars/hero.aseprite.json", tpArray, "hero.png", []Frame{second, first}},
		// The image is the XML's namesake, not the stale imagePath.
		"textureatlas xml": {"icons/sheet_white2x.xml", atlasXML, "sheet_white2x.png", []Frame{
			{Name: "coin.png", Rect: image.Rect(0, 0, 16, 16), Size: Point{16, 16}, Origin: Point{0.5, 0.5}},
			{Name: "hero.png", Rect: image.Rect(16, 0, 28, 14), Size: Point{16, 16}, Offset: Point{2, 1}, Origin: Point{0.25, 1}},
		}},
		"tiled tsj": {"tiles/x.tsj", tsj, "t.png", []Frame{
			{Name: "0", Rect: image.Rect(1, 1, 9, 9), Size: Point{8, 8}, Origin: Point{0.5, 0.5}},
			{Name: "1", Rect: image.Rect(11, 1, 19, 9), Size: Point{8, 8}, Origin: Point{0.5, 0.5}},
			{Name: "2", Rect: image.Rect(21, 1, 29, 9), Size: Point{8, 8}, Origin: Point{0.5, 0.5}},
			{Name: "3", Rect: image.Rect(1, 11, 9, 19), Size: Point{8, 8}, Origin: Point{0.5, 0.5}},
			{Name: "4", Rect: image.Rect(11, 11, 19, 19), Size: Point{8, 8}, Origin: Point{0.5, 0.5}},
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Decode(tt.path, []byte(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if f.Image != tt.image || f.Grid != nil || !slices.Equal(f.Frames, tt.want) {
				t.Fatalf("got image %q grid %v frames %+v\nwant image %q frames %+v", f.Image, f.Grid, f.Frames, tt.image, tt.want)
			}
		})
	}
}

// TestDecodeByContent: an imported Tiled tileset or TextureAtlas that kept a
// generic name is told by its content.
func TestDecodeByContent(t *testing.T) {
	f, err := Decode("tiles/imported.json", []byte(tsj))
	if err != nil || len(f.Frames) != 5 {
		t.Fatalf("tileset as json: %v, %+v", err, f)
	}
	f, err = Decode("icons/sheet.xml", []byte(atlasXML))
	if err != nil || f.Image != "sheet.png" || len(f.Frames) != 2 {
		t.Fatalf("atlas as xml: %v, %+v", err, f)
	}
}

func TestDecodeFailures(t *testing.T) {
	const sub = `<SubTexture name="a" x="0" y="0" width="8" height="8"%s/>`
	tests := map[string]struct{ path, data, want string }{
		"bad json":         {"t.json", `{`, "texture packer json"},
		"no image":         {"t.json", `{"frames":{"a":{"frame":{"w":1,"h":1}}},"meta":{}}`, `"meta.image" is required`},
		"no frames key":    {"t.json", `{"meta":{"image":"t.png"}}`, `"frames" is required`},
		"empty frames":     {"t.json", `{"frames":{},"meta":{"image":"t.png"}}`, `no "frames"`},
		"frames is wrong":  {"t.json", `{"frames":3,"meta":{"image":"t.png"}}`, "object or an array"},
		"duplicate name":   {"t.json", `{"frames":[{"filename":"a","frame":{"w":1,"h":1}},{"filename":"a","frame":{"w":1,"h":1}}],"meta":{"image":"t.png"}}`, `duplicate frame name "a"`},
		"unnamed":          {"t.json", `{"frames":[{"frame":{"w":1,"h":1}}],"meta":{"image":"t.png"}}`, "has no name"},
		"rotated json":     {"t.json", `{"frames":{"a":{"frame":{"w":1,"h":1},"rotated":true}},"meta":{"image":"t.png"}}`, "rotated"},
		"rotated xml":      {"t.xml", `<TextureAtlas imagePath="t.png">` + strings.Replace(sub, "%s", ` rotated="true"`, 1) + `</TextureAtlas>`, `SubTexture "a" is rotated`},
		"collection":       {"t.tsj", `{"tilewidth":8,"tileheight":8,"tilecount":1,"tiles":[{"id":0,"image":"a.png","imagewidth":8,"imageheight":8}]}`, "collection tileset"},
		"xml of other use": {"t.xml", `<svg/>`, "not a TextureAtlas or Tiled tileset XML"},
		"bad grid sheet":   {"t.sheet.json", `{"image":"t.png"}`, "grid sheet"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(tt.path, []byte(tt.data))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestGridSheet(t *testing.T) {
	const sheet = `{"image":"t.png","frameW":8,"frameH":8,"margin":1,"spacing":2%s}`
	f, err := Decode("chars/hero.sheet.json", []byte(strings.Replace(sheet, "%s", "", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if f.Image != "t.png" || f.Grid == nil || f.Frames != nil {
		t.Fatalf("%+v", f)
	}
	// 30x20 fits 3 columns and 2 rows: (30-2+2)/10, (20-2+2)/10.
	frames, err := f.Cut(image.Pt(30, 20))
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 6 || frames[0].Name != "0" || frames[4].Name != "4" ||
		frames[4].Rect != image.Rect(11, 11, 19, 19) || frames[4].Size != (Point{8, 8}) || frames[4].Origin != (Point{0.5, 0.5}) {
		t.Fatalf("frames = %+v", frames)
	}
	if _, err := f.Cut(image.Pt(4, 4)); err == nil || !strings.Contains(err.Error(), "does not fit") {
		t.Fatalf("a texture smaller than a cell: err = %v", err)
	}

	p, err := Decode("hero.sheet.json", []byte(strings.Replace(sheet, "%s", `,"pivot":{"x":0.25,"y":1}`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if frames, _ := p.Cut(image.Pt(30, 20)); frames[0].Origin != (Point{0.25, 1}) {
		t.Fatalf("pivot: origin = %v", frames[0].Origin)
	}
}

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestRead: a grid sheet is cut to the size of its image, found beside the
// sheet; the other formats come as Decode gives them.
func TestRead(t *testing.T) {
	fsys := fstest.MapFS{
		"chars/hero.sheet.json":   {Data: []byte(`{"image":"hero.png","frameW":16,"frameH":16}`)},
		"chars/hero.png":          {Data: pngOf(t, 48, 32)},
		"chars/pack.json":         {Data: []byte(tpHash)},
		"chars/orphan.sheet.json": {Data: []byte(`{"image":"gone.png","frameW":16,"frameH":16}`)},
		"chars/bad.sheet.json":    {Data: []byte(`{"image":"bad.png","frameW":16,"frameH":16}`)},
		"chars/bad.png":           {Data: []byte("not a png")},
		"chars/small.sheet.json":  {Data: []byte(`{"image":"small.png","frameW":16,"frameH":16}`)},
		"chars/small.png":         {Data: pngOf(t, 8, 8)},
	}
	f, err := Read(fsys, "chars/hero.sheet.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Frames) != 6 || f.Frames[5].Rect != image.Rect(32, 16, 48, 32) {
		t.Fatalf("frames = %+v", f.Frames)
	}
	if f, err = Read(fsys, "chars/pack.json"); err != nil || !slices.Equal(f.Frames, []Frame{second, first}) {
		t.Fatalf("pack: %v, %+v", err, f)
	}
	for name, want := range map[string]string{
		"chars/orphan.sheet.json": "gone.png",
		"chars/bad.sheet.json":    "image bad.png",
		"chars/small.sheet.json":  "does not fit",
		"chars/missing.json":      "missing.json",
	} {
		if _, err := Read(fsys, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read(%s) err = %v, want it to contain %q", name, err, want)
		}
	}
}
