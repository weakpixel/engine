package scriptgame

import (
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	g, err := Load("game.gs", []byte("package main\nfunc main() { engine.Start(\"a.level.json\") }\n"))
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
	g, err = Load("game.gs", []byte("package main\nfunc main() { engine.Startup(false); engine.Start(\"a\") }\n"))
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
		{"no start", "package main\nfunc main() { engine.Title(\"x\") }", []string{"main never called engine.Start(level)"}},
		{"start twice", "package main\nfunc main() {\n\tengine.Start(\"a\")\n\tengine.Start(\"b\")\n}", []string{"game.gs:4:", "engine.Start", "called twice"}},
		{"start empty", "package main\nfunc main() { engine.Start(\"\") }", []string{"the level key is empty"}},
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
		{"world is not there", "package main\nfunc main() { world.Spawn() }", []string{"game.gs:2:", "undefined: world"}},
		{"import", "package main\nimport \"global/lib/a\"\nfunc main() { a.F() }", []string{"could not import"}},
		{"syntax", "package main\nfunc main() { x := }", []string{"game.gs:2:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := Load("game.gs", []byte(tt.src))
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
	g, err := Load("game.gs", []byte(`package main

func main() {
	m := engine.Material{Friction: 0.5}
	cfg := engine.PhysicsConfig{Gravity: vec2(0, 9), DefaultMaterial: m}
	if cfg.Gravity.Y != 9 || cfg.Substeps != 0 || cfg.DefaultMaterial.Friction != 0.5 {
		engine.Start("wrong")
		return
	}
	cfg.Substeps = 4
	cfg.Collision = engine.CollisionConfig{CellSize: 32, Stay: true}
	engine.Physics(cfg)
	s := engine.Scene("menu", engine.SceneOptions{Layer: 5})
	s.Behaviors(engine.Post)
	engine.Start("ok")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if g.FirstLevel() != "ok" {
		t.Fatalf("the literal did not read back: first level %q", g.FirstLevel())
	}
	if len(g.steps) != 1 || len(g.scenes) != 1 || len(g.scenes[0].steps) != 1 || g.scenes[0].opts.Layer != 5 {
		t.Errorf("steps %d, scenes %d", len(g.steps), len(g.scenes))
	}
}

// TestLoadTwice checks that the shared host types work for two games, one
// after the other.
func TestLoadTwice(t *testing.T) {
	for range 2 {
		if _, err := Load("game.gs", []byte("package main\nfunc main() { s := engine.Scene(\"a\", engine.SceneOptions{}); s.Behaviors(engine.Input); engine.Start(\"x\") }")); err != nil {
			t.Fatal(err)
		}
	}
}
