package editor

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/gfx"
)

func colliderObject(id string, x, y, w, h, ox, oy float32) string {
	return fmt.Sprintf(`{"id":%q,"components":{"Transform":{"Pos":{"X":%g,"Y":%g},"Rot":0,"Scale":{"X":1,"Y":1}},"Collider":{"Shape":0,"Offset":{"X":%g,"Y":%g},"Size":{"X":%g,"Y":%g}}}}`, id, x, y, ox, oy, w, h)
}

func (f *fixture) collider(id string) collision.Collider {
	f.t.Helper()
	return *ecs.GetComp[collision.Collider](f.e.World(), f.entity(id))
}

func TestColliderResizeKnobPick(t *testing.T) {
	rot := strings.Replace(colliderObject("rot", 400, 100, 40, 20, 0, 0), `"Rot":0`, `"Rot":0.5`, 1)
	flip := strings.Replace(colliderObject("flip", 500, 100, 40, 20, 0, 0), `"Scale":{"X":1,"Y":1}`, `"Scale":{"X":-1,"Y":1}`, 1)
	f, px := gizmoFixture(t, colliderObject("c", 100, 100, 40, 20, 10, 5),
		`{"id":"circle","components":{"Transform":{"Pos":{"X":200,"Y":100}},"Collider":{"Shape":1,"Size":{"X":20}}}}`,
		`{"id":"body","components":{"Transform":{"Pos":{"X":300,"Y":100}},"Collider":{"Shape":2,"Size":{"X":20,"Y":20}}}}`,
		rot,
		flip,
		colliderObject("other", 600, 100, 40, 20, 0, 0))
	f.s.Select("c")
	for _, tc := range []struct {
		x, y float32
		e    roomEdges
	}{
		{110, 105, edgeLeft | edgeTop},
		{150, 125, edgeRight | edgeBottom},
		{130, 105, edgeTop},
		{150, 115, edgeRight},
	} {
		if e, ok := f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(tc.x, tc.y))); !ok || e != tc.e {
			t.Errorf("knob at (%g, %g) = %v %v, want %v", tc.x, tc.y, e, ok, tc.e)
		}
	}
	if g, ok := f.s.pickGizmo(f.e.LogicalToWindow(px(130, 105))); !ok || g != gizmoResize {
		t.Errorf("top collider knob = %v %v, want resize", g, ok)
	}
	f.s.Select("circle")
	if _, ok := f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(220, 100))); !ok {
		t.Error("circle resize knob not shown")
	}
	for _, id := range []string{"body"} {
		f.s.Select(id)
		if _, _, ok := f.s.shownNineSliceKnobs(); ok {
			t.Errorf("resize knobs shown for %s", id)
		}
	}
	for _, id := range []string{"rot", "flip"} {
		f.s.Select(id)
		if _, _, ok := f.s.shownNineSliceKnobs(); ok {
			t.Errorf("resize knobs shown for %s", id)
		}
	}
	f.s.Select("c", "other")
	if _, _, ok := f.s.shownNineSliceKnobs(); ok {
		t.Error("resize knobs shown for multiple selected objects")
	}
}

func TestColliderCircleResize(t *testing.T) {
	f, px := gizmoFixture(t, `{"id":"c","components":{"Transform":{"Pos":{"X":100,"Y":100},"Rot":0,"Scale":{"X":1,"Y":1}},"Collider":{"Shape":1,"Offset":{"X":10,"Y":5},"Size":{"X":20,"Y":7}}}}`)
	f.s.Select("c")
	if g, ok := f.s.pickGizmo(f.e.LogicalToWindow(px(130, 105))); !ok || g != gizmoResize {
		t.Fatalf("circle gizmo = %v %v, want resize", g, ok)
	}
	f.gesture(px(130, 105), px(140, 105))
	c := f.collider("c")
	if c.Size != v2(30, 7) {
		t.Errorf("circle Size = %v, want (30, 7)", c.Size)
	}
	if c.Offset != v2(10, 5) || f.pos("c") != v2(100, 100) {
		t.Errorf("circle placement changed: offset %v pos %v", c.Offset, f.pos("c"))
	}
	tr := ecs.GetComp[gfx.Transform](f.e.World(), f.entity("c"))
	sh, ok := collision.ShapeOf(tr, &c)
	if !ok || sh.Center != v2(110, 105) || sh.Radius != 30 {
		t.Errorf("circle shape = center %v radius %v ok %v", sh.Center, sh.Radius, ok)
	}
	if f.edits() != 1 || f.lastEdit().Component != ColliderKey {
		t.Errorf("edits = %v, want one Collider edit", f.events)
	}
}

