package game

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/camera"
	"github.com/weakpixel/engine/gfx"
)

// TestScreenAndCameraComponentsInLevels loads ScreenSpace and CameraTarget
// from a level, next to the Sprite and NineSlice they apply to.
func TestScreenAndCameraComponentsInLevels(t *testing.T) {
	fsys := mapFiles(t)
	fsys["hud.json"] = &fstest.MapFile{Data: []byte(`{"objects":[{"id":"hud","class":"Visual","components":{` +
		`"Transform":{"Pos":{"X":4,"Y":6}},"Sprite":{"ID":"t.png","Layer":3},` +
		`"NineSlice":{"ID":"t.png","Size":{"X":40,"Y":20}},"ScreenSpace":{},` +
		`"CameraTarget":{"Priority":2}}}]}`)}
	e := New(Config{NoAudio: true, InlineAssets: true, FS: fsys, OnAssetError: func(err error) { t.Error(err) }})
	defer e.Close()

	l, err := e.LoadLevel("hud.json")
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, l.Spawned, func() {})
	w, hud := e.World(), l.Objects()[0].Entity
	if !ecs.HasComp[gfx.ScreenSpace](w, hud) {
		t.Error("ScreenSpace missing")
	}
	if n := ecs.GetComp[gfx.NineSlice](w, hud); n == nil || n.ID.IsZero() || n.Size != (gfx.Vec2{X: 40, Y: 20}) {
		t.Errorf("NineSlice = %+v", n)
	}
	if c := ecs.GetComp[camera.Target](w, hud); c == nil || c.Priority != 2 {
		t.Errorf("CameraTarget = %+v", c)
	}
}
