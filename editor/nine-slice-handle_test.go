package editor

import (
	"image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

func v2(x, y float32) gfx.Vec2 { return gfx.Vec2{X: x, Y: y} }

func TestNineSliceResizeMath(t *testing.T) {
	box := func(px, py, w, h, ox, oy, sx, sy float32) nineSliceBox {
		return nineSliceBox{pos: v2(px, py), size: v2(w, h), origin: v2(ox, oy), scale: v2(sx, sy)}
	}
	tests := []struct {
		name     string
		b        nineSliceBox
		e        roomEdges
		d        gfx.Vec2
		grid     *Grid
		wantSize gfx.Vec2
		wantPos  gfx.Vec2
	}{
		{"right grows, pos holds at origin 0", box(100, 100, 40, 20, 0, 0, 1, 1), edgeRight, v2(10, 99), nil, v2(50, 20), v2(100, 100)},
		{"bottom grows", box(100, 100, 40, 20, 0, 0, 1, 1), edgeBottom, v2(99, 6), nil, v2(40, 26), v2(100, 100)},
		{"left grows and moves pos", box(100, 100, 40, 20, 0, 0, 1, 1), edgeLeft, v2(-10, 0), nil, v2(50, 20), v2(90, 100)},
		{"top shrinks and moves pos", box(100, 100, 40, 20, 0, 0, 1, 1), edgeTop, v2(0, 5), nil, v2(40, 15), v2(100, 105)},
		{"corner moves both", box(100, 100, 40, 20, 0, 0, 1, 1), edgeLeft | edgeTop, v2(-4, -2), nil, v2(44, 22), v2(96, 98)},
		{"centered pivot, right edge", box(120, 110, 40, 20, 0.5, 0.5, 1, 1), edgeRight, v2(10, 0), nil, v2(50, 20), v2(125, 110)},
		{"centered pivot, left edge", box(120, 110, 40, 20, 0.5, 0.5, 1, 1), edgeLeft, v2(-10, 0), nil, v2(50, 20), v2(115, 110)},
		{"pivot at the far side, left edge holds pos", box(140, 120, 40, 20, 1, 1, 1, 1), edgeLeft | edgeTop, v2(-10, -4), nil, v2(50, 24), v2(140, 120)},
		{"scale 2: cursor moves are halved", box(100, 100, 40, 20, 0, 0, 2, 2), edgeRight, v2(10, 0), nil, v2(45, 20), v2(100, 100)},
		{"scale 2, left edge", box(100, 100, 40, 20, 0, 0, 2, 2), edgeLeft, v2(-10, 0), nil, v2(45, 20), v2(90, 100)},
		{"size is whole pixels", box(0, 0, 40, 20, 0, 0, 1, 1), edgeRight, v2(3.4, 0), nil, v2(43, 20), v2(0, 0)},
		{"stops one pixel short of the opposite edge", box(100, 100, 40, 20, 0, 0, 1, 1), edgeRight, v2(-500, 0), nil, v2(1, 20), v2(100, 100)},
		{"left edge past the right one", box(100, 100, 40, 20, 0, 0, 1, 1), edgeLeft, v2(500, 0), nil, v2(1, 20), v2(139, 100)},
		{"no movement on an axis keeps it", box(100.25, 100, 40.5, 20, 0, 0, 1, 1), edgeLeft | edgeBottom, v2(0, 0), nil, v2(40.5, 20), v2(100.25, 100)},
		{"grid rounds the grabbed edge", box(100, 100, 40, 20, 0, 0, 1, 1), edgeRight, v2(7, 0), &Grid{CellSize: v2(16, 16)}, v2(44, 20), v2(100, 100)},
		{"grid rounds the left edge", box(100, 100, 40, 20, 0, 0, 1, 1), edgeLeft, v2(-9, 0), &Grid{CellSize: v2(16, 16)}, v2(44, 20), v2(96, 100)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, pos := resizeNineSlice(tt.b, tt.e, tt.d, tt.grid)
			if size != tt.wantSize || pos != tt.wantPos {
				t.Errorf("size %v pos %v, want size %v pos %v", size, pos, tt.wantSize, tt.wantPos)
			}
		})
	}
}

