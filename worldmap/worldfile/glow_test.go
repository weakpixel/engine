package worldfile

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGlowDecode(t *testing.T) {
	for _, tt := range []struct {
		text string
		want Glow
		err  string // part of Effect.Check's error, "" for none
	}{
		{`{}`, DefaultGlow, ""},
		{`{"strength": 0}`, Glow{Threshold: 0.7, Radius: 1}, ""},
		{`{"threshold": 0, "strength": 2, "radius": 3}`, Glow{Strength: 2, Radius: 3}, ""},
		{`{"threshold": 1.5}`, Glow{Threshold: 1.5, Strength: 1, Radius: 1}, "glow.threshold: 1.5 is not in 0..1"},
		{`{"strength": -1, "radius": 9}`, Glow{Threshold: 0.7, Strength: -1, Radius: 9}, "glow.radius: 9 is not in 0..4"},
	} {
		var fx Effect
		if err := json.Unmarshal([]byte(`{"glow": `+tt.text+`}`), &fx); err != nil {
			t.Fatal(err)
		}
		if *fx.Glow != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.text, *fx.Glow, tt.want)
		}
		if err := fx.Check(); (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
			t.Errorf("%s: error %v, want %q", tt.text, err, tt.err)
		}
	}
}

// TestRoomGlow: a room's glow replaces the world's, and a strength of 0 turns
// it off.
func TestRoomGlow(t *testing.T) {
	world := &Effect{Glow: &Glow{Threshold: 0.5, Strength: 2, Radius: 1}}
	if fx, ok := (RoomEffect{Clear: "#000000"}).Over(world); !ok || *fx.Glow != *world.Glow {
		t.Errorf("without its own: %+v, %v", fx.Glow, ok)
	}
	if fx, ok := (RoomEffect{Glow: &Glow{}}).Over(world); !ok || *fx.Glow != (Glow{}) {
		t.Errorf("with its own: %+v, %v", fx.Glow, ok)
	}
}
