package room

import (
	"testing"

	"github.com/weakpixel/engine/game"
)

// TestReleaseAndPlayFrom: the director gives its rooms back in the middle of
// anything, without a hook, and starts again as if it were new.
func TestReleaseAndPlayFrom(t *testing.T) {
	tests := []struct {
		name  string
		do    func(*testing.T, *scrollEnv)
		rooms int
	}{
		{"with neighbors", func(*testing.T, *scrollEnv) {}, 2},
		{"covering", func(t *testing.T, s *scrollEnv) { s.rooms.GoTo("e", "door"); s.update(t, 2) }, 2},
		{"loading", func(t *testing.T, s *scrollEnv) {
			s.rooms.GoTo("e", "door", Seconds(0, 9))
			for s.rooms.Phase() != Wait {
				s.update(t, 1)
			}
		}, 2},
		{"uncovering", func(t *testing.T, s *scrollEnv) {
			s.rooms.GoTo("e", "door", Seconds(0, 9))
			for s.rooms.Phase() != In {
				s.update(t, 1)
			}
		}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := enterStrip(t, nil)
			tc.do(t, s)
			s.log = nil
			rooms := s.rooms.Release()
			if len(rooms) != tc.rooms || len(s.e.Rooms()) != tc.rooms {
				t.Errorf("%d rooms released, %d left in the engine, want %d", len(rooms), len(s.e.Rooms()), tc.rooms)
			}
			if s.rooms.Busy() || s.rooms.Current() != nil || s.rooms.Room() != "" || s.e.Held() {
				t.Errorf("busy %v, room %q, held %v", s.rooms.Busy(), s.rooms.Room(), s.e.Held())
			}
			s.wantLog(t)
			for _, r := range rooms {
				s.e.UnloadRoom(r)
			}
			s.update(t, 2)
			if !s.rooms.PlayFrom(Place{stripKey, "b"}, Place{}) {
				t.Fatal("PlayFrom refused")
			}
			s.idle(t)
			if s.rooms.Room() != "b" || s.rooms.PlayFrom(Place{stripKey, "a"}, Place{}) {
				t.Errorf("room %q, or PlayFrom ran twice", s.rooms.Room())
			}
			s.noErrors(t)
		})
	}
}

func TestPlayFromRefuses(t *testing.T) {
	for name, cfg := range map[string]Config{
		"NoExits": {NoExits: true},
		"Scene":   {Scene: game.NewScene("play", game.SceneOptions{})},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScrollEnv(t, stripFiles(), func(c *Config) { c.NoExits, c.Scene = cfg.NoExits, cfg.Scene })
			if s.rooms.PlayFrom(Place{stripKey, "a"}, Place{}) {
				t.Error("PlayFrom started")
			}
		})
	}
}
