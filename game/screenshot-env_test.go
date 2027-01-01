package game

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/internal/shotenv"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestParseShotEnv(t *testing.T) {
	cfg, env, errs := parseShotEnv(ScreenshotConfig{Dir: "shots"}, envOf(map[string]string{
		shotenv.Key: "F12", shotenv.Dir: "out", shotenv.At: "60, 1,60", shotenv.Quit: "1",
	}))
	if len(errs) != 0 || cfg.Key != input.KeyF12 || cfg.Dir != "out" || !env.quit || !slices.Equal(env.at, []int{1, 60}) {
		t.Fatalf("got %+v %+v %v", cfg, env, errs)
	}

	// A key set in code wins over the variable; bad values are reported
	// and skipped, good ones still apply.
	cfg, env, errs = parseShotEnv(ScreenshotConfig{Key: input.KeyF11}, envOf(map[string]string{
		shotenv.Key: "Nope", shotenv.At: "x,0,5",
	}))
	if cfg.Key != input.KeyF11 || !slices.Equal(env.at, []int{5}) || len(errs) != 2 {
		t.Fatalf("got %+v %+v %v", cfg, env, errs)
	}
	cfg, _, errs = parseShotEnv(ScreenshotConfig{}, envOf(map[string]string{shotenv.Key: "Nope"}))
	if cfg.Key != 0 || len(errs) != 1 {
		t.Fatalf("bad key: %+v %v", cfg, errs)
	}
}

func TestShotHotkey(t *testing.T) {
	src := &input.ManualSource{}
	e := New(Config{NoAudio: true, Screenshots: ScreenshotConfig{Key: input.KeyF12, KeyTarget: ShotWindow},
		Input: InputConfig{Source: src, HideTouchControls: true}})
	defer e.Close()
	queued := func() int { return len(e.shots.queue) }
	e.Update()
	if queued() != 0 {
		t.Fatal("request without a key press")
	}
	src.Frame.Keys.Set(input.KeyF12)
	e.Update()
	e.Update() // held: no repeat
	if queued() != 1 || e.shots.queue[0].Target != ShotWindow {
		t.Fatalf("queued %d after one press", queued())
	}
	src.Frame.Keys.Clear(input.KeyF12)
	e.Update()
	src.Frame.Keys.Set(input.KeyF12)
	e.Update()
	if queued() != 2 {
		t.Fatalf("queued %d after two presses", queued())
	}
}

// pausedTool pauses the game every tick.
type pausedTool struct{}

func (pausedTool) Init(*Engine)                          {}
func (pausedTool) Input(src input.Source) input.Source   { return src }
func (pausedTool) DrawFinal(*Engine, ebiten.FinalScreen) {}

func (pausedTool) Tick(*Engine) TickMode { return TickPause }

func TestShotHotkeyWhilePaused(t *testing.T) {
	src := &input.ManualSource{}
	e := New(Config{NoAudio: true, Tool: pausedTool{}, Screenshots: ScreenshotConfig{Key: input.KeyF12},
		Input: InputConfig{Source: src, HideTouchControls: true}})
	defer e.Close()
	e.Update()
	src.Frame.Keys.Set(input.KeyF12)
	e.Update()
	if len(e.shots.queue) != 1 {
		t.Fatalf("queued %d while paused", len(e.shots.queue))
	}
}

// newShotEngine returns an engine without devices whose schedule is env.
func newShotEngine(t *testing.T, env shotEnv) *Engine {
	t.Helper()
	e := New(Config{NoAudio: true, Input: InputConfig{Source: &input.ManualSource{}, HideTouchControls: true}})
	t.Cleanup(e.Close)
	e.shots.env = env
	return e
}

// drawn stands in for a Draw that captured the frame: it takes the queued
// requests and delivers res for each.
func drawn(e *Engine, res ShotResult) (n int) {
	n = len(e.shots.queue)
	for _, req := range e.shots.queue {
		e.finishShot(req, res)
	}
	e.shots.queue = e.shots.queue[:0]
	e.shots.env.framing = false
	return n
}

func TestShotAtSchedule(t *testing.T) {
	e := newShotEngine(t, shotEnv{at: []int{2, 4}, quit: true})
	var got []uint64
	for range 20 {
		// Ebiten may run several ticks for one frame.
		for range 3 {
			if err := e.Update(); err == ebiten.Termination {
				if want := []uint64{2, 4}; !slices.Equal(got, want) {
					t.Fatalf("captured ticks %v, want %v", got, want)
				}
				return
			} else if err != nil {
				t.Fatal(err)
			}
		}
		if drawn(e, ShotResult{}) > 0 {
			got = append(got, e.ticks)
		}
	}
	t.Fatal("the game did not end")
}

