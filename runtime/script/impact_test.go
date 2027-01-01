package script

import (
	"testing"

	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/xmath"
)

// TestImpactArguments: Impact gets the speed and the normal, a script may
// take fewer arguments, and other is nil for a tile.
func TestImpactArguments(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"two", `func Impact(self, other) { print(other == nil) }`, "true\n"},
		{"three", `func Impact(self, other, speed) { print(speed) }`, "250\n"},
		{"four", `func Impact(self, other, speed, normal) { print(speed, normal.Y < -0.7) }`, "250 true\n"},
		{"any number", `func Impact(args ...any) { print(len(args)) }`, "4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			te := newTestEngine(t, map[string]string{"hit.gs": "package behavior\n" + tt.src})
			self := te.behaviorEntity("hit.gs", nil)
			te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
			gametest.Step(t, te.e, 20)
			system.EventsOf[physics.Impact](te.w).Send(physics.Impact{Self: self, Normal: xmath.V(0, -1), Speed: 250})
			gametest.Step(t, te.e, 2)
			te.noErrors(t)
			if got := te.out.String(); got != tt.want {
				t.Errorf("printed %q, want %q", got, tt.want)
			}
		})
	}
}

// TestTileEventsOtherNil: other is nil in the collision handlers of a tile.
func TestTileEventsOtherNil(t *testing.T) {
	te := newTestEngine(t, map[string]string{"hit.gs": `package behavior
func Enter(self, other) { print("enter", other == nil) }
func Stay(self, other) { print("stay", other == nil) }
func Exit(self, other) { print("exit", other == nil) }
`})
	self := te.behaviorEntity("hit.gs", nil)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	gametest.Step(t, te.e, 20)
	c := collision.Contact{Self: self}
	system.EventsOf[collision.Enter](te.w).Send(collision.Enter{Contact: c})
	system.EventsOf[collision.Stay](te.w).Send(collision.Stay{Contact: c})
	system.EventsOf[collision.Exit](te.w).Send(collision.Exit{Self: self})
	gametest.Step(t, te.e, 2)
	te.noErrors(t)
	if got, want := te.out.String(), "enter true\nstay true\nexit true\n"; got != want {
		t.Errorf("printed %q, want %q", got, want)
	}
}

func TestAllocsImpact(t *testing.T) {
	te := newTestEngine(t, map[string]string{"hit.gs": `package behavior
var hardest = 0.0
func Impact(self, other, speed, normal) { if speed > hardest && normal.Y < 0 { hardest = speed } }
`})
	self := te.behaviorEntity("hit.gs", nil)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	gametest.Step(t, te.e, 20)
	events := system.EventsOf[physics.Impact](te.w)
	run := func() {
		events.Send(physics.Impact{Self: self, Normal: xmath.V(0, -1), Speed: 100})
		te.e.Update()
	}
	for range 5 {
		run()
	}
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocs per tick with an Impact, want 0", n)
	}
	te.noErrors(t)
}
