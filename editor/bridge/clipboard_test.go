package bridge

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// pointAt moves the mouse to the world position p without a button.
func pointAt(f *fixture, p gfx.Vec2) {
	at := f.e.Camera().WorldToScreen(p, image.Pt(320, 180))
	f.src.Frame.Mouse.X, f.src.Frame.Mouse.Y = at.X, at.Y
	f.recv(`{"type":"status"}`) // a tick
}

// copyClip copies the objects ids and returns the "paste" message for them.
func copyClip(t *testing.T, f *fixture, ids ...string) string {
	t.Helper()
	f.recv(jsonText(map[string]any{"type": "copy", "ids": ids}))
	got := f.host.take("copied")
	if len(got) != 1 {
		t.Fatalf("copied = %v (errors %v)", got, f.host.take("error"))
	}
	return jsonText(map[string]any{"type": "paste", "clip": got[0]["clip"]})
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// pasted sends msg and returns the objects of the answer.
func pasted(t *testing.T, f *fixture, msg string) []worldfile.Object {
	t.Helper()
	f.recv(msg)
	got := f.host.take("createAll")
	if len(got) != 1 {
		t.Fatalf("createAll = %v (errors %v)", got, f.host.take("error"))
	}
	var out []worldfile.Object
	if err := json.Unmarshal([]byte(jsonText(got[0]["objects"])), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// comps are the parts of an object's components the tests look at.
type comps struct {
	Transform struct {
		Pos, Scale gfx.Vec2
		Rot        float32
	}
	Parent *struct {
		Entity string
		Local  struct{ Pos, Scale gfx.Vec2 }
	}
	Script struct {
		Refs map[string]*string
	}
}

func compsOf(t *testing.T, o worldfile.Object) comps {
	t.Helper()
	var rec struct{ Components comps }
	if err := json.Unmarshal(o.Record, &rec); err != nil {
		t.Fatal(err)
	}
	return rec.Components
}

// child is an object attached to parent at (x, y).
func child(id, layer, parent string, x, y float32) string {
	return fmt.Sprintf(`{"id":%q,"layer":%q,"components":{"Transform":{},"Parent":{"Entity":%q,"Local":{"Pos":{"X":%g,"Y":%g}}}}}`, id, layer, parent, x, y)
}

func roomWith(t *testing.T, objects ...string) (*fixture, string) {
	t.Helper()
	f := worldFixture(t, "w.world.json#start")
	text := bridgeWorld(`{"x":80,"y":0}`, objects...)
	f.recv(textMsg("document", "", text))
	settleWorld(t, f)
	if errs := f.host.take("error"); len(errs) > 0 {
		t.Fatal(errs)
	}
	return f, text
}

// TestPasteAtMouse: the object closest to the middle goes to the mouse, by the
// snap mode, and the others keep their distance.
func TestPasteAtMouse(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		ctrl           bool
		want           gfx.Vec2 // of the first object, in the room
	}{
		{name: "pixel", want: gfx.Vec2{X: 21, Y: 11}},
		{name: "held keys do not count", ctrl: true, want: gfx.Vec2{X: 21, Y: 11}},
		{name: "grid", settings: `{"type":"settings","snap":"grid"}`, want: gfx.Vec2{X: 24, Y: 8}},
		{name: "free", settings: `{"type":"settings","snap":"free"}`, want: gfx.Vec2{X: 21.25, Y: 11.25}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := roomWith(t, worldRecord("box", "actors", 3, 4), worldRecord("box-7", "actors", 13, 4))
			if tc.settings != "" {
				f.recv(tc.settings)
			}
			msg := copyClip(t, f, "box", "box-7")
			if tc.ctrl {
				f.src.Frame.Keys.Set(input.KeyControlLeft)
			}
			pointAt(f, gfx.Vec2{X: 101.25, Y: 11.25})
			got := pasted(t, f, msg)
			if len(got) != 2 || got[0].ID != "box-1" || got[1].ID != "box-2" || got[0].Layer != "actors" {
				t.Fatalf("pasted %+v", got)
			}
			a, b := compsOf(t, got[0]).Transform.Pos, compsOf(t, got[1]).Transform.Pos
			if a != tc.want || b != tc.want.Add(gfx.Vec2{X: 10}) {
				t.Errorf("at %v and %v, want %v", a, b, tc.want)
			}
		})
	}
}

// TestPasteOutsideView: with the mouse outside, a paste goes to the middle.
func TestPasteOutsideView(t *testing.T) {
	f, _ := roomWith(t, worldRecord("box", "actors", 3, 4))
	f.e.Camera().Pos = gfx.Vec2{X: 120, Y: 20}
	f.recv(`{"type":"status"}`)
	f.b.SetPointerInView(false)
	if got := pasted(t, f, copyClip(t, f, "box")); compsOf(t, got[0]).Transform.Pos != (gfx.Vec2{X: 40, Y: 20}) {
		t.Errorf("pasted %s", got[0].Record)
	}
}

// TestPasteRoundTrip: a paste is one message, its echo changes nothing more,
// and a second paste at the same place does not hide the first.
func TestPasteRoundTrip(t *testing.T) {
	f, text := roomWith(t, worldRecord("box", "back", 3, 4), child("lid", "back", "box", 0, -4))
	msg := copyClip(t, f, "box")
	pointAt(f, gfx.Vec2{X: 100, Y: 12})
	next := roundTrip(t, f, text, "createAll", func() { f.recv(msg) })
	again := pasted(t, f, msg)
	if len(again) != 2 || again[0].ID != "box-2" || again[1].ID != "lid-2" {
		t.Fatalf("pasted %+v", again)
	}
	if p := compsOf(t, again[0]).Transform.Pos; p != (gfx.Vec2{X: 28, Y: 20}) {
		t.Errorf("the second paste is at %v, want a cell further", p)
	}
	// The host has not answered: another paste takes other ids.
	if third := pasted(t, f, msg); third[0].ID != "box-3" {
		t.Errorf("the third paste has the id %s", third[0].ID)
	}
	// Undo gives the ids back.
	f.recv(textMsg("document", "", text))
	f.recv(textMsg("document", "", next))
	if err := worldfile.Validate([]byte(next)); err != nil {
		t.Error(err)
	}
}

// TestPasteReferences: references follow the copies, stay to an object of the
// same room, and are emptied elsewhere.
func TestPasteReferences(t *testing.T) {
	door := `{"id":"door","layer":"actors","components":{"Transform":{"Pos":{"X":5,"Y":5}},"Script":{"Refs":{"Key":"key","Boss":"boss"}}}}`
	f, text := roomWith(t, door, worldRecord("key", "actors", 9, 5), worldRecord("boss", "fx", 30, 20), child("hat", "fx", "boss", 2, 0))
	refs := func(o worldfile.Object) string {
		r := compsOf(t, o).Script.Refs
		name := func(p *string) string {
			if p == nil {
				return "none"
			}
			return *p
		}
		return name(r["Key"]) + " " + name(r["Boss"])
	}
	msg := copyClip(t, f, "door", "key", "hat")
	got := pasted(t, f, msg)
	if r := refs(got[0]); r != "key-1 boss" {
		t.Errorf("in the same room the door names %q", r)
	}
	hat := compsOf(t, got[2])
	if hat.Parent == nil || hat.Parent.Entity != "boss" {
		t.Errorf("the hat lost its boss: %s", got[2].Record)
	}

	f.recv(textMsg("open", "w.world.json#loft", text))
	settleWorld(t, f)
	got = pasted(t, f, msg)
	if r := refs(got[0]); r != "key-1 none" {
		t.Errorf("in another room the door names %q", r)
	}
	hat = compsOf(t, got[2])
	key := compsOf(t, got[1]).Transform.Pos
	if hat.Parent != nil || hat.Transform.Pos.Sub(key) != (gfx.Vec2{X: 23, Y: 15}) {
		t.Errorf("the hat should stand alone at its place: %s", got[2].Record)
	}
}

// TestDuplicate: a cell right and down of the original, with an attached
// object that keeps its parent.
func TestDuplicate(t *testing.T) {
	f, _ := roomWith(t, worldRecord("box", "actors", 3, 4), child("lid", "actors", "box", 1, 2))
	got := pasted(t, f, `{"type":"duplicate","ids":["box"]}`)
	if len(got) != 2 || compsOf(t, got[0]).Transform.Pos != (gfx.Vec2{X: 11, Y: 12}) {
		t.Fatalf("duplicate %+v", got)
	}
	if p := compsOf(t, got[1]).Parent; p == nil || p.Entity != "box-1" || p.Local.Pos != (gfx.Vec2{X: 1, Y: 2}) {
		t.Errorf("the copied lid: %s", got[1].Record)
	}
	got = pasted(t, f, `{"type":"duplicate","ids":["lid"]}`)
	if p := compsOf(t, got[0]).Parent; len(got) != 1 || p == nil || p.Entity != "box" || p.Local.Pos != (gfx.Vec2{X: 9, Y: 10}) {
		t.Errorf("the duplicated lid: %s", got[0].Record)
	}
}

const (
	lampPrefab = `{"objects":[{"id":"lamp","components":{"Transform":{},"Sprite":{"ID":"box.png"}}},{"id":"glow","components":{"Transform":{},"Parent":{"Entity":"lamp"}}}]}`
	nestPrefab = `{"objects":[{"id":"nest","components":{"Transform":{}}},{"id":"crate","prefab":"crate.prefab.json","components":{"Parent":{"Entity":"nest"}}}]}`
	crateFile  = `{"objects":[{"id":"crate","components":{"Transform":{}}}]}`
)

// TestCopyInstance: a part copies its instance, with its overrides.
func TestCopyInstance(t *testing.T) {
	f := worldFixtureWith(t, "w.world.json#start", fstest.MapFS{"lamp.prefab.json": {Data: []byte(lampPrefab)}})
	lamp := `{"id":"lamp","layer":"fx","prefab":"lamp.prefab.json","components":{"Transform":{"Pos":{"X":8,"Y":8}}},"children":{"glow":{"Transform":{"Rot":1}}}}`
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`, lamp)))
	settleWorld(t, f)
	pointAt(f, gfx.Vec2{X: 30, Y: 10})
	got := pasted(t, f, copyClip(t, f, "lamp/glow"))
	if len(got) != 1 || got[0].ID != "lamp-1" || got[0].Prefab != "lamp.prefab.json" || got[0].Layer != "fx" ||
		compsOf(t, got[0]).Transform.Pos != (gfx.Vec2{X: 30, Y: 10}) || !strings.Contains(string(got[0].Record), `"children":{"glow"`) {
		t.Errorf("pasted %+v %s", got, got[0].Record)
	}
}

// TestPasteBetweenRoomAndPrefab: an object pasted into a prefab hangs on the
// root, and one of a prefab stands alone on the current layer of a room.
func TestPasteBetweenRoomAndPrefab(t *testing.T) {
	room, _ := roomWith(t, worldRecord("box", "back", 3, 4))
	stage := newFixtureConfig(t, editor.Config{Path: "crate.prefab.json", Stage: &editor.Stage{}}, fstest.MapFS{})
	stage.recv(documentMsg(visual("crate", 0, 0)))
	pointAt(stage, gfx.Vec2{X: 6, Y: 7})
	got := pasted(t, stage, copyClip(t, room, "box"))
	if p := compsOf(t, got[0]).Parent; p == nil || p.Entity != "crate" || p.Local.Pos != (gfx.Vec2{X: 6, Y: 7}) || got[0].Layer != "" {
		t.Errorf("in the prefab: %+v %s", got[0], got[0].Record)
	}

	// The root of the prefab, into the prefab itself and into the room.
	msg := copyClip(t, stage, "crate")
	if p := compsOf(t, pasted(t, stage, msg)[0]).Parent; p == nil || p.Entity != "crate" {
		t.Errorf("the copied root has the parent %+v", p)
	}
	room.recv(`{"type":"settings","band":"fx"}`)
	pointAt(room, gfx.Vec2{X: 90, Y: 9})
	got = pasted(t, room, msg)
	if c := compsOf(t, got[0]); c.Parent != nil || got[0].Layer != "fx" || c.Transform.Pos != (gfx.Vec2{X: 10, Y: 9}) {
		t.Errorf("in the room: %+v %s", got[0], got[0].Record)
	}
}

// TestPasteRefused: nothing is sent but an error.
func TestPasteRefused(t *testing.T) {
	files := fstest.MapFS{"nest.prefab.json": {Data: []byte(nestPrefab)}, "crate.prefab.json": {Data: []byte(crateFile)}}
	stage := newFixtureConfig(t, editor.Config{Path: "crate.prefab.json", Stage: &editor.Stage{}}, files)
	stage.recv(documentMsg(visual("crate", 0, 0)))
	overview := worldFixture(t, "w.world.json")
	overview.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	playing, _ := roomWith(t, worldRecord("box", "back", 3, 4))
	playing.recv(`{"type":"play"}`)

	clip := func(record string) string {
		return `{"type":"paste","clip":{"from":"x","objects":[` + record + `]}}`
	}
	nest := clip(`{"id":"nest","prefab":"nest.prefab.json","record":{"id":"nest","prefab":"nest.prefab.json"}}`)
	box := clip(`{"id":"box","record":{"id":"box","components":{"Transform":{}}},"place":{"pos":{"X":1,"Y":1},"scale":{"X":1,"Y":1}}}`)
	for _, tc := range []struct {
		name string
		f    *fixture
		msg  string
		want string
	}{
		{"cycle", stage, nest, "prefab cycle"},
		{"missing prefab", stage, strings.ReplaceAll(nest, "nest.prefab", "gone.prefab"), "gone.prefab.json"},
		{"bad record", stage, clip(`{"id":"box","record":[1]}`), `the copy of "box"`},
		{"no clip", stage, `{"type":"paste"}`, "no clip"},
		{"overview", overview, box, "open a room"},
		{"play", playing, box, "stop Play"},
		{"copy in play", playing, `{"type":"copy","ids":["box"]}`, "stop Play"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.f.host.sent = nil
			tc.f.recv(tc.msg)
			errs := tc.f.host.take("error")
			if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs), tc.want) || len(tc.f.host.take("createAll")) > 0 {
				t.Errorf("errors %v, want %q", errs, tc.want)
			}
		})
	}
	stage.host.sent = nil
	stage.recv(`{"type":"copy","ids":["nobody"]}`)
	if got := stage.host.take("copied"); len(got) != 0 {
		t.Errorf("copied nothing: %v", got)
	}
}

// TestPasteOnScreenLayer: a screen layer has positions in pixels of the
// screen, wherever the room is.
func TestPasteOnScreenLayer(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	text := strings.Replace(bridgeWorld(`{"x":80,"y":0}`, worldRecord("bar", "fx", 10, 12)), `"id":"fx","kind":"objects"`, `"id":"fx","kind":"objects","screen":true`, 1)
	f.recv(textMsg("document", "", text))
	settleWorld(t, f)
	msg := copyClip(t, f, "bar")
	pointAt(f, gfx.Vec2{X: 100, Y: 10})
	want := f.b.ScreenPos(gfx.Vec2{X: 100, Y: 10})
	got := compsOf(t, pasted(t, f, msg)[0]).Transform.Pos
	if got.Sub(want).Len() > 0.8 || got.X != float32(int(got.X)) || got.Y != float32(int(got.Y)) {
		t.Errorf("at %v, want whole pixels at %v", got, want)
	}
}

// "at" places what a menu makes where the menu was opened, wherever the mouse
// is now.
func TestAtAPosition(t *testing.T) {
	f, _ := roomWith(t, `{"id":"hero","layer":"actors","components":{"Transform":{"Pos":{"X":8,"Y":8}}}}`)
	pointAt(f, gfx.Vec2{})
	want := gfx.Vec2{X: 24, Y: 16}
	at := f.b.Engine().LogicalToWindow(f.e.Camera().WorldToScreen(want.Add(gfx.Vec2{X: 80}), image.Pt(320, 180)))
	where := fmt.Sprintf(`"at":{"x":%v,"y":%v}`, at.X, at.Y)

	f.recv(`{"type":"create",` + where + `}`)
	got := f.host.take("create")
	if len(got) != 1 {
		t.Fatalf("create = %v (errors %v)", got, f.host.take("error"))
	}
	var o worldfile.Object
	if err := json.Unmarshal([]byte(jsonText(got[0]["object"])), &o); err != nil {
		t.Fatal(err)
	}
	if p := compsOf(t, o).Transform.Pos; p != want {
		t.Errorf("created at %v, want %v", p, want)
	}

	paste := copyClip(t, f, "hero")
	objs := pasted(t, f, strings.TrimSuffix(paste, "}")+","+where+"}")
	if p := compsOf(t, objs[0]).Transform.Pos; p != want {
		t.Errorf("pasted at %v, want %v", p, want)
	}
}
