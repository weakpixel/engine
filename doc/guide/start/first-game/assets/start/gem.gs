package behavior

import "global/lib/score"

// Enter runs in the tick in which the hero touches the gem.
func Enter(self, other) {
	score.Add(1)
	world.Despawn(self)
}
