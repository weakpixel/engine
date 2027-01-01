package bridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script"
)

// fakeHost is the Transport of the tests: it records what the game sent.
type fakeHost struct{ sent []map[string]any }

func (h *fakeHost) Send(msg []byte) {
	var m map[string]any
	if err := json.Unmarshal(msg, &m); err != nil {
		panic(err)
	}
	h.sent = append(h.sent, m)
}

// take returns and forgets the messages of type typ.
func (h *fakeHost) take(typ string) []map[string]any {
	var out, rest []map[string]any
	for _, m := range h.sent {
		if m["type"] == typ {
			out = append(out, m)
		} else {
			rest = append(rest, m)
		}
	}
	h.sent = rest
	return out
}

type fixture struct {
	t    *testing.T
	e    *game.Engine
	b    *Bridge
	host *fakeHost
	src  *input.ManualSource
}

func newFixture(t *testing.T) *fixture { return newFixtureFiles(t, fstest.MapFS{}) }

// newFixtureFiles is newFixture with files added to the game's FS (which
// has box.png).
func newFixtureFiles(t *testing.T, files fstest.MapFS) *fixture {
	return newFixtureConfig(t, editor.Config{Path: "test.prefab.json"}, files)
}

// newFixtureConfig is newFixtureFiles with the session's configuration.
func newFixtureConfig(t *testing.T, cfg editor.Config, files fstest.MapFS) *fixture {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		t.Fatal(err)
	}
	files["box.png"] = &fstest.MapFile{Data: buf.Bytes()}
	f := &fixture{t: t, host: &fakeHost{}, src: &input.ManualSource{}}
	f.b = New(cfg, f.host)
	f.e = game.New(game.Config{
		NoAudio: true, InlineAssets: true, Width: 320, Height: 180, Tool: f.b,
		FS:    files,
		Input: game.InputConfig{Source: f.src},
	})
	t.Cleanup(f.e.Close)
	return f
}

// recv queues a message from the host and runs one tick to handle it.
func (f *fixture) recv(msg string) {
	f.t.Helper()
	f.b.Receive([]byte(msg))
	if err := f.e.Update(); err != nil {
		f.t.Fatal(err)
	}
}

func visual(id string, x, y float32) string {
	return fmt.Sprintf(`{"id":%q,"components":{`+
		`"Transform":{"Pos":{"X":%g,"Y":%g},"Rot":0,"Scale":{"X":1,"Y":1}},`+
		`"Sprite":{"ID":"box.png","Layer":0,"Origin":{"X":0,"Y":0},"FlipX":false,"FlipY":false,"Tint":"#00000000","Blend":0,"Hidden":false}}}`,
		id, x, y)
}

// documentMsg is a "document" message holding objs.
func documentMsg(objs ...string) string {
	text := `{"objects":[` + strings.Join(objs, ",") + `]}`
	msg, _ := json.Marshal(map[string]string{"type": "document", "text": text})
	return string(msg)
}

