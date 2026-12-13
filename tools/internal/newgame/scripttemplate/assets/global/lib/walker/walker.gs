package walker

// Walker walks the entity of the start level by the move action and runs
// while the run action is held. It is a script system: game.gs adds it to the
// simulation with engine.System.
type Walker struct {
	walk float
	run  float
}

// Init sets the speeds in world units per second.
func (p *Walker) Init() {
	p.walk = 60.0
	p.run = 120.0
}

// Update moves every entity with a Transform. The start level has one.
func (p *Walker) Update(dt) {
	in := input.Player(0)
	speed := p.walk
	if in.Down("run") {
		speed = p.run
	}
	move := in.Vec2("move")
	for e := range world.Query(comp.Transform) {
		e.Transform.Pos += move * speed * dt
	}
}
