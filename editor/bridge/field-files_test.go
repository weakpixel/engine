package bridge

import (
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/image/font/gofont/goregular"
)

const fieldExport = `{"frames":[{"filename":"a 0","frame":{"x":0,"y":0,"w":8,"h":8},"duration":100}],
	"meta":{"app":"https://www.aseprite.org/","image":"box.png","size":{"w":16,"h":8},"frameTags":[{"name":"run","from":0,"to":0,"direction":"forward"}]}}`

// TestFieldTakesEveryFile drops a file of each kind a field takes on the
// field and expects the key the runtime loads: one part of a file with parts.
func TestFieldTakesEveryFile(t *testing.T) {
	const tileset = `{"name":"t","image":"box.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":2}`
	text := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	files := fstest.MapFS{
		"a.sheet.json":    text(`{"image":"box.png","frameW":8,"frameH":8}`),
		"a.atlas.json":    text(`{"frames":{"leaf":{"frame":{"x":0,"y":0,"w":8,"h":8}}},"meta":{"image":"box.png"}}`),
		"a.aseprite.json": text(fieldExport),
		"plain.json":      text(fieldExport),
		"data.json":       text(`{"a":1}`),
		"box.xml":         text(`<TextureAtlas imagePath="x.png"><SubTexture name="coin.png" x="0" y="0" width="8" height="8"/></TextureAtlas>`),
		"level.xml":       text(`<map/>`),
		"a.tsj":           text(tileset),
		"a.anim.json":     text(`{"version":1,"sheet":"a.aseprite.json"}`),
		"ui.ttf":          {Data: goregular.TTF},
		"music/cave.ogg":  text("not read"),
	}
	f := newFixtureFiles(t, files)
	f.recv(documentMsg(visual("visual-1", 0, 0)))
	f.host.take("error")
	for _, tt := range []struct{ field, path, want, err string }{
		{`"Sprite","ID"`, "a.atlas.json", "a.atlas.json#leaf", ""},
		{`"Sprite","ID"`, "a.aseprite.json", "a.aseprite.json#a 0", ""},
		{`"Sprite","ID"`, "a.tsj", "a.tsj#0", ""},
		{`"Sprite","ID"`, "box.xml", "box.xml#coin.png", ""},
		{`"Animator","Clip"`, "a.anim.json", "a.anim.json#run", ""},
		{`"Animator","Clip"`, "a.aseprite.json", "a.aseprite.json#run", ""},
		{`"Animator","Clip"`, "plain.json", "plain.json#run", ""},
		{`"Label","Font"`, "ui.ttf", "ui.ttf#16", ""},
		{`"SoundEmitter","Sound"`, "music/cave.ogg", "music/cave.ogg", ""},

		{`"Sprite","ID"`, "a.anim.json", "", "the field takes a sprite, the file is of kind anim"},
		{`"Sprite","ID"`, "a.sheet.json", "", "use a Tiled tileset"},
		{`"Sprite","ID"`, "data.json", "", "the field takes a sprite, the file is of no known kind"},
		{`"Sprite","ID"`, "level.xml", "", "the field takes a sprite, the file is of kind map"},
		{`"Sprite","ID"`, "gone.json", "", "file does not exist"},
	} {
		t.Run(tt.field+" "+tt.path, func(t *testing.T) {
			f.recv(`{"type":"assetField","id":"visual-1","field":[` + tt.field + `],"path":"` + tt.path + `"}`)
			got, errs := f.host.take("field"), f.host.take("error")
			if tt.err != "" {
				if len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), tt.err) {
					t.Errorf("errors %v, want %q", errs, tt.err)
				}
				return
			}
			if len(got) != 1 || got[0]["value"] != tt.want {
				t.Errorf("field = %v (errors %v), want %q", got, errs, tt.want)
			}
		})
	}
}