func TestShotQuitErrors(t *testing.T) {
	failed := errors.New("disk full")
	tests := []struct {
		name string
		env  shotEnv
		tick func(e *Engine)
		want string
	}{
		{"capture failed", shotEnv{at: []int{1}, quit: true}, func(e *Engine) { drawn(e, ShotResult{Err: failed}) }, "disk full"},
		{"game ended first", shotEnv{at: []int{9}, quit: true}, func(e *Engine) { e.Quit() }, "the game ended before tick 9"},
		{"too slow", shotEnv{at: []int{900}, quit: true, timeout: time.Nanosecond}, func(*Engine) {}, "tick 900 did not come within 1ns"},
		{"no frame", shotEnv{at: []int{1}, quit: true, timeout: time.Nanosecond}, func(*Engine) { time.Sleep(time.Millisecond) }, "did not come|no picture within 1ns"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newShotEngine(t, tt.env)
			for range 10 {
				if err := e.Update(); err != nil {
					for want := range strings.SplitSeq(tt.want, "|") {
						if strings.Contains(err.Error(), want) {
							return
						}
					}
					t.Fatalf("err = %v, want %q", err, tt.want)
				}
				tt.tick(e)
			}
			t.Fatal("the game did not end")
		})
	}
}

// TestShotBeforeQuit checks that a game that ends in the tick of a capture
// still writes it.
func TestShotBeforeQuit(t *testing.T) {
	e := newShotEngine(t, shotEnv{at: []int{1}, quit: true})
	e.AddRunner(StageSimulate, "quit", quitRunner{})
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if n := drawn(e, ShotResult{}); n != 1 {
		t.Fatalf("%d captures", n)
	}
	if err := e.Update(); err != ebiten.Termination {
		t.Fatalf("err = %v", err)
	}
}

type quitRunner struct{}

func (quitRunner) Run(ctx *Context) { ctx.Engine.Quit() }

func TestShotEnvFiles(t *testing.T) {
	for _, tt := range []struct {
		at   string
		want []string
	}{{"", []string{"a.png"}}, {"3", []string{"a.png"}}, {"1,2", []string{"a-1.png", "a-2.png"}}} {
		_, env, errs := parseShotEnv(ScreenshotConfig{}, envOf(map[string]string{shotenv.File: "a.png", shotenv.At: tt.at, shotenv.Max: "80"}))
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		e := newShotEngine(t, env)
		var got []string
		for range 4 {
			e.Update()
			for _, r := range e.shots.queue {
				if r.MaxSize != 80 {
					t.Errorf("MaxSize = %d", r.MaxSize)
				}
				got = append(got, r.Path)
			}
			drawn(e, ShotResult{})
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("at %q: files %v, want %v", tt.at, got, tt.want)
		}
	}
	_, env, errs := parseShotEnv(ScreenshotConfig{}, envOf(map[string]string{shotenv.Max: "x", shotenv.Timeout: "y", shotenv.Quit: "1"}))
	if len(errs) != 2 || env.quit {
		t.Errorf("bad values: %+v %v", env, errs)
	}
}

func TestHiddenConfig(t *testing.T) {
	c := Config{Startup: &StartupConfig{}}.hide()
	if !c.NoAudio || !c.InlineAssets || c.Startup != nil || c.Input.Source == nil || c.Window != (hiddenWindow{}) {
		t.Errorf("hidden config: %+v", c)
	}
	src, win := &input.ManualSource{}, NewMemoryWindow(1, 1)
	if c := (Config{Input: InputConfig{Source: src}, Window: win}).hide(); c.Input.Source != src || c.Window != Window(win) {
		t.Error("a source or window of the game was replaced")
	}
	if c := (Config{Tool: pausedTool{}}).hide(); c.Window != nil {
		t.Error("a tool lost its memory window")
	}
}

func TestShrinkShot(t *testing.T) {
	white := func(w, h int) []byte { return bytes.Repeat([]byte{255}, 4*w*h) }
	for _, tt := range []struct{ w, h, limit, nw, nh int }{
		{400, 100, 100, 100, 25}, {100, 400, 100, 25, 100}, {40, 30, 100, 40, 30}, {40, 30, 0, 40, 30}, {1000, 1, 10, 10, 1}, {7, 5, 3, 3, 2},
	} {
		pix, w, h := shrinkShot(white(tt.w, tt.h), tt.w, tt.h, tt.limit)
		if w != tt.nw || h != tt.nh || !bytes.Equal(pix, white(w, h)) {
			t.Errorf("%dx%d to %d: %dx%d, or not white any more", tt.w, tt.h, tt.limit, w, h)
		}
	}
	// A black and a white pixel become one gray one.
	pix, _, _ := shrinkShot([]byte{0, 0, 0, 255, 255, 255, 255, 255}, 2, 1, 1)
	if !bytes.Equal(pix, []byte{128, 128, 128, 255}) {
		t.Errorf("average = %v", pix)
	}
}

func TestScriptWithoutScripts(t *testing.T) {
	_, env, _ := parseShotEnv(ScreenshotConfig{}, envOf(map[string]string{shotenv.Script: "a.gs"}))
	e := &Engine{}
	if _, err := env.update(e); err == nil || !strings.Contains(err.Error(), "runs no scripts") {
		t.Errorf("update = %v", err)
	}
}
