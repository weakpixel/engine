package hostedit

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

const world = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
"layers":[{"id":"ground","kind":"tiles","tilesets":["t","u"]},{"id":"back","kind":"objects"}],
"tilesets":[{"id":"t","source":"t.tsj"},{"id":"u","source":"u.tsj"}],
"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":32,"y":32},
"layers":{"ground":{"width":2,"height":1,"tiles":[0,1]}},
"objects":[{"id":"hero","layer":"back","components":{"Transform":{"Pos":{"X":1,"Y":2}},"Sprite":{"ID":"old.png"}}}]}]}`

func run(t *testing.T, msg string) (string, bool, error) {
	t.Helper()
	next, handled, err := Apply([]byte(world), []byte(msg))
	return string(next), handled, err
}

func room(t *testing.T, text string) *worldfile.Room {
	t.Helper()
	if err := worldfile.Validate([]byte(text)); err != nil {
		t.Fatalf("not valid: %v\n%s", err, text)
	}
	f, _ := worldfile.Decode([]byte(text))
	r, err := f.Room("a")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestApply(t *testing.T) {
	for _, tc := range []struct {
		name, msg string
		check     func(t *testing.T, text string)
	}{
		{"roomMove", `{"type":"roomMove","room":"a","x":-16,"y":8}`, func(t *testing.T, text string) {
			if r := room(t, text); r.Position != (worldfile.Vec{X: -16, Y: 8}) {
				t.Errorf("position %v", r.Position)
			}
		}},
		{"roomCreate", `{"type":"roomCreate","room":"b","position":{"x":32,"y":0},"size":{"x":16,"y":16}}`, func(t *testing.T, text string) {
			room(t, text)
			f, _ := worldfile.Decode([]byte(text))
			if ref, ok := f.RoomRef("b"); !ok || ref.Position.X != 32 || ref.Size.Y != 16 {
				t.Errorf("room b %+v", ref)
			}
		}},
		{"roomResize", `{"type":"roomResize","room":"a","position":{"x":-8,"y":0},"size":{"x":40,"y":32},
			"layers":[{"layer":"ground","cellOrigin":{"x":1,"y":0}}],
			"edits":[{"id":"hero","component":"Transform","json":{"Pos":{"X":9,"Y":2}}}]}`, func(t *testing.T, text string) {
			r := room(t, text)
			if r.Position.X != -8 || r.Size.X != 40 || r.Layers["ground"].CellOrigin.X != 1 {
				t.Errorf("room %+v", r)
			}
			if !strings.Contains(string(r.Objects[0].Record), `"X":9`) {
				t.Errorf("hero %s", r.Objects[0].Record)
			}
		}},
		{"roomCamera", `{"type":"roomCamera","room":"a","x":12,"y":9.5}`, func(t *testing.T, text string) {
			if c := room(t, text).Camera; c == nil || *c.Anchor != (worldfile.Vec{X: 12, Y: 9.5}) {
				t.Errorf("camera %+v", c)
			}
		}},
		{"tiles", `{"type":"tiles","room":"a","layer":"ground","cells":[[0,{"set":"u","id":3}],[1,null]]}`, func(t *testing.T, text string) {
			if l := room(t, text).Layers["ground"]; l.Tiles[0] != (worldfile.Tile{Set: "u", ID: 3}) || !l.Tiles[1].Empty {
				t.Errorf("tiles %+v", l.Tiles)
			}
		}},
		{"tileLayerResize", `{"type":"tileLayerResize","room":"a","layer":"ground","cellOrigin":{"x":-1,"y":0},"width":3,"height":1,"tiles":[null,0,{"id":1,"flip":["horizontal"]}]}`, func(t *testing.T, text string) {
			l := room(t, text).Layers["ground"]
			if l.CellOrigin.X != -1 || l.Width != 3 || l.Tiles[2].Flip != worldfile.FlipHorizontal {
				t.Errorf("layer %+v", l)
			}
		}},
		{"edit", `{"type":"edit","room":"a","id":"hero","component":"Transform","json":{"Pos":{"X":5,"Y":6}}}`, func(t *testing.T, text string) {
			if !strings.Contains(string(room(t, text).Objects[0].Record), `"X":5`) {
				t.Errorf("text %s", text)
			}
		}},
		{"edit override {}", `{"type":"edit","room":"a","id":"hero","component":"Sprite","json":{},"override":true}`, func(t *testing.T, text string) {
			if strings.Contains(string(room(t, text).Objects[0].Record), "Sprite") {
				t.Errorf("the Sprite entry is left")
			}
		}},
		{"create", `{"type":"create","room":"a","object":{"id":"new","layer":"back","components":{"Transform":{}}}}`, func(t *testing.T, text string) {
			if r := room(t, text); len(r.Objects) != 2 || r.Objects[1].ID != "new" {
				t.Errorf("objects %+v", r.Objects)
			}
		}},
		{"field", `{"type":"field","room":"a","id":"hero","field":["Sprite","ID"],"value":"new.png"}`, func(t *testing.T, text string) {
			if !strings.Contains(string(room(t, text).Objects[0].Record), `"ID":"new.png"`) {
				t.Errorf("text %s", text)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, handled, err := run(t, tc.msg)
			if err != nil || !handled {
				t.Fatalf("handled %v, err %v", handled, err)
			}
			tc.check(t, text)
		})
	}
}

func TestApplyNotHandled(t *testing.T) {
	for _, msg := range []string{
		`{"type":"selection","ids":["a"]}`,
		`{"type":"edit","id":"hero","component":"Transform","json":{}}`, // a level's edit: no room
		`{"type":"create","object":{"id":"x"}}`,
		`{"type":"createAll","objects":[{"id":"x"}]}`,
		`{"type":"field","id":"hero","field":["A"],"value":"x"}`,
		`{"type":"roomTool","tool":"select"}`,
		`{"type":"roomOpen","room":"start"}`, // opens a view, changes no text
	} {
		next, handled, err := run(t, msg)
		if handled || err != nil || next != "" {
			t.Errorf("%s: handled %v, err %v, text %q", msg, handled, err, next)
		}
	}
}

func TestApplyErrors(t *testing.T) {
	for msg, want := range map[string]string{
		`{"type":"roomMove","room":"nope","x":0,"y":0}`:                                  "no room",
		`{"type":"roomCreate","room":"a","position":{"x":0,"y":0},"size":{"x":1,"y":1}}`: "already has a room",
		`{"type":"tiles","room":"a","layer":"ground","cells":[[5,1]]}`:                   "outside",
		`{"type":"tiles","room":"a","layer":"ground","cells":[["x",1]]}`:                 "cell 0",
		`{"type":"edit","room":"a","id":"nobody","component":"Transform","json":{}}`:     "no object",
		`{"type":"roomMove","room":"a","x":"left"}`:                                      "roomMove",
		`{"type":"create","room":"a"}`:                                                   "no object",
		`{"type":"createAll","room":"a"}`:                                                "no objects",
	} {
		next, handled, err := run(t, msg)
		if !handled || next != "" || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: handled %v, text %q, err %v; want an error with %q", msg, handled, next, err, want)
		}
	}
	if _, _, err := Apply([]byte(world), []byte(`{`)); err == nil {
		t.Error("a broken message was accepted")
	}
}
