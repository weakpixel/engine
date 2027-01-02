package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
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
		{"anchor of a static camera", camera.Settings{Mode: camera.FollowStatic, Anchor: gfx.Vec2{X: 300, Y: 400}, Anchored: true}, 1,
			gfx.Rect{Min: gfx.Vec2{X: 140, Y: 310}, Max: gfx.Vec2{X: 460, Y: 490}}},
		{"anchor at the edge", camera.Settings{Mode: camera.FollowStatic, Anchor: gfx.Vec2{X: 100, Y: 560}, Anchored: true}, 1,
			gfx.Rect{Min: gfx.Vec2{X: 100, Y: 380}, Max: gfx.Vec2{X: 420, Y: 560}}},
		{"anchor of another mode", camera.Settings{Anchor: gfx.Vec2{X: 300, Y: 400}, Anchored: true}, 1,
			gfx.Rect{Min: gfx.Vec2{X: 260, Y: 290}, Max: gfx.Vec2{X: 580, Y: 470}}},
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
		`"id":"start","name":"Start","camera":{"mode":"static","zoom":{"mode":"fixed","value":2}},`, 1)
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

// staticRoom opens the room start, 64 by 32 at (-64, 32), with a static
// camera and a game screen of 16 by 8.
func staticRoom(t *testing.T, block string, objects ...string) *fixture {
	t.Helper()
	text := strings.Replace(worldText(startAt, "[0]", objects...), `"id":"start","name":"Start",`,
		`"id":"start","name":"Start","camera":`+block+`,`, 1)
	f := worldFixture(t, "w.world.json#start", text)
	f.s.cfg.Screen = image.Pt(16, 8)
	f.s.SetRoomCameraDrag(true)
	f.update()
	f.events = nil
	return f
}

func (f *fixture) cameraDrags() (drags []RoomCamera) {
	for _, ev := range f.events {
		if c, ok := ev.(RoomCamera); ok {
			drags = append(drags, c)
		}
	}
	return drags
}

// TestDragStaticCamera: the cross of a static camera follows the cursor by
// whole pixels, as far as its view stays in the room, and one drag is one
// event.
func TestDragStaticCamera(t *testing.T) {
	f := staticRoom(t, `{"mode":"static"}`)
	at := func(x, y float32) gfx.Vec2 { return gfx.Vec2{X: x, Y: y} }
	f.dragWorld(at(-32, 48), at(-42.2, 52.1))
	if got := f.cameraDrags(); len(got) != 1 || got[0] != (RoomCamera{Room: "start", At: at(22, 20)}) {
		t.Fatalf("events %+v, want one at (22, 20)", got)
	}
	if c, ok := f.s.staticCamera(); !ok || c != at(-42, 52) {
		t.Errorf("the cross is at %v, want (-42, 52)", c)
	}
	// The view of 16 by 8 stops at the room's corner.
	f.events = nil
	f.dragWorld(at(-42, 52), at(-300, 300))
	if got := f.cameraDrags(); len(got) != 1 || got[0].At != at(8, 28) {
		t.Errorf("events %+v, want one at (8, 28)", got)
	}
	f.events = nil
	f.clickWorld(at(-56, 60))
	f.dragWorld(at(-20, 40), at(-24, 44)) // beside the cross
	f.s.SetRoomCameraDrag(false)
	f.dragWorld(at(-56, 60), at(-40, 44))
	if got := f.cameraDrags(); len(got) != 0 {
		t.Errorf("events %+v, want none", got)
	}
}

func TestStaticCameraOnlyInItsMode(t *testing.T) {
	f := staticRoom(t, `{"mode":"smooth","anchor":{"x":10,"y":10}}`)
	f.dragWorld(gfx.Vec2{X: -32, Y: 48}, gfx.Vec2{X: -42, Y: 52})
	if got := f.cameraDrags(); len(got) != 0 {
		t.Errorf("events %+v, want none", got)
	}
}

// TestCameraZoneFrameFits: the frame of a zone with a fit mode shows what the
// zone fits, not the room's zoom.
func TestCameraZoneFrameFits(t *testing.T) {
	f := staticRoom(t, `{"mode":"smooth"}`, `{"id":"zone","layer":"back","components":{"CameraZone":{}}}`)
	area := gfx.Rect{Max: gfx.Vec2{X: 24, Y: 16}}
	width := func(z camera.Zone) float32 {
		z.Size = area.Max
		v, ok := f.s.zoneView(z, area)
		if !ok {
			t.Fatalf("no frame for %+v", z)
		}
		return v.frame.W()
	}
	fit, twice := width(camera.Zone{ZoomMode: camera.ZoomFit}), width(camera.Zone{Zoom: 2})
	if fit == twice || fit < area.Max.X {
		t.Errorf("the fitting frame is %v wide, a zoom of 2 shows %v, the zone is %v", fit, twice, area.Max.X)
	}
}

// TestCameraZoneResize: a zone has the knobs of a collider, and the frame of
// a selected zone is one game screen in its middle.
func TestCameraZoneResize(t *testing.T) {
	zone := `{"id":"zone","layer":"back","components":{"Transform":{"Pos":{"X":8,"Y":8}},"CameraZone":{"Size":{"X":24,"Y":16},"Zoom":2}}}`
	f := staticRoom(t, `{"mode":"smooth"}`, zone)
	f.s.Select("zone")
	f.events = nil
	f.dragWorld(gfx.Vec2{X: -32, Y: 56}, gfx.Vec2{X: -24, Y: 60})
	z := ecs.GetComp[camera.Zone](f.e.World(), f.entity("zone"))
	if z.Size != (gfx.Vec2{X: 32, Y: 20}) {
		t.Errorf("size %v, want (32, 20)", z.Size)
	}
	if ev := f.lastEdit(); ev.Component != CameraZoneKey || !strings.Contains(string(ev.JSON), `"X":32`) {
		t.Errorf("edit %+v", ev)
	}
	area := z.Rect(gfx.Vec2{X: -56, Y: 40})
	v, ok := f.s.zoneView(*z, area)
	if want := (gfx.Rect{Min: gfx.Vec2{X: -44, Y: 48}, Max: gfx.Vec2{X: -36, Y: 52}}); !ok || v.frame != want || v.zoom != 2 {
		t.Errorf("view %+v, want %v at zoom 2", v, want)
	}
	if ic := markerIconFor(f.e.World(), f.entity("zone")); ic.component != CameraZoneKey {
		t.Errorf("icon of %q", ic.component)
	}
}
