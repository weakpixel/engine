package setup

// Enter runs when the game enters the world, and not between its rooms.
func Enter(from, spawn) {
	prefab.SpawnOnLayer("global/hud.prefab.json", room.Layer("hud"))
}
