package scriptgame

import (
	"strings"
	"testing"
)

// loadText is Load of a game.gs with the text src.
func loadText(src []byte) (*Game, error) { return Load(Source{Name: "game.gs", Text: src}) }

func TestLoadDefaults(t *testing.T) {
	g, err := loadText([]byte("package main\nfunc main() { engine.StartWorld(\"a.world.json\", \"\", \"\") }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if g.Title() != DefaultTitle {
		t.Errorf("Title = %q", g.Title())
	}
	if w, h := g.WindowSize(); w != DefaultWindowWidth || h != DefaultWindowHeight {
		t.Errorf("WindowSize = %dx%d", w, h)
	}
	if !g.UseStartup() {
		t.Error("the startup screen is on by default")
	}
	g, err = loadText([]byte("package main\nfunc main() { engine.Startup(false); engine.StartWorld(\"a.world.json\", \"\", \"\") }\n"))
	if err != nil || g.UseStartup() {
		t.Errorf("Startup(false): %v, UseStartup %v", err, g != nil && g.UseStartup())
	}
}

// TestLoadErrors checks that a bad game.gs is reported with its position,
// and the problems of the whole description together.
func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"wrong package", "package behavior\nfunc main() {}", []string{"game.gs: package behavior: game.gs starts with package main"}},
		{"no main", "package main\nfunc other() {}", []string{"game.gs needs a func main()"}},
		{"no start", "package main\nfunc main() { engine.Title(\"x\") }", []string{"call engine.StartWorld(world, room, spawn) in main"}},
		{"start twice", "package main\nfunc main() {\n\tengine.StartWorld(\"a.world.json\", \"\", \"\")\n\tengine.StartWorld(\"b.world.json\", \"\", \"\")\n}", []string{"game.gs:4:", "engine.StartWorld", "called twice"}},
		{"world key", "package main\nfunc main() { engine.StartWorld(\"w.world\", \"\", \"\") }", []string{"engine.StartWorld: argument 1: \"w.world\" is not a .world.json world"}},
		{"bad stage", "package main\nfunc main() { engine.System(7, \"s\", \"global/lib/a\", \"A\") }", []string{"want a stage"}},
		{"stage type", "package main\nfunc main() { engine.Behaviors(\"sim\") }", []string{"want a stage"}},
		{"physics twice", "package main\nfunc main() {\n\tengine.Physics()\n\tengine.Physics()\n}", []string{"game.gs:4:", "one physics or collision system"}},
		{"physics and collision", "package main\nfunc main() {\n\tengine.Collision()\n\tengine.Physics()\n}", []string{"one physics or collision system"}},
		{"physics argument", "package main\nfunc main() { engine.Physics(3) }", []string{"want engine.PhysicsConfig"}},
		{"unknown config field", "package main\nfunc main() { engine.Physics(engine.PhysicsConfig{Gravty: vec2(0, 1)}) }", []string{"Gravty"}},
		{"config field type", "package main\nfunc main() { engine.Physics(engine.PhysicsConfig{Gravity: 3}) }", []string{"engine.PhysicsConfig.Gravity", "want a Vec2"}},
		{"action twice", "package main\nfunc main() {\n\tengine.ButtonAction(\"jump\", \"\")\n\tengine.AxisAction(\"jump\", \"\")\n}", []string{"game.gs:4:", `action "jump" is declared twice`}},
		{"scene twice", "package main\nfunc main() {\n\tengine.Scene(\"p\", engine.SceneOptions{})\n\tengine.Scene(\"p\", engine.SceneOptions{})\n}", []string{`scene "p" is declared twice`}},
		{"bad size", "package main\nfunc main() { engine.Resolution(0, 90) }", []string{"the size 0x90 is not positive"}},
		{"bad channel", "package main\nfunc main() { engine.Background(rgb(1, 2, 300)) }", []string{"channel 300 is not in 0..255"}},
		{"rooms twice", "package main\nfunc main() {\n\tengine.Rooms()\n\tengine.Rooms(engine.RoomConfig{})\n}", []string{"game.gs:4:", "engine.Rooms: called twice"}},
		{"rooms argument", "package main\nfunc main() { engine.Rooms(1) }", []string{"engine.Rooms: argument 1: want engine.RoomConfig"}},
		{"room hook type", "package main\nfunc main() { engine.Rooms(engine.RoomConfig{OnEnter: \"Enter\"}) }", []string{"engine.RoomConfig.OnEnter", "want engine.Func(library, name)"}},
		{"transition name", "package main\nfunc main() { engine.Transition(\"\", \"global/fx/t.kage\") }", []string{"engine.Transition: argument 1: the transition needs a name"}},
		{"transition built in", "package main\nfunc main() { engine.Transition(\"fade\", \"global/fx/t.kage\") }", []string{"engine.Transition: argument 1:", "\"fade\" is built in"}},
		{"transition shader", "package main\nfunc main() { engine.Transition(\"swirl\", \"global/fx/t.png\") }", []string{"engine.Transition: argument 2:", "want a .kage asset key"}},
		{"transition twice", "package main\nfunc main() {\n\tengine.Transition(\"swirl\", \"global/fx/t.kage\")\n\tengine.Transition(\"swirl\", \"global/fx/u.kage\")\n}", []string{"game.gs:4:", "transition \"swirl\" is already defined"}},
		{"func library", "package main\nfunc main() { engine.Func(\"global/rooms\", \"Enter\") }", []string{"engine.Func: argument 1:", "not a script library"}},
		{"func empty", "package main\nfunc main() { engine.Func(\"global/lib/rooms\", \"\") }", []string{"engine.Func: the library and the function name must not be empty"}},
		{"speech twice", "package main\nfunc main() {\n\tengine.Speech()\n\tengine.Speech()\n}", []string{"game.gs:4:", "engine.Speech: called twice"}},
		{"speech bus", "package main\nfunc main() { engine.Speech(engine.SpeechConfig{Bus: 9}) }", []string{"engine.SpeechConfig.Bus", "bus 9 is not in 0..7"}},
		{"speech negative", "package main\nfunc main() { engine.Speech(engine.SpeechConfig{Voices: -1}) }", []string{"engine.Speech: Volume, Voices and Buffer must not be negative"}},
		{"ysort layer", "package main\nfunc main() { engine.YSort(40000, true) }", []string{"engine.YSort: argument 1: want a layer"}},
		{"ysort on", "package main\nfunc main() { engine.YSort(1, 1) }", []string{"engine.YSort: argument 2: want bool"}},
		{"group range", "package main\nfunc main() { engine.Group(engine.GroupConfig{From: 30, To: 20}) }", []string{"engine.Group: From 30 is above To 20"}},
		{"group overlap", "package main\nfunc main() {\n\tengine.Group(engine.GroupConfig{From: 1, To: 5})\n\tengine.Group(engine.GroupConfig{From: 5, To: 6})\n}", []string{"game.gs:4:", "layers 5..6 overlap group 0 (layers 1..5)"}},
		{"group blend", "package main\nfunc main() { engine.Group(engine.GroupConfig{Blend: 99}) }", []string{"engine.GroupConfig.Blend", "want a blend mode"}},
		{"group no config", "package main\nfunc main() { engine.Group() }", []string{"engine.Group: missing argument 1"}},
		{"pass no shader", "package main\nfunc main() { engine.PostPass(engine.Pass{}) }", []string{"engine.PostPass: the pass has no Shader"}},
		{"pass extra", "package main\nfunc main() { engine.PostPass(engine.Pass{Shader: \"a.kage\", Extra: list{0, 0, 0, 0, 0}}) }", []string{"engine.Pass.Extra", "has 5 targets, the most is 3"}},
		{"pass params", "package main\nfunc main() { engine.PostPass(engine.Pass{Shader: \"a.kage\", Params: list{1, 2, 3, 4, 5}}) }", []string{"engine.Pass.Params", "has 5 numbers, the most is 4"}},
		{"pass unknown target", "package main\nfunc main() { engine.PostPass(engine.Pass{Shader: \"a.kage\", Src: 3}) }", []string{"engine.PostPass: Src: target 3 is not"}},
		{"pass unknown group", "package main\nfunc main() { engine.PostPass(engine.Pass{Shader: \"a.kage\", Extra: list{-3}}) }", []string{"engine.PostPass: Extra entry 0: target -3 is not"}},
		{"pass out", "package main\nfunc main() { engine.PostPass(engine.Pass{Shader: \"a.kage\", Out: engine.TargetFrame}) }", []string{"engine.PostPass: Out -1 is not"}},
		{"pass reads out", "package main\nfunc main() {\n\tt := engine.PostTarget(1)\n\tengine.PostPass(engine.Pass{Shader: \"a.kage\", Src: t, Out: t})\n}", []string{"engine.PostPass: the pass reads its own Out 1"}},
		{"final twice", "package main\nfunc main() {\n\tengine.FinalPass(engine.Pass{Shader: \"a.kage\"})\n\tengine.FinalPass(engine.Pass{Shader: \"a.kage\"})\n}", []string{"game.gs:4:", "engine.FinalPass: called twice"}},
		{"final src", "package main\nfunc main() { engine.FinalPass(engine.Pass{Shader: \"a.kage\", Src: engine.TargetFrame}) }", []string{"engine.FinalPass: the final pass reads the frame"}},
		{"target scale", "package main\nfunc main() { engine.PostTarget(0) }", []string{"engine.PostTarget: argument 1: scale 0 is not in 1..16"}},
		{"bloom src", "package main\nfunc main() { engine.Bloom(engine.BloomConfig{Src: 2}) }", []string{"engine.Bloom: Src: target 2 is not"}},
		{"fade", "package main\nfunc main() { engine.PostFade(1) }", []string{"engine.PostFade: argument 1: want a Color"}},
		{"camera twice", "package main\nfunc main() {\n\tengine.CameraRig(engine.CameraConfig{})\n\tengine.CameraRig(engine.CameraConfig{})\n}", []string{"game.gs:4:", "engine.CameraRig: called twice"}},
		{"camera mode", "package main\nfunc main() { engine.CameraRig(engine.CameraConfig{Mode: \"wobbly\"}) }", []string{"engine.CameraConfig.Mode", "want a follow mode"}},
		{"camera bounds", "package main\nfunc main() { engine.CameraRig(engine.CameraConfig{Bounds: vec2(1, 2)}) }", []string{"engine.CameraConfig.Bounds", "want Rect"}},
		{"camera none", "package main\nfunc main() { engine.CameraRig() }", []string{"engine.CameraRig: missing argument 1"}},
		{"volume bus", "package main\nfunc main() { engine.Volume(9, 1) }", []string{"engine.Volume: argument 1: bus 9 is not in 0..7"}},
		{"volume negative", "package main\nfunc main() { engine.Volume(engine.BusSFX, -1) }", []string{"engine.Volume: argument 2: -1 is negative"}},
		{"master negative", "package main\nfunc main() { engine.Master(-0.5) }", []string{"engine.Master: argument 1: -0.5 is negative"}},
		{"time scale negative", "package main\nfunc main() { engine.TimeScale(-1) }", []string{"engine.TimeScale: argument 1: -1 is negative"}},
		{"rect", "package main\nfunc main() { rect(1, 2, 3) }", []string{"missing argument 4"}},
		{"world is not there", "package main\nfunc main() { world.Spawn() }", []string{"game.gs:2:", "undefined: world"}},
		{"import", "package main\nimport \"global/lib/a\"\nfunc main() { a.F() }", []string{"could not import"}},
		{"syntax", "package main\nfunc main() { x := }", []string{"game.gs:2:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := loadText([]byte(tt.src))
			if err == nil {
				t.Fatalf("Load succeeded: %+v", g)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q:\n%v", want, err)
				}
			}
		})
	}
}