func TestColliderCircleResizeScaleSnapAndMinimum(t *testing.T) {
	obj := strings.Replace(`{"id":"c","components":{"Transform":{"Pos":{"X":100,"Y":100},"Rot":0,"Scale":{"X":1,"Y":1}},"Collider":{"Shape":1,"Size":{"X":20,"Y":3}}}}`,
		`"Scale":{"X":1,"Y":1}`, `"Scale":{"X":2,"Y":3}`, 1)
	f, px := gizmoFixture(t, obj)
	f.s.Select("c")
	f.gesture(px(140, 100), px(150, 100))
	if got := f.collider("c").Size; got != v2(25, 3) {
		t.Errorf("scaled circle Size = %v, want (25, 3)", got)
	}

	f, px = gizmoFixture(t, `{"id":"c","components":{"Transform":{"Pos":{"X":100,"Y":100}},"Collider":{"Shape":1,"Size":{"X":20,"Y":3}}}}`)
	f.s.SetSnap(SnapGrid)
	f.s.Select("c")
	f.gesture(px(120, 100), px(130, 100))
	if got := f.collider("c").Size.X; got != 28 {
		t.Errorf("snapped circle radius = %v, want 28", got)
	}

	f, px = gizmoFixture(t, `{"id":"c","components":{"Transform":{"Pos":{"X":100,"Y":100}},"Collider":{"Shape":1,"Size":{"X":2,"Y":3}}}}`)
	f.s.Select("c")
	f.gesture(px(102, 100), px(50, 100))
	if got := f.collider("c").Size.X; got != 1 {
		t.Errorf("minimum circle radius = %v, want 1", got)
	}

	f, px = gizmoFixture(t, `{"id":"c","components":{"Transform":{"Pos":{"X":100,"Y":100}},"Collider":{"Shape":1,"Size":{"X":0,"Y":3}}}}`)
	f.s.Select("c")
	f.gesture(px(100, 100), px(110, 100))
	if got := f.collider("c").Size.X; got != 10 {
		t.Errorf("zero circle radius was not written out: %v", got)
	}
}

func TestColliderResizeDrag(t *testing.T) {
	t.Run("right edge preserves offset and position", func(t *testing.T) {
		f, px := gizmoFixture(t, colliderObject("c", 100, 100, 40, 20, 10, 5))
		f.s.Select("c")
		f.gesture(px(150, 115), px(160, 115))
		if got := f.collider("c").Size; got != v2(50, 20) {
			t.Errorf("Size = %v, want (50, 20)", got)
		}
		if got := f.collider("c").Offset; got != v2(10, 5) {
			t.Errorf("Offset = %v, want (10, 5)", got)
		}
		if got := f.pos("c"); got != v2(100, 100) {
			t.Errorf("Pos = %v, want unchanged", got)
		}
		if f.edits() != 1 || f.lastEdit().Component != ColliderKey {
			t.Errorf("edits = %v, want one Collider edit", f.events)
		}
	})

	t.Run("left edge moves transform and keeps far edge", func(t *testing.T) {
		f, px := gizmoFixture(t, colliderObject("c", 100, 100, 40, 20, 10, 5))
		f.s.Select("c")
		f.gesture(px(110, 115), px(100, 115))
		if got := f.collider("c").Size; got != v2(50, 20) {
			t.Errorf("Size = %v, want (50, 20)", got)
		}
		if got := f.pos("c"); got != v2(90, 100) {
			t.Errorf("Pos = %v, want (90, 100)", got)
		}
		tr := ecs.GetComp[gfx.Transform](f.e.World(), f.entity("c"))
		c := f.collider("c")
		sh, ok := collision.ShapeOf(tr, &c)
		if !ok || sh.Bounds.Max != v2(150, 125) {
			t.Errorf("far edge = %v, want (150, 125)", sh.Bounds.Max)
		}
		if f.edits() != 2 || f.lastEdit().Component != ColliderKey {
			t.Errorf("edits = %v, want Transform then Collider", f.events)
		}
	})

	t.Run("corner changes both axes", func(t *testing.T) {
		f, px := gizmoFixture(t, colliderObject("c", 100, 100, 40, 20, 10, 5))
		f.s.Select("c")
		f.gesture(px(150, 125), px(160, 135))
		if got := f.collider("c").Size; got != v2(50, 30) {
			t.Errorf("Size = %v, want (50, 30)", got)
		}
	})

	t.Run("scale converts world movement to component pixels", func(t *testing.T) {
		obj := strings.Replace(colliderObject("c", 100, 100, 40, 20, 0, 0),
			`"Scale":{"X":1,"Y":1}`, `"Scale":{"X":2,"Y":2}`, 1)
		f, px := gizmoFixture(t, obj)
		f.s.Select("c")
		f.gesture(px(180, 120), px(190, 120))
		if got := f.collider("c").Size; got != v2(45, 20) {
			t.Errorf("Size = %v, want (45, 20)", got)
		}
	})
}

