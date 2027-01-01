package bridge

import (
	"encoding/json"
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge/hostedit"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/support/worldedit"
)

// edits are the game → host messages that ask the host to change the text.
var editTypes = map[string]bool{
	"roomMove": true, "roomCreate": true, "roomResize": true, "roomCamera": true, "tiles": true, "tileLayerResize": true,
	"edit": true, "create": true, "field": true,
}

// roundTrip fires an event, takes the one edit message it sends, applies it
// to text with hostedit as a host does, and sends the result back as the
// next "document". The game counts its own message as applied, so the echo
// must change nothing more: no edit message goes out and the document
// applies without an error. It returns the new text.
func roundTrip(t *testing.T, f *fixture, text, typ string, fire func()) string {
	t.Helper()
	f.host.sent = nil
	fire()
	msgs := f.host.take(typ)
	if len(msgs) != 1 {
		t.Fatalf("%d %q messages, want 1", len(msgs), typ)
	}
	raw, err := json.Marshal(msgs[0])
	if err != nil {
		t.Fatal(err)
	}
	next, handled, err := hostedit.Apply([]byte(text), raw)
	if err != nil || !handled {
		t.Fatalf("hostedit.Apply(%s): handled %v, err %v", raw, handled, err)
	}
	if string(next) == text {
		t.Fatalf("%s changed nothing", raw)
	}
	if err := worldfile.Validate(next); err != nil {
		t.Fatalf("the result is not valid: %v", err)
	}
	f.host.sent = nil
	f.recv(textMsg("document", "", string(next)))
	settleWorld(t, f)
	for _, m := range f.host.sent {
		switch {
		case editTypes[m["type"].(string)]:
			t.Errorf("the echo of %q sent %v", typ, m)
		case m["type"] == "applied" && m["error"] != "" && m["error"] != nil:
			t.Errorf("the echo of %q: applied with an error: %v", typ, m["error"])
		case m["type"] == "error":
			t.Errorf("the echo of %q: error %v", typ, m)
		}
	}
	return string(next)
}

