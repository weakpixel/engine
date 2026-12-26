package behavior

import "global/lib/score"

// Enter lets the hero through when all gems are collected.
func Enter(self, other) {
	if score.Done() {
		room.GoTo("end", "start")
	}
}
