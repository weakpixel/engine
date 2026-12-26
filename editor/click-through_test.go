package editor

import (
	"slices"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// overlapFixture opens a room with three objects on one spot: low on the
// layer back, mid and top on actors. The returned point is on all of them,
// away from the gizmos of a selected one; center is their position.
func overlapFixture(t *testing.T) (f *fixture, p, center gfx.Vec2) {
	t.Helper()
	f = worldFixture(t, "w.world.json#start", worldText(startAt, "[0]",
		worldObject("low", "back", 10, 8, 0), worldObject("mid", "actors", 10, 8, 0), worldObject("top", "actors", 10, 8, 1)))
	f.update()
	f.unzoom()
	center = f.pos("low")
	return f, center.Add(gfx.Vec2{X: -7, Y: -3}), center
}

func (f *fixture) wantSelected(what string, want ...string) {
	f.t.Helper()
	if got := f.s.Selected(); !slices.Equal(got, want) {
		f.t.Errorf("%s: selected %q, want %q", what, got, want)
	}
}

func TestClickThrough(t *testing.T) {
	for _, tc := range []struct {
		name, band string
		want       []string
	}{
		{"no current layer", "", []string{"top", "mid", "low", "top"}},
		{"front layer", "actors", []string{"top", "mid", "low", "top"}},
		{"back layer first", "back", []string{"low", "top", "mid", "low"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, center := overlapFixture(t)
			if err := f.s.SetBand(tc.band); err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				f.clickWorld(p)
				f.wantSelected("click", want)
			}
			// On the object's position the second click hits a gizmo.
			f.s.Select()
			for _, want := range tc.want {
				f.clickWorld(center)
				f.wantSelected("click on the gizmo", want)
			}
			if n := f.edits(); n != 0 {
				t.Errorf("%d edits from clicks", n)
			}
		})
	}
}

// TestClickThroughStartsOver: only a click on the same spot goes on.
func TestClickThroughStartsOver(t *testing.T) {
	for _, tc := range []struct {
		name    string
		between func(f *fixture)
		want    string
	}{
		{"nothing between", func(*fixture) {}, "mid"},
		{"click on empty space", func(f *fixture) { f.clickWorld(gfx.Vec2{X: -20, Y: 60}) }, "top"},
		{"drag elsewhere", func(f *fixture) { f.dragWorld(gfx.Vec2{X: -20, Y: 60}, gfx.Vec2{X: -10, Y: 62}) }, "top"},
		{"low selected by the host", func(f *fixture) { f.s.Select("low") }, "top"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, _ := overlapFixture(t)
			f.clickWorld(p)
			tc.between(f)
			f.clickWorld(p)
			f.wantSelected("second click", tc.want)
		})
	}

	f, p, _ := overlapFixture(t)
	f.clickWorld(p)
	f.clickWorld(p.Add(gfx.Vec2{X: 14}))
	f.wantSelected("click on another spot of the same objects", "top")
}

// TestDragCovered: a press on the selected object drags it, although others
// cover it.
func TestDragCovered(t *testing.T) {
	f, p, center := overlapFixture(t)
	f.s.Select("low")
	f.dragWorld(p, p.Add(gfx.Vec2{X: 5, Y: 6}))
	f.wantSelected("drag", "low")
	if got, want := f.pos("low"), center.Add(gfx.Vec2{X: 5, Y: 6}); got != want {
		t.Errorf("low at %v, want %v", got, want)
	}
	if f.pos("top") != center || f.pos("mid") != center {
		t.Error("the drag moved an object that covers the selected one")
	}
}

func TestShiftClickTogglesFirst(t *testing.T) {
	f, p, _ := overlapFixture(t)
	f.s.Select("low")
	f.keys(input.KeyShiftLeft)
	f.clickWorld(p)
	f.wantSelected("shift click", "low", "top")
	f.clickWorld(p)
	f.wantSelected("shift click again", "low")
}

// TestPickHiddenLayers: what the view does not show is neither clicked nor
// boxed.
func TestPickHiddenLayers(t *testing.T) {
	for _, tc := range []struct {
		name string
		hide func(f *fixture) error
	}{
		{"by the editor", func(f *fixture) error { return f.s.SetWorldLayerHidden("actors", true) }},
		{"by the game", func(f *fixture) error { f.e.SetWorldLayerVisible("actors", false); return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, center := overlapFixture(t)
			if err := tc.hide(f); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				f.clickWorld(p)
				f.wantSelected("click", "low")
			}
			f.s.Select()
			f.dragWorld(center.Add(gfx.Vec2{X: 20, Y: 14}), center.Sub(gfx.Vec2{X: 1, Y: 1}))
			f.wantSelected("box", "low")
		})
	}
}

// TestPickMarkerIcon: a marker icon is drawn over the picture, so it is
// picked before art on a higher layer, unless its layer is hidden in the
// editor or the art is on the current layer.
func TestPickMarkerIcon(t *testing.T) {
	spawn := `{"id":"spawn","layer":"back","components":{"Transform":{"Pos":{"X":10,"Y":8}}}}`
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", spawn, worldObject("art", "actors", 10, 8, 0)))
	f.update()
	f.unzoom()
	p := f.pos("art")
	pick := func(what, want string) {
		t.Helper()
		if id, _ := f.s.Pick(p); id != want {
			t.Errorf("%s: picked %q, want %q", what, id, want)
		}
	}
	pick("icon over art", "spawn")
	f.e.SetWorldLayerVisible("back", false)
	pick("icon on a layer the game hides", "spawn")
	if err := f.s.SetBand("actors"); err != nil {
		t.Fatal(err)
	}
	pick("art on the current layer", "art")
	if err := f.s.SetBand(""); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetWorldLayerHidden("back", true); err != nil {
		t.Fatal(err)
	}
	pick("icon hidden in the editor", "art")
}
