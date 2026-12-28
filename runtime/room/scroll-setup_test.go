package room

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// TestScrollSetupReports: a game with open borders hears once what its hero
// lacks, and a complete one, or one that needs neither, hears nothing.
func TestScrollSetupReports(t *testing.T) {
	const noTraveler, noTarget = "no entity has a RoomTraveler", "no entity has a CameraTarget"
	tests := []struct {
		name   string
		change func(s *scrollEnv)
		want   []string
	}{
		{"complete", func(*scrollEnv) {}, nil},
		{"no traveler", func(s *scrollEnv) { ecs.RemoveComp[Traveler](s.e.World(), s.hero) }, []string{noTraveler}},
		{"no camera target", func(s *scrollEnv) { ecs.RemoveComp[camera.Target](s.e.World(), s.hero) }, []string{noTarget}},
		{"code moves the camera", func(s *scrollEnv) {
			ecs.RemoveComp[camera.Target](s.e.World(), s.hero)
			s.e.Camera().Pos = gfx.Vec2{X: 160, Y: 32}
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := enterStrip(t, nil)
			tt.change(s)
			s.walk(gfx.Vec2{X: 160, Y: 32})
			s.update(t, 200) // three seconds
			if len(s.errs) != len(tt.want) {
				t.Fatalf("errors %v, want %q", s.errs, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(s.errs[i].Error(), w) {
					t.Errorf("error %v, want %q", s.errs[i], w)
				}
			}
		})
	}
	t.Run("closed borders", func(t *testing.T) {
		files := stripFiles()
		files[stripKey].Data = []byte(strings.Replace(string(files[stripKey].Data), `"borders":"open"`, `"borders":"closed"`, 1))
		s := newScrollEnv(t, files, nil)
		s.rooms.Start(stripKey, "a", "door")
		s.idle(t)
		ecs.RemoveComp[Traveler](s.e.World(), s.hero)
		s.update(t, 200)
		s.noErrors(t)
	})
}