func TestReadyAndDocument(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("a", 1, 2)))

	ready := f.host.take("ready")
	if len(ready) != 1 || ready[0]["version"] != float64(Version) {
		t.Fatalf("ready = %v", ready)
	}
	if _, ok := ready[0]["schemas"]; ok {
		t.Error("ready still sends object classes")
	}
	var caps []string
	for _, c := range ready[0]["capabilities"].([]any) {
		caps = append(caps, c.(string))
	}
	if want := []string{"collision.categories", "edit.clipboard", "edit.context-menu", "game.post", "layer-effects.toggle", "object.parallax-panel", "screenshot.capture", "scripts.params", "scripts.toggle", "stage.play", "world.effect-from", "world.image-scroll", "world.layer-chunks", "world.layer-glow", "world.layer-hidden", "world.one-way-tiles", "world.room-camera", "world.room-copy", "world.room-effects", "world.room-multi-select", "world.room-own-effects", "world.rooms", "world.screen-layers", "world.tile-selection", "world.tile-tools", "world.transitions"}; !slices.Equal(caps, want) {
		t.Errorf("ready capabilities = %v, want %v", caps, want)
	}
	if !slices.IsSorted(Capabilities) {
		t.Errorf("Capabilities %v are not sorted", Capabilities)
	}
	var comps []string
	for _, c := range ready[0]["components"].([]any) {
		c := c.(map[string]any)
		g, _ := c["group"].(string)
		comps = append(comps, god.ComponentKey(g, c["name"].(string)))
	}
	if !slices.Contains(comps, "Transform") || !slices.IsSorted(comps) {
		t.Errorf("components %v lack Transform or are not sorted", comps)
	}
	if ready[0]["assetKinds"].(map[string]any)[".png"] != "sprite" {
		t.Errorf("assetKinds %v", ready[0]["assetKinds"])
	}

	fieldFiles := ready[0]["fieldFiles"].(map[string]any)
	for field, suffix := range map[string]string{"sound": ".ogg", "music": ".ogg", "sprite": ".tsj", "clip": ".ase.json", "font": ".otf", "script": ".gs"} {
		if !slices.Contains(fieldFiles[field].([]any), any(suffix)) {
			t.Errorf("fieldFiles[%s] = %v, want %s in it", field, fieldFiles[field], suffix)
		}
	}

	if applied := f.host.take("applied"); len(applied) != 1 || applied[0]["error"] != "" {
		t.Fatalf("applied = %v", applied)
	}
	objs := f.host.take("objects")
	if len(objs) == 0 {
		t.Fatal("no objects message")
	}
	last := objs[len(objs)-1]["objects"].([]any)
	if len(last) != 1 || last[0].(map[string]any)["id"] != "a" {
		t.Fatalf("objects %v", last)
	}

	// An invalid version is reported and changes nothing; the next valid
	// one applies.
	f.recv(documentMsg(`{"id":"a","components":{"Nope":{}}}`))
	if applied := f.host.take("applied"); len(applied) != 1 || !strings.Contains(applied[0]["error"].(string), "component Nope is not registered") {
		t.Fatalf("applied = %v", applied)
	}
	f.recv(documentMsg(visual("a", 5, 6)))
	en, _ := f.b.Entity("a")
	if pos := ecs.GetComp[gfx.Transform](f.e.World(), en).Pos; pos != (gfx.Vec2{X: 5, Y: 6}) {
		t.Errorf("a at %v", pos)
	}
}

// TestOpenSwitchesFile: "open" after "document" replaces the document (new
// path, new objects, Play stopped, selection cleared) and is answered like
// a document; later documents apply to the new document.
func TestOpenSwitchesFile(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("a", 0, 0)))
	f.recv(`{"type":"select","ids":["a"]}`)
	f.recv(`{"type":"play"}`)
	f.host.sent = nil

	text := `{"objects":[` + visual("b", 10, 0) + `]}`
	msg, _ := json.Marshal(map[string]string{"type": "open", "path": "b.prefab.json", "text": text})
	f.recv(string(msg))
	if applied := f.host.take("applied"); len(applied) != 1 || applied[0]["error"] != "" {
		t.Fatalf("applied = %v", applied)
	}
	objs := f.host.take("objects")
	if len(objs) != 1 {
		t.Fatalf("objects messages %v", objs)
	}
	if list := objs[0]["objects"].([]any); len(list) != 1 || list[0].(map[string]any)["id"] != "b" {
		t.Errorf("objects %v", list)
	}
	if modes := f.host.take("mode"); len(modes) != 1 || modes[0]["play"] != false {
		t.Errorf("modes %v", modes)
	}
	if sel := f.host.take("selection"); len(sel) != 1 || len(sel[0]["ids"].([]any)) != 0 {
		t.Errorf("selection %v", sel)
	}
	if f.b.Playing() || f.b.Document().Path() != "b.prefab.json" {
		t.Errorf("playing %v, path %q", f.b.Playing(), f.b.Document().Path())
	}

	f.recv(documentMsg(visual("b", 20, 0)))
	en, _ := f.b.Entity("b")
	if pos := ecs.GetComp[gfx.Transform](f.e.World(), en).Pos; pos != (gfx.Vec2{X: 20}) {
		t.Errorf("b at %v after a document", pos)
	}
	f.host.sent = nil

	f.recv(`{"type":"open","path":"c.prefab.json","text":"{"}`)
	if applied := f.host.take("applied"); len(applied) != 1 || applied[0]["error"] == "" {
		t.Errorf("a bad open was not reported: %v", applied)
	}
}