func TestNineSliceKnobs(t *testing.T) {
	ks := nineSliceKnobs(gfx.Rect{Min: v2(10, 20), Max: v2(50, 40)})
	want := map[roomEdges]gfx.Vec2{
		edgeLeft | edgeTop: v2(10, 20), edgeRight | edgeBottom: v2(50, 40), edgeLeft | edgeBottom: v2(10, 40), edgeRight | edgeTop: v2(50, 20),
		edgeTop: v2(30, 20), edgeBottom: v2(30, 40), edgeLeft: v2(10, 30), edgeRight: v2(50, 30),
	}
	seen := map[roomEdges]bool{}
	for _, k := range ks {
		if w, ok := want[k.edges]; !ok || w != k.at || seen[k.edges] {
			t.Errorf("knob %v at %v (want %v, known %v, duplicate %v)", k.edges, k.at, w, ok, seen[k.edges])
		}
		seen[k.edges] = true
	}
	b := nineSliceBox{origin: v2(0, 0), scale: v2(1, 1)}
	if b.movesPos(edgeRight|edgeBottom) || !b.movesPos(edgeLeft) || !b.movesPos(edgeRight|edgeTop) {
		t.Error("movesPos at origin (0, 0): want only the right and bottom knobs to leave Pos")
	}
	if !(nineSliceBox{origin: v2(0.5, 0)}).movesPos(edgeRight) {
		t.Error("a centered pivot moves with the right edge")
	}
}

// pickNS returns the resize edges under the world position (x, y).
func pickNS(f *fixture, px func(x, y float32) gfx.Vec2, x, y float32) (roomEdges, bool) {
	return f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(x, y)))
}

func TestNineSliceKnobPick(t *testing.T) {
	f, px := gizmoFixture(t, panel("p", 100, 100, 40, 20, 0, 0), visual("v", 300, 0, 0))
	f.s.Select("p")
	for _, c := range []struct {
		x, y float32
		want roomEdges
	}{
		{100, 100, edgeLeft | edgeTop}, {140, 120, edgeRight | edgeBottom}, {120, 120, edgeBottom}, {140, 110, edgeRight}, {100, 110, edgeLeft},
	} {
		if e, ok := pickNS(f, px, c.x, c.y); !ok || e != c.want {
			t.Errorf("knob at (%g, %g) = %v %v, want %v", c.x, c.y, e, ok, c.want)
		}
	}
	if _, ok := pickNS(f, px, 120, 110); ok {
		t.Error("the middle of the panel is no knob")
	}
	// The top-middle knob lies on the X arrow of the move handle: it wins.
	if g, ok := f.s.pickGizmo(f.e.LogicalToWindow(px(120, 100))); !ok || g != gizmoResize {
		t.Errorf("pickGizmo on the top knob = %v %v, want the resize knob", g, ok)
	}
	// The arrow stays grabbable away from the knobs.
	if g, ok := f.s.pickGizmo(f.e.LogicalToWindow(px(110, 100))); !ok || g != gizmoMoveX {
		t.Errorf("pickGizmo on the arrow = %v %v, want the X arrow", g, ok)
	}

	f.s.Select("v")
	if _, ok := f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(300, 0))); ok {
		t.Error("knobs for an object without a NineSlice")
	}
	f.s.Select("p", "v")
	if _, ok := pickNS(f, px, 140, 120); ok {
		t.Error("knobs for two selected objects")
	}
}

func TestNineSliceKnobsHidden(t *testing.T) {
	rot := strings.Replace(panel("r", 0, 0, 40, 20, 0, 0), `"Rot":0`, `"Rot":0.5`, 1)
	flip := strings.Replace(panel("f", 0, 0, 40, 20, 0, 0), `"Scale":{"X":1,"Y":1}`, `"Scale":{"X":-1,"Y":1}`, 1)
	f, _ := gizmoFixture(t, rot, flip)
	for _, id := range []string{"r", "f"} {
		f.s.Select(id)
		if _, _, ok := f.s.shownNineSliceKnobs(); ok {
			t.Errorf("knobs for the rotated or flipped panel %q", id)
		}
	}
}

