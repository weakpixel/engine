package editor

import (
	"strings"
	"testing"
)

// TestStopResetsWorldLayers: the visibility and the effect a game gives a
// layer during Play end with it, and the editor's own eye stays.
func TestStopResetsWorldLayers(t *testing.T) {
	text := strings.Replace(worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2)),
		`{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","effect":{"params":[1,0,0,0]}}`, 1)
	f := worldFixtureFiles(t, "w.world.json#start", text, map[string]string{"w.world.json": text})
	if err := f.s.SetWorldLayerHidden("back", true); err != nil {
		t.Fatal(err)
	}
	param := func() float32 {
		t.Helper()
		g, ok := f.e.WorldLayerGroup("actors")
		if !ok {
			t.Fatal("actors has no group")
		}
		return f.e.Groups().Options(g).Params[0]
	}

	f.s.Play()
	f.update()
	f.e.SetWorldLayerVisible("actors", false)
	g, _ := f.e.WorldLayerGroup("actors")
	o := f.e.Groups().Options(g)
	o.Params[0] = 5
	f.e.Groups().Set(g, o)
	f.update()
	if param() != 5 {
		t.Fatal("the change did not last while playing")
	}

	f.s.Stop()
	f.update()
	if !f.e.WorldLayerVisible("actors") || param() != 1 {
		t.Errorf("after Stop: actors visible %v, param %v", f.e.WorldLayerVisible("actors"), param())
	}
	if !f.s.WorldLayerHidden("back") || !f.e.Layers().Hidden(0) {
		t.Error("Stop undid the editor's eye")
	}
}
