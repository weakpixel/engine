package game

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/camera"
	"github.com/weakpixel/engine/gfx"
)

// TestScreenAndCameraComponentsInLevels loads ScreenSprite, ScreenNineSlice
// and CameraTarget from a level: their asset keys resolve to handles like a
// Sprite's, although the types are defined from Sprite and NineSlice.
func TestScreenAndCameraComponentsInLevels(t *testing.T) {
	fsys := mapFiles(t)
	fsys["hud.json"] = &fstest.MapFile{Data: []byte(`{"objects":[{"id":"hud","class":"Visual","components":{` +
		`"Transform":{"Pos":{"X":4,"Y":6}},"Sprite":{},` +
		`"ScreenSprite":{"ID":"t.png","Layer":3},` +
		`"ScreenNineSlice":{"ID":"t.png","Size":{"X":40,"Y":20}},` +
		`"CameraTarget":{"Priority":2}}}]}`)}
	e := New(Config{NoAudio: true, InlineAssets: true, FS: fsys, OnAssetError: func(err error) { t.Error(err) }})
	defer e.Close()

	l, err := e.LoadLevel("hud.json")
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, l.Spawned, func() {})
	w, hud := e.World(), l.Objects()[0].Entity
	if s := ecs.GetComp[gfx.ScreenSprite](w, hud); s == nil || s.ID.IsZero() || s.Layer != 3 {
		t.Errorf("ScreenSprite = %+v", s)
	}
	if n := ecs.GetComp[gfx.ScreenNineSlice](w, hud); n == nil || n.ID.IsZero() || n.Size != (gfx.Vec2{X: 40, Y: 20}) {
		t.Errorf("ScreenNineSlice = %+v", n)
	}
	if c := ecs.GetComp[camera.Target](w, hud); c == nil || c.Priority != 2 {
		t.Errorf("CameraTarget = %+v", c)
	}
}
