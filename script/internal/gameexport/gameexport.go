// Package gameexport stands for a game's own package in the script tests:
// it exports Go functions to scripts with +script:export:ns=game, the way
// a game does, and `wpix gen` writes its glue.
package gameexport

//go:generate go run github.com/weakpixel/engine/tools/wpix gen

import (
	"errors"

	"github.com/weakpixel/ecs"
)

// Double returns 2*x.
//
// +script:export:ns=game
func Double(x int) int { return 2 * x }

// Greet returns a greeting for name, or an error for an empty name.
//
// +script:export:ns=game
func Greet(name string) (string, error) {
	if name == "" {
		return "", errors.New("no name")
	}
	return "hello " + name, nil
}

// Same reports whether a and b are the same entity.
//
// +script:export:ns=game
func Same(a, b ecs.Entity) bool { return a == b }
