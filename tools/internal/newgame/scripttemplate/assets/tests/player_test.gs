package tests

// The tests of the game: wpix test runs every function TestName(t) in a new
// game without a window. Players never get the files of this folder.

// TestPlayerWalks starts the game as a player does and walks to the right for
// half a second.
func TestPlayerWalks(t) {
	t.Start()
	player := t.Object("player")
	x := player.Transform.Pos.X
	t.Hold("move", vec2(1, 0))
	t.Step(30)
	t.True(player.Transform.Pos.X > x, "the player did not move")
}
