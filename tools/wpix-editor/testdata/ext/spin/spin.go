// Package spin is the game package of the test extension: one component
// that only a game's own wpix-editor links as a real Go type, and an edit
// mode system that runs in its prefab stage.
package spin

//go:generate go run github.com/weakpixel/engine/tools/wpix gen

import (
	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/game"
)

// Spin turns its entity by Speed every tick, in the game and in the
// editor's prefab stage.
//
// +game:component
type Spin struct {
	// Speed is the turn per tick in degrees.
	Speed float32
	turns int // ticks the system has seen; runtime only
}

// Turns is the number of ticks the system has turned the entity.
func (s *Spin) Turns() int { return s.turns }

// Install adds the spin system to e. It is the extension's Prefab hook and
// a game's Setup alike.
func Install(e *game.Engine) {
	e.AddRunner(game.StageSimulate, "spin", &system{view: ecs.NewView1[Spin](e.World())})
}

// system counts the ticks of every Spin. It is a game.EditRunner, so it runs
// in the prefab stage too, where the game never plays.
type system struct{ view ecs.View1[Spin] }

func (s *system) Run(*game.Context) {
	for _, sp := range s.view.Each() {
		sp.turns++
	}
}

func (s *system) RunsWhilePaused() bool { return true }
