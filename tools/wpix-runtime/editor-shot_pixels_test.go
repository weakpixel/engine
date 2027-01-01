//go:build ebitentest && !editor && !js

package main

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEditorShot runs the built level editor with --shot and --script.
func TestEditorShot(t *testing.T) {
	out := t.TempDir()
	bin := filepath.Join(out, "wpix-level-editor.exe")
	if text, err := exec.Command("go", "build", "-tags", "editor", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	dir := moverDir(t, moverLib)
	box := `{"objects":[{"id":"box","components":{"Transform":{},"Sprite":{"ID":"start/box.png"}}}]}`
	const script = `package main

func Update(dt) {
	for e := range world.Query(comp.Transform, comp.Sprite) {
		e.Transform.Pos.X += 2
		if e.Transform.Pos.X > 60 {
			auto.Shot("moved")
			auto.Exit()
		}
	}
}
`
	game := strings.Replace(moverGame, "{\n", "{\n\tengine.StartWorld(\"start/start.world.json\", \"start\", \"\")\n", 1)
	err := errors.Join(
		os.WriteFile(filepath.Join(dir, "game.gs"), []byte(game), 0o644),
		os.WriteFile(filepath.Join(dir, "assets/start/box.prefab.json"), []byte(box), 0o644),
		os.WriteFile(filepath.Join(dir, "assets/start/bad.world.json"), []byte(strings.Replace(moverWorld, "box.png", "none.png", 1)), 0o644),
		os.WriteFile(filepath.Join(out, "a.gs"), []byte(script), 0o644),
	)
	if err != nil {
		t.Fatal(err)
	}
	const room = "start/start.world.json#start"
	for _, tt := range []struct {
		name string
		args []string
		code int
		want string // in the output
		file string // the picture it writes
		size int    // the longer side
	}{
		{"room", []string{"--open", room, "--shot", "room.png", "--shot-max", "400"}, 0, "", "room.png", 400},
		{"prefab", []string{"--open", "start/box.prefab.json", "--shot", "prefab.png"}, 0, "", "prefab.png", 1280},
		{"play", []string{"--open", room, "--play", "--shot", "play.png", "--shot-at", "5"}, 0, "", "play.png", 0},
		{"script", []string{"--open", room, "--play", "--script", "a.gs", "--shots", "."}, 0, "", "moved.png", 0},
		{"missing sprite", []string{"--open", "start/bad.world.json#start", "--shot", "bad.png"}, 1, "none.png", "", 0},
		{"missing world", []string{"--open", "no.world.json", "--shot", "x.png"}, 1, "no.world.json", "", 0},
		{"no file", []string{"--shot", "x.png"}, 2, "need --open", "", 0},
		{"script without play", []string{"--open", room, "--script", "a.gs"}, 2, "--script needs --play", "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(bin, append(tt.args, dir)...)
			cmd.Dir = out
			text, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if code := cmd.ProcessState.ExitCode(); code != tt.code || !strings.Contains(string(text), tt.want) {
				t.Fatalf("exit code %d, want %d with %q:\n%s", code, tt.code, tt.want, text)
			}
			if tt.file == "" {
				return
			}
			data, err := os.ReadFile(filepath.Join(out, tt.file))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); tt.size != 0 && b.Dx() != tt.size {
				t.Errorf("the picture is %v, want %d wide", b, tt.size)
			}
			if !hasWhite(img) {
				t.Error("the picture does not show the box")
			}
		})
	}
}
