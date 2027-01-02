package camera

import (
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// TestZoneOver: every field of a zone goes over the room's setting, and an
// empty one keeps it.
func TestZoneOver(t *testing.T) {
	area := gfx.Rect{Max: gfx.Vec2{X: 100, Y: 50}}
	room := Settings{
		Mode: FollowSmooth, Axes: AxesX, Zoom: Zoom{Mode: ZoomFit, Integer: true}, Blend: time.Second, TeleportDistance: 200,
		Smooth:    Smooth{Time: time.Second},
		DeadZone:  DeadZone{On: true, HalfSize: gfx.Vec2{X: 8, Y: 8}},
		Spring:    Spring{Frequency: 3, Damping: 2},
		LookAhead: LookAhead{On: true, Distance: 10, Time: time.Second, MinSpeed: 5},
	}
	for _, tc := range []struct {
		name string
		zone Zone
		set  func(s *Settings)
	}{
		{"empty", Zone{}, func(s *Settings) {}},
		{"mode and axes", Zone{Mode: FollowSpring, Axes: AxesY}, func(s *Settings) { s.Mode, s.Axes = FollowSpring, AxesY }},
		{"zoom", Zone{Zoom: 2}, func(s *Settings) { s.Zoom = Zoom{Mode: ZoomFixed, Value: 2} }},
		{"zoom mode", Zone{ZoomMode: ZoomFill, Zoom: 2, WholeZoom: true}, func(s *Settings) { s.Zoom = Zoom{Mode: ZoomFill, Integer: true} }},
		{"whole zoom alone", Zone{WholeZoom: true}, func(s *Settings) {}},
		{"smooth", Zone{SmoothTime: 0.5}, func(s *Settings) { s.Smooth.Time = time.Second / 2 }},
		{"spring", Zone{SpringFrequency: 4, SpringDamping: 0.5}, func(s *Settings) { s.Spring = Spring{Frequency: 4, Damping: 0.5} }},
		{"dead zone off", Zone{DeadZone: ZoneOff}, func(s *Settings) { s.DeadZone.On = false }},
		{"dead zone size", Zone{DeadZoneSize: gfx.Vec2{X: 32, Y: 20}}, func(s *Settings) { s.DeadZone.HalfSize = gfx.Vec2{X: 16, Y: 10} }},
		{"half a dead zone size", Zone{DeadZoneSize: gfx.Vec2{X: 32}}, func(s *Settings) {}},
		{"look ahead", Zone{LookAhead: ZoneOff, LookAheadDistance: 96, LookAheadTime: 0.5, LookAheadMinSpeed: 1}, func(s *Settings) {
			s.LookAhead = LookAhead{Distance: 96, Time: time.Second / 2, MinSpeed: 1}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := room
			want.Anchor, want.Anchored = area.Center(), true
			tc.set(&want)
			if got := tc.zone.Over(room, area); got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
	if got := (Zone{DeadZone: ZoneOn, LookAhead: ZoneOn}).Over(Settings{}, area); !got.DeadZone.On || !got.LookAhead.On {
		t.Errorf("the stages are not on: %+v", got)
	}
}

func TestZoneValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		zone Zone
		want []string // nil for a valid zone
	}{
		{"empty", Zone{}, nil},
		{"negative time jumps", Zone{Time: -1}, nil},
		{"fit without a zoom", Zone{ZoomMode: ZoomFit}, nil},
		{"fixed without a zoom", Zone{ZoomMode: ZoomFixed}, []string{"ZoomMode fixed needs a Zoom above 0"}},
		{"unknown values", Zone{Mode: "orbit", Axes: "z", ZoomMode: "far", DeadZone: "yes", LookAhead: "no"},
			[]string{`unknown Mode "orbit"`, `unknown Axes "z"`, `unknown ZoomMode "far"`, `unknown DeadZone "yes"`, `unknown LookAhead "no"`}},
		{"negative numbers", Zone{Zoom: -1, SmoothTime: -1, DeadZoneSize: gfx.Vec2{X: 4, Y: -1}},
			[]string{"Zoom must not be negative, got -1", "SmoothTime must", "DeadZoneSize must"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.zone.Validate()
			if (err != nil) != (tc.want != nil) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%v\ndoes not say %q", err, w)
				}
			}
		})
	}
	defer func() {
		if r, _ := recover().(string); !strings.HasPrefix(r, `camera: zone: unknown Mode "orbit"`) {
			t.Errorf("Check panicked with %q", r)
		}
	}()
	Zone{Mode: "orbit"}.Check()
}
