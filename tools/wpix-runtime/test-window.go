//go:build !editor && !js

package main

import (
	"cmp"
	"errors"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/internal/shotenv"
)

// runHidden calls next in Ebiten's loop until it returns false, without a
// visible window, then finish, whose exit code it returns. finish gets the
// error of a loop that could not run.
func runHidden(next func() bool, finish func(error) int) int {
	ebiten.SetWindowVisible(false)
	ebiten.SetRunnableOnUnfocused(true)
	code, ended := 0, false
	h := &hiddenTests{next: next, frames: framesPerGame, end: func() {
		// Here and not after the loop, which may not return: see EndWithin.
		code, ended = finish(nil), true
		shotenv.EndWithin(endGrace, code)
	}}
	if err := ebiten.RunGame(h); err != nil || !ended {
		return finish(cmp.Or(err, errors.New("the window closed before the tests were done")))
	}
	return code
}

// framesPerGame is how many frames end before the next game runs. Ebiten frees
// the images of a finished game when a frame ends. It has two command queues
// that take turns, and a picture that is read changes the queue within a frame:
// with one picture and one frame per game, one queue would never come to the
// end of a frame, and the pixels of every texture that it uploaded stay in
// memory. After two frames in a row both had their turn.
const framesPerGame = 2

// hiddenTests is the ebiten.Game of a test run that takes pictures. Several
// Updates can come before a Draw when a test takes long, so it counts frames.
type hiddenTests struct {
	next   func() bool
	end    func()
	frames int // since the last game
}

// Update implements ebiten.Game.
func (h *hiddenTests) Update() error {
	if h.frames < framesPerGame {
		return nil
	}
	h.frames = 0
	if !h.next() {
		h.end()
		return ebiten.Termination
	}
	return nil
}

// Draw implements ebiten.Game.
func (h *hiddenTests) Draw(*ebiten.Image) { h.frames++ }

// Layout implements ebiten.Game.
func (h *hiddenTests) Layout(int, int) (int, int) { return 16, 16 }
