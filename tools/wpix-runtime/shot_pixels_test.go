//go:build ebitentest && !editor && !js

package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The mover is a game whose picture differs in every tick: its library moves
// every Transform to the right.
const (
	moverGame = `package main

func main() {
	engine.System(engine.Simulate, "mover", "global/lib/mover", "Mover")
}
`
	moverLib = `package mover

type Mover struct{}

func (m *Mover) Update(dt) {
	for e := range world.Query(comp.Transform) {
		e.Transform.Pos.X += 60 * dt
	}
}
`
	moverWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":16,"y":16},
	"tilesets":[],"layers":[{"id":"actors","kind":"objects"}],
	"rooms":[{"id":"start","position":{"x":0,"y":0},"size":{"x":160,"y":96},"objects":[
		{"id":"hero","layer":"actors","components":{"Transform":{"Pos":{"X":0,"Y":0},"Scale":{"X":1,"Y":1}},"Sprite":{"ID":"start/box.png"}}}]}]}`
)

// writeBox writes a white square as a picture.
func writeBox(file string) error {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return err
	}
	return os.WriteFile(file, data.Bytes(), 0o644)
}

// moverDir writes the mover with the text lib as its library.
func moverDir(t *testing.T, lib string) string {
	t.Helper()
	dir := copyGame(t)
	folder := filepath.Join(dir, "assets", "global", "lib", "mover")
	err := errors.Join(
		os.MkdirAll(folder, 0o755),
		os.WriteFile(filepath.Join(dir, "game.gs"), []byte(moverGame), 0o644),
		os.WriteFile(filepath.Join(folder, "mover.gs"), []byte(lib), 0o644),
		writeBox(filepath.Join(dir, "assets", "start", "box.png")),
		os.WriteFile(filepath.Join(dir, "assets", "start", "start.world.json"), []byte(moverWorld), 0o644),
	)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestShot runs the built program with --shot, as a CI machine does.
func TestShot(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "wpix-runtime.exe")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out := t.TempDir()
	// run starts the program without a sound device and returns its exit code
	// and what it printed.
	run := func(t *testing.T, env []string, args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = append(append(os.Environ(), "HOME="+out, "PULSE_SERVER=none"), env...)
		text, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), string(text)
	}
	read := func(t *testing.T, name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	mover := moverDir(t, moverLib)
	start := []string{"--world", "start/start.world.json"}

	t.Run("exact ticks", func(t *testing.T) {
		for _, name := range []string{"a", "b"} {
			args := append(slices.Clone(start), "--shot", filepath.Join(out, name+".png"), "--shot-at", "10,30", mover)
			if code, text := run(t, nil, args...); code != 0 {
				t.Fatalf("exit code %d:\n%s", code, text)
			}
		}
		if !bytes.Equal(read(t, "a-10.png"), read(t, "b-10.png")) || !bytes.Equal(read(t, "a-30.png"), read(t, "b-30.png")) {
			t.Error("two runs gave different pictures of the same tick")
		}
		if bytes.Equal(read(t, "a-10.png"), read(t, "a-30.png")) {
			t.Error("the pictures of tick 10 and 30 are equal")
		}
	})
	t.Run("smaller", func(t *testing.T) {
		if code, text := run(t, nil, "--shot", filepath.Join(out, "small.png"), "--shot-max", "64", copyGame(t)); code != 0 {
			t.Fatalf("exit code %d:\n%s", code, text)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(read(t, "small.png")))
		if err != nil || max(cfg.Width, cfg.Height) != 64 {
			t.Errorf("size %dx%d, %v", cfg.Width, cfg.Height, err)
		}
	})
	t.Run("script error", func(t *testing.T) {
		dir := moverDir(t, strings.Replace(moverLib, "60 * dt", "e.Nothing.At.All", 1))
		if code, text := run(t, nil, append(start, "--shot", filepath.Join(out, "x.png"), dir)...); code != 1 {
			t.Errorf("exit code %d:\n%s", code, text)
		}
	})
	t.Run("too slow", func(t *testing.T) {
		code, text := run(t, nil, "--shot", filepath.Join(out, "x.png"), "--shot-at", "9000", "--timeout", "1s", copyGame(t))
		if code != 1 || !strings.Contains(text, "tick 9000 did not come within 1s") {
			t.Errorf("exit code %d:\n%s", code, text)
		}
	})
	// script writes the script from outside and returns its flags, with the
	// pictures in the folder name of out.
	script := func(t *testing.T, name, text string) []string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "auto.gs")
		if err := os.WriteFile(file, []byte("package main\n\n"+text), 0o644); err != nil {
			t.Fatal(err)
		}
		return append(slices.Clone(start), "--script", file, "--shots", filepath.Join(out, name))
	}
	t.Run("script from outside", func(t *testing.T) {
		const text = `func Update(dt) {
	for e := range world.Query(comp.Transform) {
		if e.Transform.Pos.X > 9.5 && e.Transform.Pos.X < 10.5 {
			auto.Shot("ten")
		}
		if e.Transform.Pos.X > 19.5 {
			auto.Shot("ten")
			auto.Shot("twenty")
			auto.Exit()
		}
	}
}

