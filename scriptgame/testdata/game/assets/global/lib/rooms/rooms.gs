package rooms

// Enter is the game's OnEnter hook.
func Enter(from, to, spawn string) {
	print("enter", from, "->", to, spawn)
}

// Leave is the game's OnLeave hook.
func Leave(from, to string) {
	print("leave", from, "->", to)
}

// Tour goes to the cave once the game is in its first room, and back once
// it is there.
type Tour struct {
	left bool
	back bool
}

func (t *Tour) Update(dt) {
	if room.Busy() {
		return
	}
	if !t.left && room.Room() == "start" {
		t.left = true
		room.GoTo("cave", "entry")
	} else if !t.back && room.Room() == "cave" {
		t.back = true
		room.GoTo("start", "entry")
	}
}
