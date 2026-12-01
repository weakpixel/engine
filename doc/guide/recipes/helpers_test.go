package recipes_test

import (
	"iter"
	"testing"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
)

// newEngine returns an engine that runs without a window or audio. Keys come
// from the returned ManualSource; acts (may be nil) is bound by bindings, a
// bindings file text, and its "gameplay" mapping is on for player 0. The
// bindings are applied at once instead of loading as an asset, so a test
// needs no ticks for them.
func newEngine(t *testing.T, cfg game.Config, acts *input.Actions, bindings string) (*game.Engine, *input.ManualSource) {
	t.Helper()
	src := &input.ManualSource{}
	cfg.NoAudio = true
	cfg.Input.Actions = acts
	cfg.Input.Source = src
	cfg.Input.HideTouchControls = true
	e := game.New(cfg)
	t.Cleanup(e.Close)
	if acts != nil {
		b, err := input.ParseBindings([]byte(bindings), acts)
		if err != nil {
			t.Fatal(err)
		}
		e.Input().SetBindings(b)
		e.Input().Player(0).Push("gameplay")
	}
	return e, src
}

// update runs n ticks.
func update(t *testing.T, e *game.Engine, n int) {
	t.Helper()
	for range n {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// tickUntil runs ticks until done is true. Assets decode on worker
// goroutines, so it waits in real time, at most 10 seconds.
func tickUntil(t *testing.T, e *game.Engine, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		update(t, e, 1)
		time.Sleep(100 * time.Microsecond)
	}
}

// count returns the number of pairs in seq, such as the entities of a view.
func count[K, V any](seq iter.Seq2[K, V]) int {
	n := 0
	for range seq {
		n++
	}
	return n
}
