//go:build editor

package main

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
)

// TestHostDoesNotStart checks that the editor host runs Setup but not Start:
// the open level is the editor's file, and the first level of game.gs does
// not spawn next to it.
func TestHostDoesNotStart(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	g, err := hostGame(l, headless)
	if err != nil {
		t.Fatal(err)
	}
	if g.Level != "start/start.level.json" {
		t.Errorf("Level = %q", g.Level)
	}
	e, s, err := host.Build(g, host.Page{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if s.Level() == nil {
		t.Fatal("the editor did not open the level")
	}
	gametest.Step(t, e, 5)
	s.Play()
	gametest.Step(t, e, 40)
	var n int
	var x float32
	for _, tr := range ecs.NewView1[gfx.Transform](e.World()).Each() {
		n++
		x = tr.Pos.X
	}
	// Setup ran (the mover system walked the hero) and Start did not (the
	// level loader would spawn the first level a second time).
	if n != 1 || x < 3 {
		t.Errorf("%d entities, hero at x=%v; want one hero that walked", n, x)
	}
}