func TestModesSelectionAndErrors(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("a", 0, 0), visual("b", 40, 0)))
	f.recv(`{"type":"select","ids":["b"]}`)
	if got := f.b.Selected(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("selected %v", got)
	}
	f.recv(`{"type":"play"}`)
	if !f.b.Playing() {
		t.Fatal("not playing after play")
	}
	f.recv(`{"type":"stop"}`)
	modes := f.host.take("mode")
	if len(modes) != 2 || modes[0]["play"] != true || modes[1]["play"] != false {
		t.Errorf("modes %v", modes)
	}

	// Removing b from the document drops it from the selection.
	f.host.take("selection")
	f.recv(documentMsg(visual("a", 0, 0)))
	sel := f.host.take("selection")
	if len(sel) != 1 || len(sel[0]["ids"].([]any)) != 0 {
		t.Errorf("selection %v", sel)
	}

	f.recv(`{"type":"teleport"}`)
	f.recv(`not json`)
	errs := f.host.take("error")
	if len(errs) != 2 || !strings.Contains(errs[0]["message"].(string), `unknown message type "teleport"`) {
		t.Errorf("errors %v", errs)
	}
}

func TestDragSendsEdit(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("a", 0, 0)))
	for range 5 { // load box.png
		f.recv(`{"type":"frame"}`)
	}
	f.e.Camera().Zoom = 1 // opening zoomed to fit; a mouse pixel is one world unit at 1
	p := f.e.Camera().WorldToScreen(gfx.Vec2{}, image.Pt(320, 180))
	f.src.Frame.Mouse = input.MouseFrame{X: p.X, Y: p.Y}
	f.src.Frame.Mouse.SetDown(input.MouseLeft, true)
	f.recv(`{"type":"status"}`) // a tick; "frame" would fit the zoom again
	f.src.Frame.Mouse.X += 10
	f.recv(`{"type":"status"}`) // a tick; "frame" would fit the zoom again
	f.src.Frame.Mouse.SetDown(input.MouseLeft, false)
	f.recv(`{"type":"status"}`) // a tick; "frame" would fit the zoom again

	edits := f.host.take("edit")
	if len(edits) != 1 || edits[0]["id"] != "a" || edits[0]["component"] != "Transform" {
		t.Fatalf("edits %v", edits)
	}
	pos := edits[0]["json"].(map[string]any)["Pos"].(map[string]any)
	if pos["X"] != float64(10) {
		t.Errorf("edit Pos %v", pos)
	}
}

