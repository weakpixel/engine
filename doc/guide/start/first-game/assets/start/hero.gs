package behavior

var Walk = 60.0 // +script:param min=0 max=300 step=5
var Run = 120.0 // +script:param min=0 max=300 step=5

// Update moves the hero by the move action and keeps it inside the room.
func Update(self, dt) {
	in := input.Player(0)
	speed := Walk
	if in.Down("run") {
		speed = Run
	}
	pos := self.Transform.Pos + in.Vec2("move")*speed*dt
	if r := room.Current(); r != nil {
		b := r.Bounds()
		pos.X = math.Clamp(pos.X, b.Min.X+8, b.Max.X-8)
		pos.Y = math.Clamp(pos.Y, b.Min.Y+8, b.Max.Y-8)
	}
	self.Transform.Pos = pos
}
