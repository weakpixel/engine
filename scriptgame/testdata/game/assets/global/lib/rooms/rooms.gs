package rooms

// Enter is the game's OnEnter hook.
func Enter(from, to, spawn string) {
	print("enter", from, "->", to, spawn)
}

// Leave is the game's OnLeave hook.
func Leave(from, to string) {
	print("leave", from, "->", to)
}

// Tour goes to the cave on the second tick and back once it is there.
type Tour struct {
	ticks int
	back  bool
}

func (t *Tour) Update(dt) {
	t.ticks++
	if t.ticks == 2 {
		room.GoTo("cave/cave", "entry")
	}
	if !t.back && !room.Busy() && room.Room() == "cave/cave" {
		t.back = true
		room.GoTo("start/start", "entry")
	}
}
