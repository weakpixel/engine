package behavior

import "global/lib/score"

// Update shows the number of gems.
func Update(self, dt) {
	self.Label.Text = "Gems " + string(score.Gems) + " of " + string(score.Goal)
}
