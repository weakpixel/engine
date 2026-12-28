package gametest_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// mapFiles is a world with a 2x1 room whose tileset needs an image: assets that are
// each a dependency of the one before.
func mapFiles(t *testing.T) fstest.MapFS {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"m.world.json": {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"r","tileSize":{"x":8,"y":8},
			"tilesets":[{"id":"t","source":"t.tsj"}],"layers":[{"id":"a","kind":"tiles","tilesets":["t"]}],
			"rooms":[{"id":"r","position":{"x":0,"y":0},"size":{"x":16,"y":8},"layers":{"a":{"width":2,"height":1,"tiles":[0,1]}},"objects":[]}]}`)},
		"t.tsj": {Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":2}`)},
		"t.png": {Data: buf.Bytes()},
	}
}

// spawnTicks loads the room in a new engine and returns the ticks until it
// has spawned.
func spawnTicks(t *testing.T, fsys fstest.MapFS) int {
	cfg, _ := gametest.Config(game.Config{FS: fsys})
	e := game.New(cfg)
	defer e.Close()
	l, err := e.LoadRoom("m.world.json", "", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return gametest.StepUntil(t, e, 60, "the room spawns", l.Spawned)
}

// With inline assets a room spawns on the same tick in every run, also
// under -race, where workers and the commit budget would vary it.
func TestInlineLoadIsDeterministic(t *testing.T) {
	fsys := mapFiles(t)
	want := spawnTicks(t, fsys)
	if want == 0 {
		t.Fatal("the room spawned without a tick")
	}
	for i := range 20 {
		if got := spawnTicks(t, fsys); got != want {
			t.Fatalf("run %d: the room spawned after %d ticks, want %d", i, got, want)
		}
	}
}

func TestConfig(t *testing.T) {
	t.Run("new source", func(t *testing.T) {
		cfg, src := gametest.Config(game.Config{Width: 320, Height: 180, TPS: 30})
		if !cfg.NoAudio || !cfg.InlineAssets || !cfg.Input.HideTouchControls || cfg.TPS != 30 {
			t.Fatalf("config %+v", cfg)
		}
		if src == nil || cfg.Input.Source != src || src.Frame.Width != 320 || src.Frame.Height != 180 {
			t.Fatalf("source %v, frame %dx%d", src, src.Frame.Width, src.Frame.Height)
		}
	})
	t.Run("default size", func(t *testing.T) {
		_, src := gametest.Config(game.Config{})
		if src.Frame.Width != 640 || src.Frame.Height != 360 {
			t.Fatalf("frame %dx%d, want 640x360", src.Frame.Width, src.Frame.Height)
		}
	})
	t.Run("own source", func(t *testing.T) {
		own := &input.ManualSource{}
		cfg, src := gametest.Config(game.Config{Input: game.InputConfig{Source: own}})
		if src != own || cfg.Input.Source != own {
			t.Fatal("Config replaced the game's own source")
		}
	})
}

func TestStep(t *testing.T) {
	cfg, _ := gametest.Config(game.Config{})
	e := game.New(cfg)
	defer e.Close()
	gametest.Step(t, e, 3)
	if got, want := e.Time().UnscaledElapsed, 3*e.Time().Unscaled; got != want {
		t.Fatalf("game time after 3 steps = %v, want %v", got, want)
	}
}

// fatalTB records the message of Fatalf and stops its goroutine, as
// testing.T does.
type fatalTB struct {
	testing.TB
	msg string
}

func (f *fatalTB) Helper() {}

func (f *fatalTB) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func TestStepUntil(t *testing.T) {
	cfg, _ := gametest.Config(game.Config{})
	e := game.New(cfg)
	defer e.Close()

	if n := gametest.StepUntil(t, e, 10, "nothing", func() bool { return true }); n != 0 {
		t.Errorf("a condition that already holds ran %d ticks, want 0", n)
	}
	calls := 0
	if n := gametest.StepUntil(t, e, 10, "the third check", func() bool { calls++; return calls == 3 }); n != 2 {
		t.Errorf("ran %d ticks, want 2", n)
	}

	f := &fatalTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		gametest.StepUntil(f, e, 5, "the moon", func() bool { return false })
	}()
	<-done
	if !strings.Contains(f.msg, "gametest: the moon not reached after 5 ticks") {
		t.Errorf("failure message %q", f.msg)
	}
}