func TestNineSliceResizeDrag(t *testing.T) {
	t.Run("right edge", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("p", 100, 100, 40, 20, 0, 0))
		f.s.Select("p")
		f.gesture(px(140, 110), px(150, 112), px(160, 130))
		if got := f.nineSlice("p").Size; got != v2(60, 20) {
			t.Errorf("Size = %v, want (60, 20)", got)
		}
		if p := f.pos("p"); p != v2(100, 100) {
			t.Errorf("Pos = %v, the right edge must not move the panel", p)
		}
		if f.edits() != 1 {
			t.Fatalf("%d edits, want 1", f.edits())
		}
		ed := f.lastEdit()
		if ed.ID != "p" || ed.Component != "NineSlice" || !strings.Contains(string(ed.JSON), `"Size":{"X":60,"Y":20}`) {
			t.Errorf("edit %s %s", ed.Component, ed.JSON)
		}
	})
	t.Run("left edge moves the panel", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("p", 100, 100, 40, 20, 0, 0))
		f.s.Select("p")
		f.gesture(px(100, 110), px(90, 110))
		if got := f.nineSlice("p").Size; got != v2(50, 20) {
			t.Errorf("Size = %v, want (50, 20)", got)
		}
		if p := f.pos("p"); p != v2(90, 100) {
			t.Errorf("Pos = %v, want (90, 100)", p)
		}
		if r, _ := f.s.Bounds("p"); r.Max != v2(140, 120) {
			t.Errorf("right-bottom corner moved to %v", r.Max)
		}
		if f.edits() != 2 {
			t.Fatalf("%d edits, want Transform and NineSlice", f.edits())
		}
		if ed := f.lastEdit(); ed.Component != "NineSlice" {
			t.Errorf("last edit %s, want NineSlice", ed.Component)
		}
	})
	t.Run("corner", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("p", 100, 100, 40, 20, 0, 0))
		f.s.Select("p")
		f.gesture(px(140, 120), px(150, 130))
		if got := f.nineSlice("p").Size; got != v2(50, 30) {
			t.Errorf("Size = %v, want (50, 30)", got)
		}
	})
	t.Run("zero size is written out", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("q", 100, 100, 0, 0, 0, 0)) // box.png is 16x8
		f.s.Select("q")
		f.gesture(px(116, 104), px(126, 104))
		if got := f.nineSlice("q").Size; got != v2(26, 8) {
			t.Errorf("Size = %v, want (26, 8)", got)
		}
	})
	t.Run("snap", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("p", 100, 100, 40, 20, 0, 0))
		f.s.SetSnap(SnapGrid)
		f.s.Select("p")
		g := f.s.ActiveGrid().CellSize
		f.gesture(px(140, 110), px(140+g.X*0.8, 110))
		got := f.nineSlice("p").Size
		if end := 100 + got.X; end != float32(int(end/g.X+0.5))*g.X {
			t.Errorf("right edge at %g, not on the %g grid", end, g.X)
		}
	})
	t.Run("a click changes nothing", func(t *testing.T) {
		f, px := gizmoFixture(t, panel("p", 100, 100, 0, 0, 0, 0))
		f.s.Select("p")
		f.gesture(px(116, 104))
		if got := f.nineSlice("p").Size; got != (gfx.Vec2{}) {
			t.Errorf("Size = %v after a click, want it untouched", got)
		}
		if f.edits() != 0 {
			t.Errorf("%d edits, want none", f.edits())
		}
	})
}

// A resize of a prefab instance is reported as an override.
func TestNineSliceResizeOverride(t *testing.T) {
	files := testFiles(t)
	files["frame.prefab.json"] = &fstest.MapFile{Data: []byte(doc(panel("m", 0, 0, 40, 20, 0, 0)))}
	f := newFixtureFS(t, Config{}, files)
	f.open(doc(`{"id":"p1","runtime/prefab":"frame.prefab.json","components":{"Transform":{"Pos":{"X":100,"Y":100}}}}`))
	if err := f.waitApplied(); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.unzoom()
	f.update()
	f.s.Select("p1")
	px := func(x, y float32) gfx.Vec2 {
		return f.e.Camera().WorldToScreen(gfx.Vec2{X: x, Y: y}, image.Pt(screenW, screenH))
	}
	f.gesture(px(140, 110), px(150, 110))
	ed := f.lastEdit()
	if !ed.Override || ed.Component != "NineSlice" || !strings.Contains(string(ed.JSON), `"Size":{"X":50}`) {
		t.Errorf("edit %+v %s %s, want an override with only the changed Size.X (50)", ed.Override, ed.Component, ed.JSON)
	}
}

