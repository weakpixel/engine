package game

import (
	"testing"
	"time"
)

// TestFreeze: the ticks that move after Freeze, out of ten.
func TestFreeze(t *testing.T) {
	tests := []struct {
		name string
		do   func(t *testing.T, e *Engine)
		want time.Duration // game time of the ten ticks
	}{
		{"three ticks", func(t *testing.T, e *Engine) { e.Freeze(50 * time.Millisecond) }, 7 * testTick},
		{"at least one tick", func(t *testing.T, e *Engine) { e.Freeze(1) }, 9 * testTick},
		{"zero does nothing", func(t *testing.T, e *Engine) { e.Freeze(0) }, 10 * testTick},
		{"the longer one counts", func(t *testing.T, e *Engine) {
			e.Freeze(4 * testTick)
			e.Freeze(2 * testTick)
		}, 6 * testTick},
		{"ended", func(t *testing.T, e *Engine) {
			e.Freeze(time.Second)
			e.EndFreeze()
		}, 10 * testTick},
		{"back to slow motion", func(t *testing.T, e *Engine) {
			e.SetTimeScale(0.5)
			e.Freeze(4 * testTick)
		}, 3 * testTick},
		{"a pause scene holds it", func(t *testing.T, e *Engine) {
			pause := NewScene("pause", SceneOptions{PauseTime: true})
			e.Push(pause)
			e.Freeze(4 * testTick)
			update(t, e, 6)
			e.Pop()
		}, 6 * testTick},
		{"a tool pause holds it", func(t *testing.T, e *Engine) {
			e.ToolTime().Paused = true
			e.Freeze(4 * testTick)
			update(t, e, 6)
			e.ToolTime().Paused = false
		}, 6 * testTick},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := timeEngine(t, Config{})
			tt.do(t, e)
			at := e.Time().Elapsed
			update(t, e, 10)
			if got := e.Time().Elapsed - at; got < tt.want-10 || got > tt.want+10 {
				t.Errorf("ten ticks took %v of game time, want %v", got, tt.want)
			}
		})
	}
}

func TestFreezeNegativePanics(t *testing.T) {
	e := timeEngine(t, Config{})
	mustPanic(t, "game: negative freeze", func() { e.Freeze(-1) })
}