func TestColliderResizeSnapAndMinimum(t *testing.T) {
	f, px := gizmoFixture(t, colliderObject("c", 100, 100, 40, 20, 0, 0))
	f.s.SetSnap(SnapGrid)
	f.s.Select("c")
	f.gesture(px(140, 110), px(150, 110))
	if got := f.collider("c").Size.X; got != 44 {
		t.Errorf("snapped Size.X = %v, want 44", got)
	}

	f, px = gizmoFixture(t, colliderObject("c", 100, 100, 2, 2, 0, 0))
	f.s.Select("c")
	f.gesture(px(100, 101), px(500, 101))
	if got := f.collider("c").Size.X; got != 1 {
		t.Errorf("minimum Size.X = %v, want 1", got)
	}

	f, px = gizmoFixture(t, colliderObject("c", 100, 100, 0, 20, 0, 0))
	f.s.Select("c")
	f.gesture(px(100, 110), px(110, 110))
	if got := f.collider("c").Size.X; got < 1 {
		t.Errorf("zero Size.X was not written out: %v", got)
	}
}

func TestColliderResizeStageRootAndGizmoScale(t *testing.T) {
	f, px := stageGizmoFixture(t, colliderObject("root", 100, 100, 200, 100, 0, 0))
	f.s.Select("root")
	if _, ok := f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(100, 100))); ok {
		t.Error("a stage-root knob that moves Pos")
	}
	if e, ok := f.s.nineSliceKnobAt(f.e.LogicalToWindow(px(300, 200))); !ok || e != edgeRight|edgeBottom {
		t.Errorf("bottom-right knob = %v %v, want right|bottom", e, ok)
	}

	f, px = gizmoFixture(t, colliderObject("c", 100, 100, 200, 100, 0, 0))
	f.s.Select("c")
	far := f.e.LogicalToWindow(px(200, 200)).Add(v2(10, 0))
	if _, ok := f.s.nineSliceKnobAt(far); ok {
		t.Error("a press 10 pixels away grabbed a collider knob at scale 1")
	}
	f.s.SetGizmoScale(3)
	if e, ok := f.s.nineSliceKnobAt(far); !ok || e != edgeBottom {
		t.Errorf("at gizmo scale 3: %v %v, want bottom", e, ok)
	}
}

func TestColliderResizePanelPrecedence(t *testing.T) {
	f, px := gizmoFixture(t, `{"id":"both","components":{"Transform":{"Pos":{"X":100,"Y":100}},"NineSlice":{"ID":"box.png","Size":{"X":40,"Y":20},"Origin":{"X":0,"Y":0}},"Collider":{"Shape":0,"Size":{"X":80,"Y":60}}}}`)
	f.s.Select("both")
	target, _, ok := f.s.resizeTarget()
	if !ok || target.key != NineSliceKey {
		t.Fatalf("resize target = %#v %v, want NineSlice", target, ok)
	}
	f.gesture(px(140, 110), px(150, 110))
	if got := ecs.GetComp[gfx.NineSlice](f.e.World(), f.entity("both")).Size; got.X != 50 {
		t.Errorf("NineSlice.Size = %v, want X=50", got)
	}
	if got := f.collider("both").Size; got != v2(80, 60) {
		t.Errorf("Collider.Size changed to %v", got)
	}
}

