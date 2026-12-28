package camera

import (
	"image"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

func TestZoomTarget(t *testing.T) {
	view := vec(320, 180)
	wide := gfx.Rect{Max: vec(640, 180)} // 2:1 wide, view is 16:9
	tall := gfx.Rect{Max: vec(160, 360)} // portrait
	tests := []struct {
		name   string
		z      Zoom
		bounds gfx.Rect
		want   float32
	}{
		{"manual", Zoom{}, wide, 0},
		{"manual explicit", Zoom{Mode: ZoomManual}, wide, 0},
		{"fixed", Zoom{Mode: ZoomFixed, Value: 3}, gfx.Rect{}, 3},
		{"fixed integer", Zoom{Mode: ZoomFixed, Value: 2.7, Integer: true}, gfx.Rect{}, 2},
		{"fit wide", Zoom{Mode: ZoomFit}, wide, 0.5},
		{"fit tall", Zoom{Mode: ZoomFit}, tall, 0.5},
		{"fill wide", Zoom{Mode: ZoomFill}, wide, 1},
		{"fill tall", Zoom{Mode: ZoomFill}, tall, 2},
		{"fit-width", Zoom{Mode: ZoomFitWidth}, tall, 2},
		{"fit-height", Zoom{Mode: ZoomFitHeight}, tall, 0.5},
		{"fit without bounds", Zoom{Mode: ZoomFit}, gfx.Rect{}, 0},
		{"integer rounds down", Zoom{Mode: ZoomFill, Integer: true}, gfx.Rect{Max: vec(100, 100)}, 3},
		{"integer below one is 1/n", Zoom{Mode: ZoomFit, Integer: true}, gfx.Rect{Max: vec(1000, 1000)}, 1.0 / 6},
		{"integer exactly one", Zoom{Mode: ZoomFit, Integer: true}, gfx.Rect{Max: vec(320, 180)}, 1},
		{"integer 1/n rounds the zoom down", Zoom{Mode: ZoomFit, Integer: true}, gfx.Rect{Max: vec(560, 300)}, 0.5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.z.For(tc.bounds, view)
			if d := got - tc.want; d > 1e-5 || d < -1e-5 {
				t.Errorf("target = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestZoomCheck(t *testing.T) {
	mustPanic(t, `camera: unknown zoom mode "stretch"`, func() { Zoom{Mode: "stretch"}.Check() })
	mustPanic(t, "camera: fixed zoom needs a positive Value", func() { Zoom{Mode: ZoomFixed}.Check() })
	Zoom{}.Check()
	Zoom{Mode: ZoomFixed, Value: 1}.Check()
}

func TestSystemZoomManualLeavesZoom(t *testing.T) {
	s := newScene(t, &Rig{Bounds: gfx.Rect{Max: vec(1000, 1000)}})
	s.cam.Zoom = 3
	s.spawn(vec(10, 10), Target{})
	s.tick()
	if s.cam.Zoom != 3 {
		t.Errorf("Zoom = %v, want the game's 3", s.cam.Zoom)
	}
}

func TestSystemZoomFit(t *testing.T) {
	s := newScene(t, &Rig{Zoom: Zoom{Mode: ZoomFit}, Bounds: gfx.Rect{Max: vec(640, 360)}})
	s.spawn(vec(10, 10), Target{})
	s.tick()
	if s.cam.Zoom != 0.5 {
		t.Fatalf("Zoom = %v, want 0.5", s.cam.Zoom)
	}
	// The whole room is visible: the clamp centers the camera.
	if !near(s.cam.Pos, vec(320, 180), 0.01) {
		t.Errorf("Pos = %v, want the room center (320, 180)", s.cam.Pos)
	}
}

func TestSystemZoomFollowsResizeAndViewport(t *testing.T) {
	s := newScene(t, &Rig{Zoom: Zoom{Mode: ZoomFit}, Bounds: gfx.Rect{Max: vec(640, 360)}})
	s.spawn(vec(10, 10), Target{})
	s.tick()
	// A window resize.
	s.sys.screen.Size = image.Pt(1280, 720)
	s.tick()
	if s.cam.Zoom != 2 {
		t.Errorf("after a resize Zoom = %v, want 2", s.cam.Zoom)
	}
	// A custom viewport counts.
	s.cam.Viewport = image.Rect(0, 0, 640, 360)
	s.tick()
	if s.cam.Zoom != 1 {
		t.Errorf("with a viewport Zoom = %v, want 1", s.cam.Zoom)
	}
}

func TestSystemZoomFixedAndWithoutTarget(t *testing.T) {
	s := newScene(t, &Rig{Zoom: Zoom{Mode: ZoomFixed, Value: 4}})
	s.tick() // no target, no bounds
	if s.cam.Zoom != 4 {
		t.Errorf("Zoom = %v, want 4", s.cam.Zoom)
	}
}

func TestSystemZoomFitWithoutBoundsKeepsZoom(t *testing.T) {
	s := newScene(t, &Rig{Zoom: Zoom{Mode: ZoomFit}})
	s.cam.Zoom = 2
	s.tick()
	if s.cam.Zoom != 2 {
		t.Errorf("Zoom = %v, want 2", s.cam.Zoom)
	}
}

func TestSystemZoomUsedByClampInSameTick(t *testing.T) {
	// Bounds 640 wide at zoom 2 on a 320 view: half view 80, so the camera
	// may go no further than 560. A stale zoom of 1 would allow 480 only.
	s := newScene(t, &Rig{Zoom: Zoom{Mode: ZoomFixed, Value: 2}, Bounds: gfx.Rect{Max: vec(640, 360)}})
	s.spawn(vec(630, 180), Target{})
	s.tick()
	if !near(s.cam.Pos, vec(560, 180), 0.01) {
		t.Errorf("Pos = %v, want (560, 180)", s.cam.Pos)
	}
}

func TestSystemZoomUnknownMode(t *testing.T) {
	s := newScene(t, &Rig{Zoom: Zoom{Mode: "stretch"}})
	mustPanic(t, `camera: unknown zoom mode "stretch"`, s.tick)
}
