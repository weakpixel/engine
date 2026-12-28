package editor

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/gfx"
)

func TestCameraFrame(t *testing.T) {
	room := gfx.Rect{Min: gfx.Vec2{X: 100, Y: 200}, Max: gfx.Vec2{X: 740, Y: 560}} // 640x360, center (420, 380)
	view := gfx.Vec2{X: 320, Y: 180}
	tests := []struct {
		name   string
		set    camera.Settings
		manual float32
		want   gfx.Rect
	}{
		{"no policy shows one screen at the game's zoom", camera.Settings{}, 1,
			gfx.Rect{Min: gfx.Vec2{X: 260, Y: 290}, Max: gfx.Vec2{X: 580, Y: 470}}},
		{"manual zoom of the game", camera.Settings{}, 2,
			gfx.Rect{Min: gfx.Vec2{X: 340, Y: 335}, Max: gfx.Vec2{X: 500, Y: 425}}},
		{"unset manual zoom is 1", camera.Settings{}, 0,
			gfx.Rect{Min: gfx.Vec2{X: 260, Y: 290}, Max: gfx.Vec2{X: 580, Y: 470}}},
		{"fixed", camera.Settings{Zoom: camera.Zoom{Mode: camera.ZoomFixed, Value: 4}}, 1,
			gfx.Rect{Min: gfx.Vec2{X: 380, Y: 357.5}, Max: gfx.Vec2{X: 460, Y: 402.5}}},
		{"fit shows the whole room", camera.Settings{Zoom: camera.Zoom{Mode: camera.ZoomFit}}, 1, room},
		{"fill", camera.Settings{Zoom: camera.Zoom{Mode: camera.ZoomFill}}, 1, room},
		{"fit-width on a taller room", camera.Settings{Zoom: camera.Zoom{Mode: camera.ZoomFitWidth}}, 1, gfx.Rect{
			Min: gfx.Vec2{X: 100, Y: 380 - 180}, Max: gfx.Vec2{X: 740, Y: 380 + 180}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := cameraFrame(room, view, tc.set, tc.manual); got != tc.want {
				t.Errorf("frame = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWorldCameraPlayStop: the room's camera block is on the rig while the
// room is open; Play shows the game camera of the block (a static camera
// at the room's center, at the fixed zoom), and Stop gives the editor
// camera back.
func TestWorldCameraPlayStop(t *testing.T) {
	text := strings.Replace(worldText(startAt, "[0]"), `"id":"start","name":"Start",`,
		`"id":"start","name":"Start","runtime/camera":{"mode":"static","zoom":{"mode":"fixed","value":2}},`, 1)
	f := worldFixture(t, "w.world.json#start", text)
	if got := f.s.world.camera; got.Mode != "static" || got.Zoom == nil || got.Zoom.Value != 2 {
		t.Fatalf("session camera block = %+v", got)
	}
	rig := f.e.CameraRig()

	editCam := *f.e.Camera()
	editCam.Pos, editCam.Zoom = gfx.Vec2{X: 7, Y: 7}, 3
	*f.e.Camera() = editCam
	f.update()
	if cam := f.e.Camera(); cam.Pos != editCam.Pos || cam.Zoom != editCam.Zoom {
		t.Fatalf("edit mode moved the camera: %+v", *cam)
	}

	f.s.Play()
	// The overview loaded every room, the last one's block was on the rig;
	// Play puts the open room's there.
	if rig.Mode != camera.FollowStatic || rig.Zoom.Mode != camera.ZoomFixed {
		t.Fatalf("Play: rig settings = %+v", rig.Settings())
	}
	f.update()
	f.update()
	// Room start: position (-64, 32), size 64x32: center (-32, 48).
	if cam := f.e.Camera(); cam.Zoom != 2 || cam.Pos != (gfx.Vec2{X: -32, Y: 48}) {
		t.Errorf("Play: camera pos %v zoom %v, want (-32, 48) at 2", cam.Pos, cam.Zoom)
	}
	f.s.Stop()
	if cam := f.e.Camera(); cam.Pos != editCam.Pos || cam.Zoom != editCam.Zoom {
		t.Errorf("Stop: camera pos %v zoom %v, want the editor's %v at %v", cam.Pos, cam.Zoom, editCam.Pos, editCam.Zoom)
	}
}
