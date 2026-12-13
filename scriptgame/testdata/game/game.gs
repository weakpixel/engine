package main

func main() {
	engine.Title("Test game")
	engine.Window(960, 540)
	engine.Resolution(160, 90)
	engine.Background(rgb(20, 18, 26))
	engine.IntegerScale(true)
	engine.TPS(30)

	engine.Vec2Action("move", "Walk.")
	engine.ButtonAction("pause", "Pause the game.")
	engine.Bindings("global/input/player.bindings.json")

	engine.Physics(engine.PhysicsConfig{Gravity: vec2(0, 400), Substeps: 2})
	engine.System(engine.Simulate, "mover", "global/lib/mover", "Mover")

	pause := engine.Scene("pause", engine.SceneOptions{DrawBelow: true, PauseTime: true})
	pause.System(engine.Input, "menu", "global/lib/menu", "Pause")

	engine.Start("start/start.level.json")
}