func TestDrop(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("visual-1", 0, 0)))

	// A .png fits every feature with a sprite field: the host is asked to
	// choose.
	f.recv(`{"type":"drop","path":"box.png","x":160,"y":90}`)
	choose := f.host.take("choose")
	if len(choose) != 1 {
		t.Fatalf("choose = %v (errors %v)", choose, f.host.take("error"))
	}
	var opts []string
	for _, o := range choose[0]["options"].([]any) {
		opts = append(opts, o.(string))
	}
	// Animation takes a clip, not an image: required features don't count.
	if !slices.Contains(opts, "Sprite") || !slices.Contains(opts, "Panel") || slices.Contains(opts, "Animation") || slices.Contains(opts, "Visual") {
		t.Fatalf("options %v", opts)
	}

	// The chosen feature, over a Transform.
	f.recv(`{"type":"drop","path":"box.png","x":160,"y":90,"option":"Sprite"}`)
	created := f.host.take("create")
	if len(created) != 1 {
		t.Fatalf("create = %v (errors %v)", created, f.host.take("error"))
	}
	obj := created[0]["object"].(map[string]any)
	comps := obj["components"].(map[string]any)
	if obj["id"] != "sprite-1" || obj["class"] != nil || len(comps) != 2 || comps["Sprite"].(map[string]any)["ID"] != "box.png" {
		t.Fatalf("created %v", obj)
	}

	// A host may also name a component with an asset field of the kind.
	f.recv(`{"type":"drop","path":"box.png","x":160,"y":90,"option":"NineSlice"}`)
	if c := f.host.take("create"); len(c) != 1 || c[0]["object"].(map[string]any)["components"].(map[string]any)["NineSlice"].(map[string]any)["ID"] != "box.png" {
		t.Fatalf("create NineSlice = %v (errors %v)", c, f.host.take("error"))
	}
	// The drop point (window = logical before the first draw) is the world
	// point the camera shows there.
	want := f.e.Camera().ScreenToWorld(gfx.Vec2{X: 160, Y: 90}, image.Pt(320, 180))
	// Files leave out what equals the default (a 0 coordinate).
	pos, _ := comps["Transform"].(map[string]any)["Pos"].(map[string]any)
	x, _ := pos["X"].(float64)
	y, _ := pos["Y"].(float64)
	if x != float64(want.X) || y != float64(want.Y) {
		t.Errorf("created at %v, want %v", pos, want)
	}

	// The host appends it to the document; it then exists.
	raw, _ := json.Marshal(obj)
	f.recv(documentMsg(visual("visual-1", 0, 0), string(raw)))
	if applied := f.host.take("applied"); applied[len(applied)-1]["error"] != "" {
		t.Fatalf("applying the created object: %v", applied)
	}
	if _, ok := f.b.Entity("sprite-1"); !ok {
		t.Fatal("the created object does not exist")
	}

	f.recv(`{"type":"drop","path":"notes.txt","x":0,"y":0}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "no feature or component takes this kind of file") {
		t.Errorf("errors %v", errs)
	}
}

func TestKindOf(t *testing.T) {
	for p, want := range map[string]string{
		"hero/hero.anim.json":  "clip",
		"hero/sheet.json":      "",
		"ui/Cursor.PNG":        "sprite",
		"fx/flash.kage":        "shader",
		"sfx/hit.wav":          "sound",
		"talk/kip.voice.json":  "voice",
		"talk/v.dialogue.json": "dialogue",
		"enemies/bat.gs":       "script",
		"talk/elf.lang.json":   "",
		"music/cave.ogg":       "sound",
		"ui/a.ttf":             "font",
		"hero/a.ase.json":      "clip",
		"hero/a.atlas.json":    "sprite",
		"tiles/t.tsj":          "sprite",
		"tiles/t.sheet.json":   "",
		"readme.md":            "",
	} {
		if got := kindOf(p); got != want {
			t.Errorf("kindOf(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestCreateAndAssetField(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("visual-1", 0, 0)))
	f.e.Camera().Pos = gfx.Vec2{X: 30, Y: 40}

	f.recv(`{"type":"create","preset":"Sprite"}`)
	created := f.host.take("create")
	if len(created) != 1 {
		t.Fatalf("create = %v (errors %v)", created, f.host.take("error"))
	}
	obj := created[0]["object"].(map[string]any)
	pos := obj["components"].(map[string]any)["Transform"].(map[string]any)["Pos"].(map[string]any)
	if obj["id"] != "sprite-1" || pos["X"] != 30.0 || pos["Y"] != 40.0 {
		t.Fatalf("created %v", obj)
	}
	// Components start at their declared defaults (+game:default), which
	// files leave out: the Scale (1, 1) and the Animator's Speed 1.
	if tr := obj["components"].(map[string]any)["Transform"].(map[string]any); tr["Scale"] != nil {
		t.Errorf("created Transform %v, want the default Scale left out", tr)
	}
	// Without a preset the object holds only a Transform.
	f.recv(`{"type":"create"}`)
	if c := f.host.take("create"); len(c) != 1 || c[0]["object"].(map[string]any)["id"] != "object-1" || len(c[0]["object"].(map[string]any)["components"].(map[string]any)) != 1 {
		t.Fatalf("create without a preset = %v (errors %v)", c, f.host.take("error"))
	}
	f.recv(`{"type":"create","preset":"AnimatedSprite"}`)
	created = f.host.take("create")
	if len(created) != 1 {
		t.Fatalf("create = %v (errors %v)", created, f.host.take("error"))
	}
	if anim := created[0]["object"].(map[string]any)["components"].(map[string]any)["Animator"].(map[string]any); anim["Speed"] != nil {
		t.Errorf("created Animator %v, want the default Speed left out", anim)
	}
	f.recv(`{"type":"create","preset":"Nope"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), `unknown preset "Nope"`) {
		t.Errorf("errors %v", errs)
	}

	f.recv(`{"type":"assetField","id":"visual-1","field":["Sprite","ID"],"path":"box.png"}`)
	if got := f.host.take("field"); len(got) != 1 || got[0]["value"] != "box.png" || got[0]["id"] != "visual-1" {
		t.Fatalf("field = %v (errors %v)", got, f.host.take("error"))
	}
	for msg, want := range map[string]string{
		`{"type":"assetField","id":"visual-1","field":["Sprite","Shader"],"path":"box.png"}`: "the field takes a shader, the file is of kind texture",
		`{"type":"assetField","id":"visual-1","field":["Sprite","Layer"],"path":"box.png"}`:  "not an asset field",
		`{"type":"assetField","id":"visual-1","field":["Sprite","Nope"],"path":"box.png"}`:   "Sprite has no field Nope",
		`{"type":"assetField","id":"nope","field":["Sprite","ID"],"path":"box.png"}`:         `no object with id "nope"`,
		// A component the object lacks is looked up in the registry.
		`{"type":"assetField","id":"visual-1","field":["Animator","Clip"],"path":"box.png"}`: "the field takes a clip, the file is of kind texture",
		`{"type":"assetField","id":"visual-1","field":["x.Nope","ID"],"path":"box.png"}`:     "x.Nope is not a registered component",
	} {
		f.recv(msg)
		if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), want) {
			t.Errorf("%s: errors %v, want %q", msg, errs, want)
		}
	}
}

