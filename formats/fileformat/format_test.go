package fileformat_test

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/fileformat"
)

func TestSniffs(t *testing.T) {
	for name, want := range map[string]bool{
		"a.json": true, "dir/A.JSON": true, "t.xml": true, "t.XML": true,
		"a.tmj": false, "a.tsx": false, "a.png": false, "noext": false, "a.json.bak": false,
	} {
		t.Run(name, func(t *testing.T) {
			if got := fileformat.Sniffs(name); got != want {
				t.Errorf("Sniffs(%q) = %v, want %v", name, got, want)
			}
		})
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		data string
		want fileformat.Format
	}{
		{"map typed", `{"type":"map","layers":[]}`, fileformat.TiledMap},
		{"map untyped", `{"orientation":"orthogonal","layers":[],"width":3}`, fileformat.TiledMap},
		{"tileset typed", `{"type":"tileset","name":"t"}`, fileformat.TiledTileset},
		{"tileset untyped", `{"tilewidth":16,"tilecount":4,"image":"a.png"}`, fileformat.TiledTileset},
		{"world typed", `{"type":"world","maps":[]}`, fileformat.TiledWorld},
		{"world untyped", `{"maps":[{"fileName":"a.tmj","x":0,"y":0}]}`, fileformat.TiledWorld},
		{"world maps without fileName", `{"maps":[{"x":0}]}`, fileformat.Unknown},
		{"aseprite meta last", `{"frames":[],"meta":{"app":"https://www.aseprite.org/","image":"a.png"}}`, fileformat.Aseprite},
		{"aseprite hash", `{"frames":{"a 0.aseprite":{}},"meta":{"app":"Aseprite"}}`, fileformat.Aseprite},
		{"texturepacker array", `{"frames":[],"meta":{"app":"https://www.codeandweb.com/texturepacker","image":"a.png"}}`, fileformat.TexturePacker},
		{"texturepacker hash", `{"frames":{},"meta":{"image":"a.png"}}`, fileformat.TexturePacker},
		{"frames without meta", `{"frames":[]}`, fileformat.Unknown},
		{"bom and space", "\xef\xbb\xbf \n" + `{"type":"map"}`, fileformat.TiledMap},
		{"tsx prolog comment", "<?xml version=\"1.0\"?>\n<!-- c -->\n<tileset version=\"1.10\" tilewidth=\"16\"/>", fileformat.TiledTileset},
		{"tmx", `<?xml version="1.0"?><map version="1.10"/>`, fileformat.TiledMapXML},
		{"texture atlas", `<?xml version="1.0"?><TextureAtlas imagePath="a.png"><SubTexture name="a"/></TextureAtlas>`, fileformat.TextureAtlasXML},
		{"other xml", `<svg/>`, fileformat.Unknown},
		{"plain json", `{"hello":"world"}`, fileformat.Unknown},
		{"json array", `[1,2]`, fileformat.Unknown},
		{"truncated", `{"type":"map"`, fileformat.Unknown},
		{"garbage", "\x00\x01\x02", fileformat.Unknown},
		{"empty", ``, fileformat.Unknown},
		{"truncated xml", `<tileset`, fileformat.Unknown},
		{"too large", `{"type":"map","x":"` + strings.Repeat("a", fileformat.MaxSize) + `"}`, fileformat.Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileformat.Detect([]byte(tt.data)); got != tt.want {
				t.Errorf("Detect = %v, want %v", got, tt.want)
			}
		})
	}
}
