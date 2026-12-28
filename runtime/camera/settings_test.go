package camera

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

func TestSettingsRoundTrip(t *testing.T) {
	r := Rig{Bounds: gfx.Rect{Max: vec(9, 9)}}
	r.Shake.Off = true
	want := Settings{
		Mode:             FollowStatic,
		Axes:             AxesX,
		Zoom:             Zoom{Mode: ZoomFit, Integer: true},
		Blend:            time.Second,
		Smooth:           Smooth{Time: 200 * time.Millisecond},
		DeadZone:         DeadZone{On: true, HalfSize: vec(30, 20)},
		Spring:           Spring{Frequency: 3, Damping: 0.5},
		LookAhead:        LookAhead{On: true, Distance: 40, Time: time.Second, MinSpeed: 7},
		TeleportDistance: 5,
	}
	r.SetSettings(want)
	if got := r.Settings(); got != want {
		t.Errorf("Settings = %+v, want %+v", got, want)
	}
	if r.Bounds != (gfx.Rect{Max: vec(9, 9)}) || !r.Shake.Off {
		t.Error("SetSettings changed more than the settings")
	}
}

func TestSettingsPanics(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
		want string
	}{
		{"mode", Settings{Mode: "orbit"}, `camera: unknown follow mode "orbit"`},
		{"axes", Settings{Axes: "z"}, `camera: unknown follow axes "z"`},
		{"zoom", Settings{Zoom: Zoom{Mode: "x"}}, `camera: unknown zoom mode "x"`},
		{"fixed", Settings{Zoom: Zoom{Mode: ZoomFixed}}, "camera: fixed zoom needs a positive Value"},
		{"blend", Settings{Blend: -1}, "camera: negative Blend"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var r Rig
			r.Mode = FollowSmooth
			mustPanic(t, tc.want, func() { r.SetSettings(tc.s) })
			if r.Mode != FollowSmooth {
				t.Error("a rejected SetSettings changed the rig")
			}
			mustPanic(t, tc.want, tc.s.Check)
		})
	}
}

func TestRigCheck(t *testing.T) {
	(&Rig{}).Check()
	mustPanic(t, `unknown follow axes "q"`, (&Rig{Axes: "q"}).Check)
}