// TestConfigLiteral checks that a config literal's omitted fields keep the
// defaults and its fields read back, and that a scene's methods work.
func TestConfigLiteral(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	m := engine.Material{Friction: 0.5}
	cfg := engine.PhysicsConfig{Gravity: vec2(0, 9), DefaultMaterial: m}
	if cfg.Gravity.Y != 9 || cfg.Substeps != 0 || cfg.DefaultMaterial.Friction != 0.5 {
		engine.StartWorld("wrong.world.json", "", "")
		return
	}
	cfg.Substeps = 4
	cfg.Collision = engine.CollisionConfig{CellSize: 32, Stay: true}
	engine.Physics(cfg)
	s := engine.Scene("menu", engine.SceneOptions{DrawBelow: true})
	s.Behaviors(engine.Post)
	engine.StartWorld("ok.world.json", "", "")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if world, _ := g.FirstWorld(); world != "ok.world.json" {
		t.Fatalf("the literal did not read back: first world %q", world)
	}
	// The steps are physics, and the behaviors runner and the rooms, which
	// every game gets.
	if len(g.steps) != 3 || len(g.scenes) != 1 || len(g.scenes[0].steps) != 1 || !g.scenes[0].opts.DrawBelow {
		t.Errorf("steps %d, scenes %d", len(g.steps), len(g.scenes))
	}
}

