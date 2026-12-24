// Package gametest runs a game headless and steps it tick by tick, for
// tests that must give the same result on every machine.
//
// [Config] turns a game's Config into a headless, deterministic one: no
// audio, keys from an input.ManualSource, and assets decoded and finished
// inside Update (game.Config.InlineAssets). Without the wall clock, the
// tick on which a room spawns or an asset changes is the same on a laptop,
// on CI and under -race, so a test counts ticks instead of waiting.
// [Step] and [StepUntil] then drive the engine and fail the test on an
// error.
//
//	cfg, src := gametest.Config(game.Config{FS: assets})
//	e := game.New(cfg)
//	defer e.Close()
//	r, err := e.LoadRoom("forest/forest.world.json", "start", tilemap.SpawnOptions{})
//	if err != nil {
//		t.Fatal(err)
//	}
//	gametest.StepUntil(t, e, 60, "the room spawns", r.Spawned)
//	src.Frame.Keys.Set(input.KeyD)
//	gametest.Step(t, e, 30)
package gametest

import (
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
)

// Config returns cfg made headless and deterministic: NoAudio,
// InlineAssets and Input.HideTouchControls are set, Window becomes a
// game.MemoryWindow unless cfg has one, and Input.Source
// becomes a new input.ManualSource unless cfg already has a source. The
// returned source is the one the engine reads (nil when cfg's own source is
// not a ManualSource): set keys on its Frame before a tick. A new source's
// Frame has the logical screen size (cfg.Width and cfg.Height, 640x360
// when zero) for touch regions. Config does not touch any other field.
func Config(cfg game.Config) (game.Config, *input.ManualSource) {
	cfg.NoAudio = true
	cfg.InlineAssets = true
	cfg.Input.HideTouchControls = true
	if cfg.Window == nil {
		cfg.Window = game.NewMemoryWindow(cfg.Width, cfg.Height)
	}
	if cfg.Input.Source == nil {
		src := &input.ManualSource{}
		src.Frame.Width, src.Frame.Height = 640, 360
		if cfg.Width > 0 && cfg.Height > 0 {
			src.Frame.Width, src.Frame.Height = uint16(cfg.Width), uint16(cfg.Height)
		}
		cfg.Input.Source = src
	}
	src, _ := cfg.Input.Source.(*input.ManualSource)
	return cfg, src
}

// Step runs n ticks of e (n calls of e.Update). An error from Update fails
// the test with t.Fatal, which stops it, so call Step only from the test's
// goroutine.
func Step(t testing.TB, e *game.Engine, n int) {
	t.Helper()
	for range n {
		if err := e.Update(); err != nil {
			t.Fatalf("gametest: tick failed: %v", err)
		}
	}
}

// StepUntil runs ticks of e until done reports true, at most maxTicks of
// them, and returns how many it ran. done is checked before every tick, so
// StepUntil returns 0 without a tick when it already holds. If done is
// still false after maxTicks ticks, the test fails with "gametest: <what>
// not reached after <maxTicks> ticks". An error from Update fails the test
// as in [Step]. Call it only from the test's goroutine.
//
// With game.Config.InlineAssets (see [Config]) the count is the same on
// every run, so a test may assert it.
func StepUntil(t testing.TB, e *game.Engine, maxTicks int, what string, done func() bool) int {
	t.Helper()
	for n := range maxTicks + 1 {
		if done() {
			return n
		}
		if n == maxTicks {
			break
		}
		if err := e.Update(); err != nil {
			t.Fatalf("gametest: tick failed while waiting for %s: %v", what, err)
		}
	}
	t.Fatalf("gametest: %s not reached after %d ticks (%v of game time)", what, maxTicks, e.Time().UnscaledElapsed)
	return maxTicks
}
