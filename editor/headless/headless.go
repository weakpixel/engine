// Package headless runs an engine that nobody sees: the editor host runs a
// game with it, and the native wpix-editor runs a tool with it when a host
// drives it (WPIX_HEADLESS=1). It imports only the engine, so neither of them
// pulls in the other.
package headless

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/internal/shotenv"
)

// The window size a headless engine lays out for.
const width, height = 1280, 720

// endGrace is how long Ebiten's loop may take to close the window before the
// process ends without it (see [shotenv.EndWithin]).
const endGrace = time.Second

// Run runs e without a window that anybody sees, until the engine quits (the
// bridge quits it when the host closes the connection) or an Update fails.
// Where the machine has a display it uses a hidden window, so the engine draws
// and answers [game.Engine.Screenshot]; elsewhere it is [Tick]. Call it from
// the main of a program: the process ends soon after the engine quits.
// ebiten.Termination is the normal end and returns nil.
func Run(e *game.Engine) error {
	if shotenv.CheckDisplay() != nil {
		return Tick(e)
	}
	ebiten.SetWindowVisible(false)
	ebiten.SetWindowSize(width, height)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetScreenClearedEveryFrame(false) // as in the editor's window
	h := &hidden{Engine: e}
	err := ebiten.RunGame(h)
	if err != nil && !h.ran {
		log.Printf("no window (%v): the editor runs without drawing", err)
		return Tick(e)
	}
	return err
}

// hidden is the engine in a hidden window.
type hidden struct {
	*game.Engine
	ran bool
}

// Update implements ebiten.Game.
func (h *hidden) Update() error {
	h.ran = true
	err := h.Engine.Update()
	if errors.Is(err, ebiten.Termination) {
		shotenv.EndWithin(endGrace, 0)
	}
	return err
}

// Tick runs e without Ebiten's loop: it lays the screen out once and calls
// Update at the engine's tick rate until the engine quits or an Update fails. A
// tick that takes longer than the interval is not made up for. Nothing is
// drawn, so every screenshot is answered with an error.
func Tick(e *game.Engine) error {
	err := shotenv.CheckDisplay()
	if err == nil {
		err = errors.New("the game runs without a window")
	}
	e.RefuseScreenshots(fmt.Errorf("nothing is drawn: %w", err))
	e.Layout(width, height)
	tps := ebiten.TPS()
	if tps <= 0 {
		tps = 60
	}
	tick := time.NewTicker(time.Second / time.Duration(tps))
	defer tick.Stop()
	for range tick.C {
		if err := e.Update(); err != nil {
			if errors.Is(err, ebiten.Termination) {
				return nil
			}
			return err
		}
	}
	return nil
}