// TestCameraMessages: a "camera" message restores the editor camera, also
// before the document arrives, and the camera is reported once it settles.
func TestCameraMessages(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"camera","x":40,"y":-20,"zoom":2}`)
	f.recv(documentMsg(visual("a", 500, 500)))
	tick := func(n int) {
		for range n {
			if err := f.e.Update(); err != nil {
				t.Fatal(err)
			}
		}
	}
	tick(40)
	if cam := f.e.Camera(); cam.Pos != (gfx.Vec2{X: 40, Y: -20}) || cam.Zoom != 2 {
		t.Fatalf("camera %v zoom %v; the opened document was framed over the restored view", cam.Pos, cam.Zoom)
	}
	if got := f.host.take("camera"); len(got) != 0 {
		t.Fatalf("the restored camera was sent back: %v", got)
	}

	f.src.Frame.Mouse = input.MouseFrame{X: 100, Y: 100}
	f.src.Frame.Mouse.SetDown(input.MouseMiddle, true)
	tick(1)
	f.src.Frame.Mouse.X, f.src.Frame.Mouse.Y = 120, 100 // 20 px at zoom 2: 10 world units
	tick(1)
	f.src.Frame.Mouse.SetDown(input.MouseMiddle, false)
	tick(40)
	got := f.host.take("camera")
	if len(got) != 1 || got[0]["x"] != float64(30) || got[0]["y"] != float64(-20) || got[0]["zoom"] != float64(2) {
		t.Fatalf("camera messages %v; want one at 30,-20 zoom 2", got)
	}
}

func TestSettingsSnap(t *testing.T) {
	f := newFixture(t)
	if got := f.b.Snap(); got != editor.SnapPixel {
		t.Fatalf("snap %v before settings, want pixel", got)
	}
	for _, mode := range []editor.SnapMode{editor.SnapGrid, editor.SnapFree, editor.SnapPixel} {
		f.recv(`{"type":"settings","snap":"` + mode.String() + `"}`)
		if got := f.b.Snap(); got != mode {
			t.Errorf("snap %v after settings %q, want %v", got, mode, mode)
		}
	}
	f.recv(`{"type":"settings","snap":"free"}`)
	f.recv(`{"type":"settings","snap":"diagonal"}`)
	errs := f.host.take("error")
	if len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), `bridge: settings: snap: editor: unknown snap mode "diagonal"`) {
		t.Errorf("a bad snap answered %v", errs)
	}
	if got := f.b.Snap(); got != editor.SnapFree {
		t.Errorf("a bad snap changed the mode to %v", got)
	}
}

// TestSettingsGrid: grid sets the step and showGrid the lines, each alone;
// a step that is not greater than 0 answers an error and changes nothing.
func TestSettingsGrid(t *testing.T) {
	f := newFixture(t)
	if f.b.Grid() != editor.DefaultGrid || f.b.GridShown() {
		t.Fatalf("a document starts with grid %v shown %v", f.b.Grid(), f.b.GridShown())
	}
	f.recv(`{"type":"settings","grid":4}`)
	if f.b.Grid() != editor.SquareGrid(4) || f.b.GridShown() {
		t.Errorf("after grid 4: step %v shown %v", f.b.Grid(), f.b.GridShown())
	}
	f.recv(`{"type":"settings","showGrid":true}`)
	if f.b.Grid() != editor.SquareGrid(4) || !f.b.GridShown() {
		t.Errorf("after showGrid: step %v shown %v", f.b.Grid(), f.b.GridShown())
	}
	for _, bad := range []string{"0", "-8"} {
		f.recv(`{"type":"settings","grid":` + bad + `}`)
		errs := f.host.take("error")
		if len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "bridge: settings: grid "+bad+" is not greater than 0") {
			t.Errorf("grid %s answered %v", bad, errs)
		}
		if f.b.Grid() != editor.SquareGrid(4) {
			t.Errorf("grid %s changed the step to %v", bad, f.b.Grid())
		}
	}
}

// TestSettingsColliders: the colliders part turns the outlines of edit mode
// off and on, and a message without it keeps them.
func TestSettingsColliders(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","colliders":false}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	if f.b.Colliders() {
		t.Error("colliders on after settings colliders:false")
	}
	f.recv(`{"type":"settings","colliders":true}`)
	if !f.b.Colliders() {
		t.Error("colliders off after settings colliders:true")
	}
}

// TestSettingsAnimate: the animate part pauses the tool clock of edit mode
// and lets it run again; a message without it keeps the choice.
func TestSettingsAnimate(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","animate":false}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	if f.b.Animate() || !f.e.ToolTime().Paused {
		t.Error("animations run after settings animate:false")
	}
	f.recv(`{"type":"settings","animate":true}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	if !f.b.Animate() || f.e.ToolTime().Paused {
		t.Error("animations frozen after settings animate:true")
	}
}

