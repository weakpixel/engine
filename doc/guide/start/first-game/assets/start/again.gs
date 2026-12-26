package behavior

import "global/lib/score"

// Update waits for the restart action and starts a new game.
func Update(self, dt) {
	if input.Player(0).JustPressed("restart") {
		score.Reset()
		room.GoTo("start", "start")
	}
}
