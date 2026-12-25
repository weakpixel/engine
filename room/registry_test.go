package room

import (
	"slices"
	"testing"
)

// TestTransitionTimes: the call's Seconds win over the transition's own
// durations, and those over the config's.
func TestTransitionTimes(t *testing.T) {
	cfg := Config{Out: 0.5, In: -1}
	for _, c := range []struct {
		name    string
		cfg     Config
		with    string
		opts    []Option
		out, in float32
	}{
		{"defaults", Config{}, "fade", nil, DefaultOut, DefaultIn},
		{"config", cfg, "plain", nil, 0.5, 0},
		{"own", cfg, "timed", nil, 0.1, 0.7},
		{"own zero", cfg, "instant", nil, 0, 0},
		{"one own", cfg, "slow in", nil, 0.5, 2},
		{"call", cfg, "timed", []Option{Seconds(0.3, 0.4)}, 0.3, 0.4},
		{"cut", Config{}, "cut", nil, 0, 0},
		{"cut in seconds", Config{}, "cut", []Option{Seconds(0.3, 0.4)}, 0.3, 0.4},
		{"default", Config{Default: "timed"}, "", nil, 0.1, 0.7},
	} {
		t.Run(c.name, func(t *testing.T) {
			en := newEnv(t, c.cfg)
			en.rooms.Register("plain", &recorder{})
			en.rooms.RegisterTimed("timed", &recorder{}, 0.1, 0.7)
			en.rooms.RegisterTimed("instant", &recorder{}, 0, 0)
			en.rooms.RegisterTimed("slow in", &recorder{}, -1, 2)
			en.start(t)
			en.rooms.GoTo("b", "from-a", append(c.opts, With(c.with))...)
			if en.rooms.seq.out != c.out || en.rooms.seq.in != c.in {
				t.Errorf("out %v, in %v, want %v and %v", en.rooms.seq.out, en.rooms.seq.in, c.out, c.in)
			}
		})
	}
}

func TestTransitionNames(t *testing.T) {
	en := newEnv(t, Config{})
	if got := en.rooms.DefaultTransition(); got != "fade" {
		t.Errorf("default %q", got)
	}
	en.rooms.Register("swirl", &recorder{})
	en.rooms.Register("fade", &recorder{}) // replaces the built-in one
	if got := en.rooms.Transitions(); !slices.Equal(got, []string{"fade", "cut", "swirl"}) {
		t.Errorf("names %v", got)
	}
	if got := newEnv(t, Config{Default: "swirl"}).rooms.DefaultTransition(); got != "swirl" {
		t.Errorf("default %q", got)
	}
}
