//go:build ebitentest

package game

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/fxfile"
	"github.com/weakpixel/engine/gfx"
)

func TestScreenParticlePixels(t *testing.T) {
	e := New(Config{NoAudio: true, Width: 64, Height: 32, FS: fxFiles(fxfile.Emitter{Burst: 1, LifeMin: 10, LifeMax: 10})})
	t.Cleanup(e.Close)
	en := spawnEmitter(t, e)
	ecs.SetComp(e.World(), en, gfx.ScreenSpace{})
	ecs.GetComp[gfx.Transform](e.World(), en).Pos = gfx.Vec2{X: 16, Y: 12}
	dst := ebiten.NewImage(64, 32)
	defer dst.Deallocate()
	for _, x := range []float32{640, -320} {
		e.Camera().Pos.X = x
		e.Camera().Zoom = 2
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		dst.Clear()
		e.Draw(dst)
		if got, background := rgba(dst, 16, 12), rgba(dst, 60, 28); got == background {
			t.Errorf("camera %v: particle pixel matches background %v", x, got)
		}
	}
}
