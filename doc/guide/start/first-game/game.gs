package main

// game.gs describes the game: its systems, scenes and effects. It runs once at
// the start (and again when you save it). The settings, such as the window,
// the screen, the input and the first room, are in game.json.
func main() {
	engine.Collision()
	engine.System(engine.Simulate, "hud", "global/lib/hud", "Hud")
}