// TestLoadTwice checks that the shared host types work for two games, one
// after the other.
func TestLoadTwice(t *testing.T) {
	for range 2 {
		if _, err := loadText([]byte("package main\nfunc main() { s := engine.Scene(\"a\", engine.SceneOptions{}); s.Behaviors(engine.Input); engine.StartWorld(\"x.world.json\", \"\", \"\") }")); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSetupLiterals checks that the config literals of the setup calls
// read back what they were given, seconds as seconds.
func TestSetupLiterals(t *testing.T) {
	_, err := loadText([]byte(`package main

func main() {
	c := engine.CameraConfig{SmoothTime: 0.25, Bounds: rect(1, 2, 3, 4)}
	c.Shake = engine.ShakeConfig{Decay: 2}
	r := engine.RoomConfig{Out: 0.5, OnEnter: engine.Func("global/lib/rooms", "Enter")}
	p := engine.Pass{Params: list{1, 2}, Extra: list{engine.TargetFrame}}
	s := engine.SpeechConfig{Buffer: 0.1}
	ok := c.SmoothTime == 0.25 && c.Bounds.Max.X == 4 && c.Shake.Decay == 2 &&
		r.Out == 0.5 && r.OnEnter != nil && r.OnLeave == nil &&
		len(p.Params) == 4 && p.Params[1] == 2 && len(p.Extra) == 1 && p.Extra[0] == -1 &&
		s.Buffer > 0.099 && s.Buffer < 0.101
	if !ok {
		print(c.SmoothTime, c.Bounds.Max.X, c.Shake.Decay, r.Out, p.Params, p.Extra, s.Buffer)
		return
	}
	engine.StartWorld("ok.world.json", "", "")
}
`))
	if err != nil {
		t.Fatal(err)
	}
}