func Close() { print("closed") }
`
		code, printed := run(t, nil, append(script(t, "s", text), mover)...)
		if code != 0 || strings.Count(printed, "closed") != 1 {
			t.Fatalf("exit code %d:\n%s", code, printed)
		}
		// The script saw the mover at 10 in one of these ticks: the picture is
		// of that tick, not of one before or after.
		args := append(slices.Clone(start), "--shot", filepath.Join(out, "t.png"), "--shot-at", "8,9,10,11,12", mover)
		if code, text := run(t, nil, args...); code != 0 {
			t.Fatalf("exit code %d:\n%s", code, text)
		}
		var same []string
		for _, tick := range []string{"8", "9", "10", "11", "12"} {
			if bytes.Equal(read(t, "s/ten.png"), read(t, "t-"+tick+".png")) {
				same = append(same, tick)
			}
		}
		if len(same) != 1 {
			t.Errorf("the picture is equal to those of the ticks %v, want one", same)
		}
		if bytes.Equal(read(t, "s/ten.png"), read(t, "s/twenty.png")) {
			t.Error("the two pictures are equal")
		}
	})
	t.Run("the script of the guide", func(t *testing.T) {
		page, err := os.ReadFile("../../doc/guide/engine/script-from-outside.md")
		if err != nil {
			t.Fatal(err)
		}
		shown := regexp.MustCompile("(?s)```go\npackage main\n(.*?)```").FindSubmatch(page)
		if shown == nil {
			t.Fatal("the page shows no script")
		}
		dir := t.TempDir()
		err = errors.Join(os.CopyFS(dir, os.DirFS("../../doc/guide/start/first-game")), os.MkdirAll(filepath.Join(dir, "assets/global/sprites"), 0o755))
		if err := errors.Join(err, writeBox(filepath.Join(dir, "assets/global/sprites/player.png"))); err != nil {
			t.Fatal(err)
		}
		args := script(t, "guide", string(shown[1]))[len(start):]
		if code, text := run(t, nil, append(args, dir)...); code != 0 {
			t.Fatalf("exit code %d:\n%s", code, text)
		}
		read(t, "guide/end.png")
	})
	t.Run("script that fails", func(t *testing.T) {
		code, text := run(t, nil, append(script(t, "f", "func Update(dt) { auto.Shot(\"last\"); auto.Fail(\"no boss\") }\n"), mover)...)
		if code != 1 || !strings.Contains(text, "no boss") {
			t.Errorf("exit code %d:\n%s", code, text)
		}
		read(t, "f/last.png")
	})
	t.Run("script that never ends", func(t *testing.T) {
		code, text := run(t, nil, append(script(t, "n", "func Update(dt) {}\n"), "--timeout", "1s", mover)...)
		if code != 1 || !strings.Contains(text, "did not end the game within 1s") {
			t.Errorf("exit code %d:\n%s", code, text)
		}
	})
	t.Run("pictures of tests", func(t *testing.T) {
		const text = `package tests

func TestMoves(t) {
	t.StartWorld("start/start.world.json")
	t.Shot("at the start")
	t.Step(20)
	t.Shot("later")
}

func TestParts(t) {
	t.RunNew("one", func(t) { t.StartWorld("start/start.world.json"); t.Shot("at the start") })
}
`
		dir := moverDir(t, moverLib)
		game := strings.Replace(moverGame, "{\n", "{\n\tengine.StartWorld(\"start/start.world.json\", \"start\", \"\")\n", 1)
		err := errors.Join(os.WriteFile(filepath.Join(dir, "game.gs"), []byte(game), 0o644), os.MkdirAll(filepath.Join(dir, "assets/tests"), 0o755), os.WriteFile(filepath.Join(dir, "assets/tests/a_test.gs"), []byte(text), 0o644))
		if err != nil {
			t.Fatal(err)
		}
		code, printed := run(t, nil, "--test", "--shots", filepath.Join(out, "tests"), dir)
		if code != 0 || !strings.Contains(printed, "later.png") || !strings.Contains(printed, "2 passed") {
			t.Fatalf("exit code %d:\n%s", code, printed)
		}
		first, later := read(t, "tests/tests/TestMoves/at-the-start.png"), read(t, "tests/tests/TestMoves/later.png")
		if bytes.Equal(first, later) {
			t.Error("the two pictures are equal")
		}
		if !bytes.Equal(first, read(t, "tests/tests/TestParts/one/at-the-start.png")) {
			t.Error("two games show the same tick differently")
		}
	})
	t.Run("no display", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("only Linux can be without a display")
		}
		if code, text := run(t, []string{"DISPLAY=", "WAYLAND_DISPLAY="}, "--shot", filepath.Join(out, "x.png"), copyGame(t)); code != 1 || !strings.Contains(text, "xvfb-run") {
			t.Errorf("exit code %d:\n%s", code, text)
		}
	})
}
