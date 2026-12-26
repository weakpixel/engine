package score

// Goal is the number of gems that open the door.
const Goal = 3

// Gems is how many gems the player has.
var Gems = 0

// Add counts n more gems.
func Add(n int) {
	Gems += n
}

// Done reports whether the player has all gems.
func Done() bool {
	return Gems >= Goal
}

// Reset starts the count again.
func Reset() {
	Gems = 0
}