func TestColliderResizeOverride(t *testing.T) {
	files := testFiles(t)
	files["box.prefab.json"] = &fstest.MapFile{Data: []byte(doc(colliderObject("root", 0, 0, 40, 20, 0, 0)))}
	f := newFixtureFS(t, Config{}, files)
	f.open(doc(`{"id":"instance","runtime/prefab":"box.prefab.json","components":{"Transform":{"Pos":{"X":100,"Y":100}}}}`))
	if err := f.waitApplied(); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.unzoom()
	f.update()
	f.s.Select("instance")
	px := func(x, y float32) gfx.Vec2 {
		return f.e.Camera().WorldToScreen(gfx.Vec2{X: x, Y: y}, image.Pt(screenW, screenH))
	}
	f.gesture(px(140, 110), px(150, 110))
	ed := f.lastEdit()
	if !ed.Override || ed.Component != ColliderKey || !strings.Contains(string(ed.JSON), `"Size":{"X":50}`) {
		t.Errorf("edit %+v %s %s, want a Collider override with Size.X 50", ed.Override, ed.Component, ed.JSON)
	}
}

func TestColliderResizeChild(t *testing.T) {
	child := `{"id":"c","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Parent":{"Entity":"p","Local":{"Pos":{"X":10,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":1,"YSortSide":0}},` +
		`"Collider":{"Shape":0,"Size":{"X":40,"Y":20}}}}`
	f, px := gizmoFixture(t, visual("p", 100, 0, 0), child)
	f.settle()
	f.s.Select("c")
	f.events = nil
	f.gesture(px(110, 10), px(100, 10))
	if got := f.collider("c").Size; got != v2(50, 20) {
		t.Errorf("Size = %v, want (50, 20)", got)
	}
	var comps []string
	for _, ev := range f.events {
		if e, ok := ev.(Edit); ok {
			comps = append(comps, e.Component)
		}
	}
	if len(comps) != 2 || comps[0] != ParentKey || comps[1] != ColliderKey {
		t.Fatalf("edits %v, want Parent then Collider", comps)
	}
	if got := f.parent("c").Local.Pos; got != v2(0, 0) {
		t.Errorf("Local.Pos = %v, want (0, 0)", got)
	}
}

func TestColliderCircleResizeOverride(t *testing.T) {
	files := testFiles(t)
	files["box.prefab.json"] = &fstest.MapFile{Data: []byte(doc(`{"id":"root","components":{"Transform":{"Pos":{"X":0,"Y":0}},"Collider":{"Shape":1,"Size":{"X":20,"Y":3}}}}`))}
	f := newFixtureFS(t, Config{}, files)
	f.open(doc(`{"id":"instance","runtime/prefab":"box.prefab.json","components":{"Transform":{"Pos":{"X":100,"Y":100}}}}`))
	if err := f.waitApplied(); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.unzoom()
	f.update()
	f.s.Select("instance")
	px := func(x, y float32) gfx.Vec2 {
		return f.e.Camera().WorldToScreen(gfx.Vec2{X: x, Y: y}, image.Pt(screenW, screenH))
	}
	f.gesture(px(120, 100), px(130, 100))
	ed := f.lastEdit()
	if !ed.Override || ed.Component != ColliderKey || !strings.Contains(string(ed.JSON), `"Size":{"X":30}`) {
		t.Errorf("edit %+v %s %s, want a Collider override with Size.X 30", ed.Override, ed.Component, ed.JSON)
	}
}

func TestColliderCircleResizeAttached(t *testing.T) {
	child := `{"id":"c","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Parent":{"Entity":"p","Local":{"Pos":{"X":10,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":1,"YSortSide":0}},` +
		`"Collider":{"Shape":1,"Offset":{"X":2,"Y":0},"Size":{"X":20,"Y":3}}}}`
	f, px := gizmoFixture(t, visual("p", 100, 0, 0), child)
	f.settle()
	f.s.Select("c")
	f.events = nil
	f.gesture(px(132, 0), px(142, 0))
	if got := f.collider("c").Size; got != v2(30, 3) {
		t.Errorf("Size = %v, want (30, 3)", got)
	}
	for _, ev := range f.events {
		if e, ok := ev.(Edit); ok && (e.Component == ParentKey || e.Component == "Transform") {
			t.Errorf("circle resize emitted placement edit: %+v", e)
		}
	}
}
