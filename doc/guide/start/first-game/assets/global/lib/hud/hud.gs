package hud

import "global/lib/score"

// Hud shows the number of gems in a corner of the screen.
type Hud struct {
	label Entity
}

// Init spawns the text once, when the game starts.
func (h *Hud) Init() {
	h.label = prefab.Spawn("global/hud.prefab.json")
}

// Update writes the current count into the text.
func (h *Hud) Update(dt) {
	if world.Alive(h.label) {
		h.label.Label.Text = "Gems " + string(score.Gems) + " of " + string(score.Goal)
	}
}
