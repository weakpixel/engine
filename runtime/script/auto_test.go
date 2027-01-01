package script

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/internal/shotenv"
)

// runAuto runs a game with src as the script from outside, until it ends or
// for 200 ticks.
func runAuto(t *testing.T, src string, files map[string]string, edit func(*game.Config)) (*testEngine, error) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "auto.gs")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(shotenv.Script, file)
	t.Setenv(shotenv.Dir, t.TempDir())
	if files == nil {
		files = map[string]string{}
	}
	if edit == nil {
		edit = func(*game.Config) {}
	}
	te := newTestEngineConfig(t, files, edit)
	for range 200 {
		if err := te.e.Update(); err != nil {
			return te, err
		}
	}
	return te, nil
}

func TestAutoScript(t *testing.T) {
	combat := map[string]string{"global/lib/combat/combat.gs": "package combat\n\nconst Most = 3\n"}
	tests := []struct {
		name, src string
		files     map[string]string
		out       string // what it prints
		err       string // in an error of the run or one that was reported; "" for a clean end
	}{
		{name: "the steps of a run", src: `package main

var n = 0

func Init() { print("init") }

func Update(dt) {
	n++
	print(n, dt > 0.0)
	if n == 2 {
		auto.Exit()
	}
}

func Close() { print("close") }
`, out: "init\n1 true\n2 true\nclose\n"},
		{name: "import and the world", src: `package main

import "global/lib/combat"

func Init() {
	world.Spawn(comp.test.Health{HP: 7})
}

func Update(dt) {
	for e := range world.Query(comp.test.Health) {
		print(e.test.Health.HP, combat.Most)
		auto.Exit()
	}
}
`, files: combat, out: "7 3\n"},
		{name: "fail", src: "package main\nfunc Update(dt) { auto.Fail(\"no boss\") }\nfunc Close() { print(\"close\") }\n", out: "close\n", err: "auto.gs:2:"},
		{name: "error in Update", src: "package main\nfunc Update(dt) { print(list{}[1]) }\n", err: "auto.gs:2:"},
		{name: "error in Close", src: "package main\nfunc Update(dt) { auto.Exit() }\nfunc Close() { print(list{}[1]) }\n", err: "auto.gs:3:"},
		{name: "does not compile", src: "package main\nfunc Update(dt) { nope() }\n", err: "auto.gs:2:"},
		{name: "wrong argument", src: "package main\nfunc Update(dt) { auto.Shot(3) }\n", err: "auto.gs:2:"},
		{name: "bad file name", src: "package main\nfunc Update(dt) { auto.Shot(\"../x\") }\n", err: "is not a file name"},
		{name: "no such action", src: "package main\nfunc Update(dt) { auto.Press(\"fly\") }\n", err: `no action "fly"`},
		{name: "another package", src: "package behavior\nfunc Update(self, dt) {}\n", err: "starts with package main"},
		{name: "no function", src: "package main\nfunc update() {}\n", err: "no func Update(dt)"},
		{name: "declares a component", src: "package main\n\n// +game:component\ntype Boss struct {\n\tHP int\n}\n\nfunc Update(dt) { auto.Exit() }\n", err: "cannot declare components"},
		{name: "the game's script fails", src: "package main\nfunc Update(dt) {}\n",
			files: map[string]string{"global/lib/combat/combat.gs": "package combat\nvar x = nope\n"}, err: "combat.gs:2:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			te, err := runAuto(t, tt.src, tt.files, nil)
			if got := te.out.String(); got != tt.out {
				t.Errorf("printed %q, want %q", got, tt.out)
			}
			if tt.err == "" {
				if err != ebiten.Termination || len(te.errors) > 0 {
					t.Errorf("Update = %v, errors %v", err, te.errors)
				}
				return
			}
			if err == nil || errors.Is(err, ebiten.Termination) {
				t.Errorf("Update = %v, want an error", err)
			}
			if all := errors.Join(append(te.errors, err)...).Error(); !strings.Contains(all, tt.err) {
				t.Errorf("got %q, want %q", all, tt.err)
			}
		})
	}
}

func TestAutoScriptControls(t *testing.T) {
	file := filepath.Join(t.TempDir(), "auto.gs")
	src := `package main

var n = 0

func Update(dt) {
	p := input.Player(0)
	print(p.Down("jump"), p.Axis("steer"))
	n++
	switch n {
	case 1:
		auto.Press("jump")
		auto.Hold("steer", 1)
	case 3:
		auto.Release("steer")
	case 4:
		auto.Exit()
	}
}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(shotenv.Script, file)
	te := newAPIEngine(t, nil)
	var err error
	for range 100 {
		if err = te.e.Update(); err != nil {
			break
		}
	}
	if err != ebiten.Termination || len(te.errors) > 0 {
		t.Fatalf("Update = %v, errors %v", err, te.errors)
	}
	if got, want := te.out.String(), "false 0\ntrue 1\nfalse 1\nfalse 0\n"; got != want {
		t.Errorf("printed %q, want %q", got, want)
	}
}

func TestAutoIsNotInTheGame(t *testing.T) {
	te, _ := runAuto(t, "package main\nfunc Update(dt) { auto.Exit() }\n",
		map[string]string{"global/lib/combat/combat.gs": "package combat\nfunc F() { auto.Exit() }\n"}, nil)
	if len(te.errors) != 1 || !strings.Contains(te.errors[0].Error(), "auto") {
		t.Errorf("errors %v, want one about the unknown name auto", te.errors)
	}
}
