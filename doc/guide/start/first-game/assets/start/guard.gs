package behavior

var Speed = 50.0   // +script:param min=-200 max=200 step=5
var Top = 30.0     // +script:param label="Turns at the top"
var Bottom = 160.0 // +script:param label="Turns at the bottom"

// Update walks up and down between Top and Bottom.
func Update(self, dt) {
	self.Transform.Pos.Y += Speed * dt
	y := self.Transform.Pos.Y
	if (y < Top && Speed < 0) || (y > Bottom && Speed > 0) {
		Speed = -Speed
	}
}

// Enter sends the hero back to the start.
func Enter(self, other) {
	camera.AddTrauma(0.5)
	room.GoTo("", "start")
}