// TestSettingsScripts: the scripts part turns the script runtime off and on;
// a message without it keeps the choice.
func TestSettingsScripts(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","scripts":false}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	rt := script.Of(f.e.World())
	if f.b.Scripts() || rt == nil || rt.Enabled() {
		t.Fatal("scripts run after settings scripts:false")
	}
	f.recv(`{"type":"settings","scripts":true}`)
	if !f.b.Scripts() || !rt.Enabled() {
		t.Error("scripts off after settings scripts:true")
	}
}

// TestSettingsPost: the post part shows the post effects in edit mode; a
// message without it keeps the choice.
func TestSettingsPost(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","post":true}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	if !f.b.PostShown() {
		t.Error("post effects hidden after settings post:true")
	}
	f.recv(`{"type":"settings","post":false}`)
	if f.b.PostShown() {
		t.Error("post effects shown after settings post:false")
	}
}

// TestSettingsLayerEffects: the layerEffects part hides the effects of all
// layers in edit mode; a message without it keeps the choice.
func TestSettingsLayerEffects(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","layerEffects":false}`)
	f.recv(`{"type":"settings","snap":"grid"}`)
	if f.b.LayerEffects() || !f.e.Layers().Plain() {
		t.Error("layer effects shown after settings layerEffects:false")
	}
	f.recv(`{"type":"settings","layerEffects":true}`)
	if !f.b.LayerEffects() || f.e.Layers().Plain() {
		t.Error("layer effects hidden after settings layerEffects:true")
	}
}