// TestWorldRoundTrip: every world edit message of the game, written by
// hostedit.Apply, comes back as a document the game accepts without sending
// anything again.
func TestWorldRoundTrip(t *testing.T) {
	overview := func(t *testing.T) (*fixture, string) {
		f := worldFixture(t, "w.world.json")
		text := bridgeWorld(`{"x":-64,"y":32}`, worldRecord("hero", "actors", 10, 4))
		f.recv(textMsg("document", "", text))
		settleWorld(t, f)
		return f, text
	}
	room := func(t *testing.T) (*fixture, string) {
		f := worldFixture(t, "w.world.json#start")
		text := bridgeWorld(`{"x":0,"y":0}`, worldRecord("hero", "actors", 10, 4))
		f.recv(textMsg("document", "", text))
		settleWorld(t, f)
		return f, text
	}
	rooms := func(t *testing.T, text string) []worldfile.RoomRef {
		f, err := worldfile.Decode([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return f.Rooms
	}

	t.Run("roomMove", func(t *testing.T) {
		f, text := overview(t)
		next := roundTrip(t, f, text, "roomMove", func() { f.b.event(editor.RoomMove{Room: "start", X: -32, Y: 16}) })
		if p := rooms(t, next)[0].Position; p != (worldfile.Vec{X: -32, Y: 16}) {
			t.Errorf("position %v", p)
		}
		if r := f.b.Rooms(); r[0].Position != (gfx.Vec2{X: -32, Y: 16}) {
			t.Errorf("the game shows %v", r[0].Position)
		}
	})
	t.Run("roomsMove", func(t *testing.T) {
		f, text := overview(t)
		next := roundTrip(t, f, text, "roomsMove", func() {
			f.b.event(editor.RoomsMove{Moves: []editor.RoomMove{{Room: "start", X: -32, Y: 16}, {Room: "loft", X: 48, Y: -16}}})
		})
		for i, want := range []worldfile.Vec{{X: -32, Y: 16}, {X: 48, Y: -16}} {
			if p := rooms(t, next)[i].Position; p != want {
				t.Errorf("room %d at %v, want %v", i, p, want)
			}
		}
	})
	t.Run("roomCreate", func(t *testing.T) {
		f, text := overview(t)
		next := roundTrip(t, f, text, "roomCreate", func() {
			f.b.event(editor.RoomCreate{Room: "room-1", Position: gfx.Vec2{X: 96, Y: 8}, Size: gfx.Vec2{X: 48, Y: 32}})
		})
		if got := rooms(t, next); len(got) != 3 || got[2].ID != "room-1" {
			t.Errorf("rooms %+v", got)
		}
	})
	t.Run("roomsCopy", func(t *testing.T) {
		f, text := overview(t)
		next := roundTrip(t, f, text, "roomsCopy", func() { f.recv(`{"type":"duplicateRooms","rooms":["start","loft"]}`) })
		got := rooms(t, next)
		if len(got) != 4 || got[2].ID != "start-1" || got[3].ID != "loft-1" {
			t.Fatalf("rooms %+v", got)
		}
		if shown := f.b.Rooms(); len(shown) != 4 || float64(shown[2].Position.X) != got[2].Position.X {
			t.Errorf("the game shows %+v", shown)
		}
	})
	t.Run("roomResize", func(t *testing.T) {
		f, text := overview(t)
		next := roundTrip(t, f, text, "roomResize", func() {
			f.b.event(editor.RoomResize{Room: "start", Position: gfx.Vec2{X: -80, Y: 32}, Size: gfx.Vec2{X: 80, Y: 32},
				Layers: []worldedit.LayerShift{{Layer: "ground", CellOrigin: worldfile.Point{X: 2}}},
				Edits:  []editor.Edit{{ID: "hero", Component: "Transform", JSON: json.RawMessage(`{"Pos":{"X":26,"Y":4}}`)}}})
		})
		if r := f.b.Rooms(); r[0].Size != (gfx.Vec2{X: 80, Y: 32}) || r[0].Position.X != -80 {
			t.Errorf("the game shows %+v", r[0])
		}
		_ = next
	})
	t.Run("roomCamera", func(t *testing.T) {
		f, text := room(t)
		text = strings.Replace(text, `"id":"start",`, `"id":"start","camera":{"mode":"static"},`, 1)
		f.recv(textMsg("document", "", text))
		settleWorld(t, f)
		f.recv(`{"type":"settings","roomCamera":true}`)
		next := roundTrip(t, f, text, "roomCamera", func() { f.b.event(editor.RoomCamera{Room: "start", At: gfx.Vec2{X: 12, Y: 9}}) })
		wf, err := worldfile.Decode([]byte(next))
		if err != nil {
			t.Fatal(err)
		}
		r, err := wf.Room("start")
		if err != nil || r.Camera.Mode != "static" || *r.Camera.Anchor != (worldfile.Vec{X: 12, Y: 9}) {
			t.Errorf("camera %+v, %v", r.Camera, err)
		}
	})
	t.Run("tiles", func(t *testing.T) {
		f, text := room(t)
		roundTrip(t, f, text, "tiles", func() {
			f.b.event(editor.Tiles{Room: "start", Layer: "ground", Cells: []editor.TileCell{{Index: 0, Tile: worldfile.Tile{ID: 3}}, {Index: 1, Tile: worldfile.Tile{Empty: true}}}})
		})
	})
	t.Run("fill", func(t *testing.T) {
		f, text := room(t)
		f.recv(`{"type":"settings","brush":{"tool":"fill","layer":"ground","stamp":{"width":2,"height":1,"tiles":[2,3]}}}`)
		next := roundTrip(t, f, text, "tileLayerResize", func() { clickAt(f, 60, 20) })
		var c worldfile.RoomLayer
		wf, err := worldfile.Decode([]byte(next))
		if err != nil {
			t.Fatal(err)
		}
		r, err := wf.Room("start")
		if err != nil {
			t.Fatal(err)
		}
		if c = r.Layers["ground"]; c.Width != 8 || c.Height != 4 || c.Tiles[0].ID != 0 || c.Tiles[31].ID != 3 {
			t.Errorf("filled layer %+v", c)
		}
	})
	t.Run("move selected tiles", func(t *testing.T) {
		f, text := room(t)
		f.recv(`{"type":"settings","brush":{"tool":"select","layer":"ground"}}`)
		f.recv(`{"type":"tileSelection","command":"all"}`)
		if msg := f.host.take("tileSelection"); len(msg) != 1 || msg[0]["cells"] != 32.0 {
			t.Fatalf("selected %v", msg)
		}
		next := roundTrip(t, f, text, "tileLayerResize", func() { dragAt(f, gfx.Vec2{X: 4, Y: 4}, gfx.Vec2{X: 12, Y: 12}) })
		if !strings.Contains(next, `"height":2`) && !strings.Contains(next, `"height": 2`) {
			t.Errorf("moved a row down: %s", next)
		}
		roundTrip(t, f, next, "tiles", func() { f.recv(`{"type":"tileSelection","command":"delete"}`) })
		f.recv(`{"type":"tileSelection","command":"paste"}`)
		if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "bridge: tileSelection: ") {
			t.Errorf("a bad command answered %v", errs)
		}
	})
	t.Run("tileLayerResize", func(t *testing.T) {
		f, text := room(t)
		roundTrip(t, f, text, "tileLayerResize", func() {
			f.b.event(editor.TileLayerResize{Room: "start", Layer: "ground", CellOrigin: image.Pt(-1, 0), Width: 3, Height: 1,
				Tiles: []worldfile.Tile{{Empty: true}, {ID: 0}, {ID: 1}}})
		})
	})
	t.Run("edit", func(t *testing.T) {
		f, text := room(t)
		roundTrip(t, f, text, "edit", func() {
			f.b.event(editor.Edit{ID: "hero", Component: editor.TransformKey, JSON: json.RawMessage(`{"Pos":{"X":12,"Y":0}}`)})
		})
	})
	t.Run("create", func(t *testing.T) {
		f, text := room(t)
		f.recv(`{"type":"camera","x":4,"y":8,"zoom":1}`)
		roundTrip(t, f, text, "create", func() { f.recv(`{"type":"create"}`) })
	})
	t.Run("field", func(t *testing.T) {
		f, text := room(t)
		roundTrip(t, f, text, "field", func() {
			f.recv(`{"type":"assetField","id":"hero","field":["Sprite","ID"],"path":"t.png"}`)
		})
	})
}

// clickAt clicks the left button at the world position (x, y).
func clickAt(f *fixture, x, y float32) { dragAt(f, gfx.Vec2{X: x, Y: y}) }

// dragAt presses the left button at the world points in turn and releases it
// at the last one.
func dragAt(f *fixture, points ...gfx.Vec2) {
	for _, w := range points {
		p := f.e.Camera().WorldToScreen(w, image.Pt(320, 180))
		f.src.Frame.Mouse = input.MouseFrame{X: p.X, Y: p.Y}
		f.src.Frame.Mouse.SetDown(input.MouseLeft, true)
		f.recv(`{"type":"status"}`) // a tick
	}
	f.src.Frame.Mouse.SetDown(input.MouseLeft, false)
	f.recv(`{"type":"status"}`) // a tick
}
