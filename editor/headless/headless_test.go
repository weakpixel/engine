package headless

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
)

// quitAfter is a tool that quits the engine on its nth tick.
type quitAfter struct {
	n, ticks int
	first    func() // called on the first tick
}

func (q *quitAfter) Init(*game.Engine)                          {}
func (q *quitAfter) Input(src input.Source) input.Source        { return src }
func (q *quitAfter) DrawFinal(*game.Engine, ebiten.FinalScreen) {}

func (q *quitAfter) Tick(e *game.Engine) game.TickMode {
	q.ticks++
	if q.ticks == 1 {
		q.first()
	}
	if q.ticks == q.n {
		e.Quit()
	}
	return game.TickPause
}

func TestTickEndsWhenToolQuits(t *testing.T) {
	q := &quitAfter{n: 3}
	e := game.New(game.Config{NoAudio: true, Width: 320, Height: 180, Tool: q})
	defer e.Close()
	var shot game.ShotResult
	t.Cleanup(func() {
		if shot.Err == nil || !strings.Contains(shot.Err.Error(), "nothing is drawn") {
			t.Errorf("a screenshot was answered with %v, want a refusal", shot.Err)
		}
	})
	q.first = func() { e.Screenshot(game.ShotRequest{Done: func(r game.ShotResult) { shot = r }}) }
	done := make(chan error, 1)
	go func() { done <- Tick(e) }()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, ebiten.Termination) {
			t.Fatalf("Tick = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Tick did not end after the tool quit")
	}
	if q.ticks < 3 {
		t.Errorf("ticks = %d, want at least 3", q.ticks)
	}
}
