package tests

import "global/lib/score"

// TestPlayerTakesGem walks up to the first gem.
func TestPlayerTakesGem(t) {
	t.Start()
	t.Object("player").Transform.Pos = vec2(100, 70)
	t.Hold("move", vec2(0, -1))
	t.Until("the gem is taken", 60, func() any { return score.Gems == 1 })
}

// TestDoorOpens has all gems and walks into the door.
func TestDoorOpens(t) {
	t.Start()
	score.Add(score.Goal)
	t.Object("player").Transform.Pos = vec2(270, 96)
	t.Hold("move", vec2(1, 0))
	t.Until("the end is there", 120, func() any { return room.Room() == "end" })
}
