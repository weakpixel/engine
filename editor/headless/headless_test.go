package headless

import (
	"errors"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
)

// quitAfter is a tool that quits the engine on its nth tick.
type quitAfter struct {
	n, ticks int
}

func (q *quitAfter) Init(*game.Engine)                          {}
func (q *quitAfter) Input(src input.Source) input.Source        { return src }
func (q *quitAfter) DrawFinal(*game.Engine, ebiten.FinalScreen) {}

func (q *quitAfter) Tick(e *game.Engine) game.TickMode {
	q.ticks++
	if q.ticks == q.n {
		e.Quit()
	}
	return game.TickPause
}

func TestRunEndsWhenToolQuits(t *testing.T) {
	q := &quitAfter{n: 3}
	e := game.New(game.Config{NoAudio: true, Width: 320, Height: 180, Tool: q})
	defer e.Close()
	done := make(chan error, 1)
	go func() { done <- Run(e) }()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, ebiten.Termination) {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not end after the tool quit")
	}
	if q.ticks < 3 {
		t.Errorf("ticks = %d, want at least 3", q.ticks)
	}
}
