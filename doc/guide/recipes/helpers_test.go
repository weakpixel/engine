package recipes_test

import (
	"iter"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/input"
)

// newEngine returns an engine that runs without a window or audio. Keys come
// from the returned ManualSource; acts (may be nil) is bound by bindings, a
// bindings file text, and its "gameplay" mapping is on for player 0. The
// bindings are applied at once instead of loading as an asset, so a test
// needs no ticks for them.
func newEngine(t *testing.T, cfg game.Config, acts *input.Actions, bindings string) (*game.Engine, *input.ManualSource) {
	t.Helper()
	cfg.Input.Actions = acts
	cfg, src := gametest.Config(cfg) // no audio, keys from src, inline assets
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
	gametest.Step(t, e, n)
}

// tickUntil runs ticks until done is true, at most 600 (10 seconds of game
// time at 60 TPS, enough for a room transition).
func tickUntil(t *testing.T, e *game.Engine, what string, done func() bool) {
	t.Helper()
	gametest.StepUntil(t, e, 600, what, done)
}

// count returns the number of pairs in seq, such as the entities of a view.
func count[K, V any](seq iter.Seq2[K, V]) int {
	n := 0
	for range seq {
		n++
	}
	return n
}