// TestSettingsKeepsParts: a settings message changes only the parts it has,
// and the stage part is ignored by a document session.
func TestSettingsKeepsParts(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"settings","snap":"grid","grid":4}`)
	f.recv(`{"type":"settings","stage":{"background":"#102030"}}`)
	if got := f.b.Snap(); got != editor.SnapGrid || f.b.Grid() != editor.SquareGrid(4) {
		t.Errorf("snap %v grid %v after a settings message without them, want grid, 4", got, f.b.Grid())
	}
	if got := f.host.take("error"); len(got) != 0 {
		t.Errorf("a document session reported %v for stage settings", got)
	}
}

// TestSettingsBackground: the background part replaces the document's
// background in edit mode; Play shows the game's own, Stop the host's again,
// and "" goes back to the game's own.
func TestSettingsBackground(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("a", 0, 0)))
	own := f.e.Background()
	host := color.RGBA{R: 0xf0, G: 0xf0, B: 0xf2, A: 0xff}
	f.recv(`{"type":"settings","background":"#f0f0f2"}`)
	if got := f.e.Background(); got != host {
		t.Fatalf("background %v after settings, want %v", got, host)
	}
	f.recv(`{"type":"play"}`)
	if got := f.e.Background(); got != own {
		t.Errorf("background %v in Play, want the game's %v", got, own)
	}
	f.recv(`{"type":"stop"}`)
	if got := f.e.Background(); got != host {
		t.Errorf("background %v after Stop, want %v", got, host)
	}
	f.recv(`{"type":"settings","snap":"grid"}`)
	if got := f.e.Background(); got != host {
		t.Errorf("a settings message without background changed it to %v", got)
	}
	f.recv(`{"type":"settings","background":""}`)
	if got := f.e.Background(); got != own {
		t.Errorf("background %v after \"\", want the game's %v", got, own)
	}
	f.recv(`{"type":"settings","background":"white"}`)
	if got := f.host.take("error"); len(got) != 1 {
		t.Errorf("a bad background reported %v", got)
	}
}

func TestParseColor(t *testing.T) {
	if c, err := parseColor("#102030"); err != nil || c != (color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff}) {
		t.Errorf("parseColor = %v, %v", c, err)
	}
	for _, bad := range []string{"", "102030", "#fff", "#12345g"} {
		if _, err := parseColor(bad); err == nil {
			t.Errorf("parseColor(%q) accepted", bad)
		}
	}
}

// TestCreateGolden pins what "create" writes for a preset. The MCP server
// (tools/internal/mcpserver, place_object) must write the same objects, so
// it compares against the same file. Run with UPDATE_GOLDEN=1 to rewrite it.
func TestCreateGolden(t *testing.T) {
	f := newFixture(t)
	f.recv(documentMsg(visual("visual-1", 0, 0)))
	f.e.Camera().Pos = gfx.Vec2{X: 30, Y: 40}
	var objs []any
	for _, preset := range []string{"Sprite", "AnimatedSprite"} {
		f.recv(`{"type":"create","preset":"` + preset + `"}`)
		created := f.host.take("create")
		if len(created) != 1 {
			t.Fatalf("create %s = %v (errors %v)", preset, created, f.host.take("error"))
		}
		objs = append(objs, created[0]["object"])
	}
	got, err := json.MarshalIndent(objs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const golden = "testdata/create-golden.json"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("create wrote\n%s\nwant (%s)\n%s", got, golden, want)
	}
}

// TestObjectsMessageHasParts: the parts of a multi-object prefab instance
// are listed with their part id, after their root.
func TestObjectsMessageHasParts(t *testing.T) {
	kid := strings.Replace(visual("sword", 0, 0), `"Hidden":false}}}`,
		`"Hidden":false},"Parent":{"Entity":"knight","Local":{"Pos":{"X":5,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":0,"YSortSide":0}}}}`, 1)
	f := newFixtureFiles(t, fstest.MapFS{"knight.prefab.json": {Data: []byte(`{"objects":[` + visual("knight", 0, 0) + `,` + kid + `]}`)}})
	f.recv(documentMsg(`{"id":"k1","prefab":"knight.prefab.json"}`))
	for range 60 {
		if len(f.host.take("applied")) > 0 && len(f.b.Document().Objects()) > 0 {
			break
		}
		f.recv(`{"type":"pause","paused":false}`)
	}
	f.b.sendObjects()
	objs := f.host.take("objects")
	last := objs[len(objs)-1]["objects"].([]any)
	if len(last) != 2 || last[0].(map[string]any)["part"] != nil || last[1].(map[string]any)["id"] != "k1/sword" || last[1].(map[string]any)["part"] != "sword" {
		t.Fatalf("objects %v", last)
	}
}

func TestReadyCarriesFeaturesAndPresets(t *testing.T) {
	god.RegisterFeature(god.Feature{Name: "BridgeTestPlaced", Label: "Placed", Components: []god.FeatureComponent{{Component: "Transform"}}})
	god.RegisterPreset(god.Preset{Name: "BridgeTestMarker", Label: "Marker", Features: []string{"BridgeTestPlaced"}})
	f := newFixture(t)
	f.recv(documentMsg())

	ready := f.host.take("ready")
	if len(ready) != 1 {
		t.Fatalf("ready = %v", ready)
	}
	has := func(field, name string) bool {
		for _, v := range ready[0][field].([]any) {
			if v.(map[string]any)["name"] == name {
				return true
			}
		}
		return false
	}
	if !has("features", "BridgeTestPlaced") {
		t.Errorf("features %v lack BridgeTestPlaced", ready[0]["features"])
	}
	if !has("presets", "BridgeTestMarker") {
		t.Errorf("presets %v lack BridgeTestMarker", ready[0]["presets"])
	}
}

// TestAddCapability checks that a build's own capability joins the sorted
// list in "ready" once, without changing the shared default list.
func TestAddCapability(t *testing.T) {
	b := New(editor.Config{}, &fakeHost{})
	b.AddCapability(CapGameScript)
	b.AddCapability(CapGameScript)
	got := b.capabilities()
	if !slices.IsSorted(got) || len(got) != len(Capabilities)+1 || !slices.Contains(got, CapGameScript) {
		t.Errorf("capabilities = %v", got)
	}
	if slices.Contains(Capabilities, CapGameScript) {
		t.Error("the default list holds game.script")
	}
}
