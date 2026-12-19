package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// stageGizmoFixture is gizmoFixture for a prefab stage: the first object is
// the root.
func stageGizmoFixture(t *testing.T, objs ...string) (*fixture, func(x, y float32) gfx.Vec2) {
	t.Helper()
	f := newFixture(t, Config{Stage: &Stage{Grid: 16}})
	f.open(doc(objs...))
	f.settle()
	f.unzoom()
	f.update()
	return f, func(x, y float32) gfx.Vec2 {
		return f.e.Camera().WorldToScreen(gfx.Vec2{X: x, Y: y}, image.Pt(screenW, screenH))
	}
}

// The root of a prefab stage stays where it is: dragging its body or the
// place of its move arrows changes nothing and reports nothing, while its
// rotate and scale gizmos work. In a level the same drags move the object.
func TestPrefabStageRootStays(t *testing.T) {
	root := visual("knight", 0, 0, 1)

	t.Run("body drag", func(t *testing.T) {
		f, px := stageGizmoFixture(t, root)
		f.s.Select("knight")
		f.gesture(px(0, 0), px(30, 10))
		if got := f.pos("knight"); got != (gfx.Vec2{}) {
			t.Errorf("root moved to %v", got)
		}
		if f.edits() != 0 {
			t.Errorf("%d edits, want none", f.edits())
		}
	})
	t.Run("arrow drag", func(t *testing.T) {
		f, px := stageGizmoFixture(t, root)
		f.s.Select("knight")
		o := px(0, 0)
		// Where the X arrow would be. The press is on the sprite instead and
		// must not move it either.
		f.gesture(gfx.Vec2{X: o.X + handleLen/2, Y: o.Y}, gfx.Vec2{X: o.X + handleLen/2 + 25, Y: o.Y})
		if got := f.pos("knight"); got != (gfx.Vec2{}) {
			t.Errorf("root moved to %v", got)
		}
		if f.edits() != 0 {
			t.Errorf("%d edits, want none", f.edits())
		}
	})
	t.Run("rotate", func(t *testing.T) {
		f, px := stageGizmoFixture(t, root)
		f.s.Select("knight")
		o := px(0, 0)
		f.gesture(gfx.Vec2{X: o.X + rotateRadius, Y: o.Y}, gfx.Vec2{X: o.X, Y: o.Y + 30})
		ed := f.lastEdit()
		if ed.ID != "knight" || ed.Component != TransformKey || !strings.Contains(string(ed.JSON), `"Rot":1.5707`) {
			t.Errorf("edit %+v (%s), want knight's Transform with Rot pi/2", ed, ed.JSON)
		}
	})
	t.Run("scale", func(t *testing.T) {
		f, px := stageGizmoFixture(t, root)
		f.s.Select("knight")
		o := px(0, 0)
		f.gesture(gfx.Vec2{X: o.X + scaleOffset, Y: o.Y + scaleOffset}, gfx.Vec2{X: o.X + 2*scaleOffset, Y: o.Y + 2*scaleOffset})
		if got := f.transform("knight").Scale; got.X <= 1 {
			t.Errorf("Scale %v, want it grown", got)
		}
	})
	t.Run("level object moves", func(t *testing.T) {
		f, px := gizmoFixture(t, root)
		f.s.Select("knight")
		f.gesture(px(0, 0), px(30, 0))
		if got := f.pos("knight").X; got != 30 {
			t.Errorf("object at %v, want 30", got)
		}
		if f.edits() != 1 {
			t.Errorf("%d edits, want 1", f.edits())
		}
	})
}

// A drag of a selection that includes the root moves only the other
// objects, and an object attached to the root reports its Parent's Local.
func TestPrefabStageDragWithRoot(t *testing.T) {
	for _, grab := range []string{"knight", "sword"} {
		t.Run("grab "+grab, func(t *testing.T) {
			f, px := stageGizmoFixture(t, visual("knight", 0, 0, 1), kid("sword", 50, "knight", 2), kid("shield", -50, "knight", 2))
			f.s.Select("knight", "sword", "shield")
			from := px(0, 0)
			if grab == "sword" {
				from = px(50, 0)
			}
			f.gesture(from, gfx.Vec2{X: from.X + 20, Y: from.Y})
			f.update()
			if got := f.pos("knight"); got != (gfx.Vec2{}) {
				t.Errorf("root moved to %v", got)
			}
			if got := f.parent("sword").Local.Pos.X; got != 70 {
				t.Errorf("sword's Local.Pos.X = %v, want 70", got)
			}
			if got := f.parent("shield").Local.Pos.X; got != -30 {
				t.Errorf("shield's Local.Pos.X = %v, want -30", got)
			}
			for _, id := range []string{"sword", "shield"} {
				found := false
				for _, ev := range f.events {
					if e, ok := ev.(Edit); ok && e.ID == id && e.Component == ParentKey {
						found = true
					}
				}
				if !found {
					t.Errorf("no Parent edit for %s", id)
				}
			}
			for _, ev := range f.events {
				if e, ok := ev.(Edit); ok && e.ID == "knight" {
					t.Errorf("edit for the root: %+v", e)
				}
			}
		})
	}
}