// A resize of an attached panel moves its Local, reported as Parent.
// In a room, a panel's Layer is moved into the band of its world layer. A
// resize still reports the Layer of the document.
func TestPanelResizeKeepsLayer(t *testing.T) {
	for _, tt := range []struct{ key, layer, want string }{
		{NineSliceKey, "", ""},
		{NineSliceKey, `"Layer":7,`, `"Layer":7`},
		{ParallaxPanelKey, "", ""},
		{ParallaxPanelKey, `"Layer":7,`, `"Layer":7`},
	} {
		t.Run(tt.key+tt.layer, func(t *testing.T) {
			panel := `{"id":"p","layer":"actors","components":{"Transform":{"Pos":{"X":10,"Y":4}},"` + tt.key + `":{` + tt.layer + `"Size":{"X":40,"Y":20}}}}`
			f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", panel))
			f.update()
			f.unzoom()
			f.s.Select("p")
			f.update()
			// The room is at (-64, 32), so the right edge is at x -14.
			f.dragWorld(v2(-14, 46), v2(-4, 46))
			edits := eventsOf[Edit](f)
			if len(edits) != 1 || edits[0].Component != tt.key || !strings.Contains(string(edits[0].JSON), `"Size":{"X":50,"Y":20}`) {
				t.Fatalf("edits %v, want one of the size", edits)
			}
			if json := string(edits[0].JSON); tt.want == "" && strings.Contains(json, `"Layer"`) || !strings.Contains(json, tt.want) {
				t.Errorf("the edit is %s, want the document's Layer (%s)", json, tt.want)
			}
		})
	}
}

func TestNineSliceResizeChild(t *testing.T) {
	child := `{"id":"c","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Parent":{"Entity":"p","Local":{"Pos":{"X":10,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":1,"YSortSide":0}},` +
		`"NineSlice":{"ID":"box.png","Insets":{"Left":2,"Top":2,"Right":2,"Bottom":2},"Size":{"X":40,"Y":20},"Origin":{"X":0,"Y":0}}}}`
	f, px := gizmoFixture(t, visual("p", 100, 0, 0), child)
	f.settle()
	f.s.Select("c")
	f.events = nil
	// The child's panel starts at (110, 0).
	f.gesture(px(110, 10), px(100, 10))
	if got := f.nineSlice("c").Size; got != v2(50, 20) {
		t.Errorf("Size = %v, want (50, 20)", got)
	}
	var comps []string
	for _, ev := range f.events {
		if e, ok := ev.(Edit); ok {
			comps = append(comps, e.Component)
		}
	}
	if len(comps) != 2 || comps[0] != "Parent" || comps[1] != "NineSlice" {
		t.Fatalf("edits %v, want Parent then NineSlice", comps)
	}
	if l := f.parent("c").Local.Pos; l != v2(0, 0) {
		t.Errorf("Local.Pos = %v, want (0, 0): the panel's left edge moved 10 left", l)
	}
}

// The root of a prefab stage does not move: it only has the knobs that
// leave its Pos alone.
func TestNineSliceKnobsOfStageRoot(t *testing.T) {
	f, px := stageGizmoFixture(t, panel("root", 100, 100, 40, 20, 0, 0))
	f.s.Select("root")
	if _, ok := pickNS(f, px, 100, 100); ok {
		t.Error("a knob that would move the root")
	}
	if _, ok := pickNS(f, px, 100, 110); ok {
		t.Error("the left knob of the root")
	}
	if e, ok := pickNS(f, px, 140, 120); !ok || e != edgeRight|edgeBottom {
		t.Errorf("bottom-right knob = %v %v", e, ok)
	}
	f.gesture(px(140, 120), px(150, 130))
	if got := f.nineSlice("root").Size; got != v2(50, 30) {
		t.Errorf("Size = %v, want (50, 30)", got)
	}
	if p := f.pos("root"); p != v2(100, 100) {
		t.Errorf("root moved to %v", p)
	}
}

// TestNineSliceKnobsScale: the knob is picked within its scaled reach.
func TestNineSliceKnobsScale(t *testing.T) {
	f, px := gizmoFixture(t, panel("p", 100, 100, 200, 100, 0, 0))
	f.s.Select("p")
	far := f.e.LogicalToWindow(px(200, 200)).Add(v2(10, 0)) // 10 window pixels right of the bottom-middle knob
	if _, ok := f.s.nineSliceKnobAt(far); ok {
		t.Error("a press 10 pixels away grabbed a knob at scale 1")
	}
	f.s.SetGizmoScale(3)
	if e, ok := f.s.nineSliceKnobAt(far); !ok || e != edgeBottom {
		t.Errorf("at gizmo scale 3: %v %v, want the bottom knob", e, ok)
	}
}

func (f *fixture) nineSlice(id string) gfx.NineSlice {
	return *ecs.GetComp[gfx.NineSlice](f.e.World(), f.entity(id))
}
