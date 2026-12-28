package mover

// Mover walks every entity right and opens the pause menu on the third tick.
type Mover struct {
	ticks int
}

func (m *Mover) Update(dt) {
	m.ticks++
	for e := range world.Query(comp.Transform) {
		e.Transform.Pos.X += 1
	}
	if m.ticks == 3 {
		scene.Push("pause")
	}
}
