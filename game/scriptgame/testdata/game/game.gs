package main

func main() {
	engine.Title("Test game")
	engine.Window(960, 540)
	engine.Resolution(160, 90)
	engine.Background(rgb(20, 18, 26))
	engine.IntegerScale(true)
	engine.PixelSnap("zoomed")
	engine.TPS(30)

	engine.Vec2Action("move", "Walk.")
	engine.ButtonAction("pause", "Pause the game.")
	engine.Bindings("global/input/player.bindings.json")

	engine.Physics(engine.PhysicsConfig{Gravity: vec2(0, 400), Substeps: 2})
	engine.System(engine.Simulate, "mover", "global/lib/mover", "Mover")

	pause := engine.Scene("pause", engine.SceneOptions{DrawBelow: true, PauseTime: true})
	pause.System(engine.Input, "menu", "global/lib/menu", "Pause")

	engine.Rooms(engine.RoomConfig{
		Default: "fade",
		Out:     0.2,
		In:      0.1,
		OnEnter: engine.Func("global/lib/rooms", "Enter"),
		OnLeave: engine.Func("global/lib/rooms", "Leave"),
	})
	engine.Speech(engine.SpeechConfig{Bus: engine.BusVoice, Volume: 0.8, Voices: 4})

	engine.YSort(10, true)
	light := engine.Group(engine.GroupConfig{From: 20, To: 21, Blend: engine.BlendMultiply, Clear: rgba(80, 80, 140, 128)})
	glow := engine.PostTarget(2)
	engine.PostPass(engine.Pass{Shader: "global/shaders/tint.kage", Params: list{1, 0.5, 0.5}, Extra: list{light}, Out: glow})
	engine.PostPass(engine.Pass{Shader: "global/shaders/tint.kage", Src: glow})
	engine.Bloom(engine.BloomConfig{Threshold: 0.6, Src: light})
	engine.FinalPass(engine.Pass{Shader: "global/shaders/tint.kage", Params: list{1, 1, 1}})
	engine.PostFade(rgba(0, 0, 0, 0))

	engine.CameraRig(engine.CameraConfig{
		Mode:       engine.FollowSmooth,
		SmoothTime: 0.15,
		Bounds:     rect(0, 0, 1600, 900),
		Shake:      engine.ShakeConfig{MaxAngle: 0.1},
	})
	engine.Volume(engine.BusMusic, 0.7)
	engine.Master(0.9)
	engine.TimeScale(1)

	engine.StartWorld("start/start.world.json", "start", "entry")
}
