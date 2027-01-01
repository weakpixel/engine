package game

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/internal/shotenv"
)

// shotEnv is the WPIX_SCREENSHOT_AT schedule: the ticks still to capture
// (ascending), the ticks counted so far and the captures not delivered yet.
// The zero value is inactive.
type shotEnv struct {
	at    []int
	n     int
	quit  bool
	began bool // the initial load was done, so the ticks count

	// file is where the captures go, "" for new names in the folder; each
	// gets its tick in the name when there are several. max is their
	// ShotRequest.MaxSize.
	file    string
	several bool
	max     int

	// framing is set from the tick of a capture until its frame is drawn:
	// the game stands still meanwhile, so the picture is of that tick also
	// when Ebiten runs several ticks per frame.
	framing     bool
	framingAt   time.Time
	outstanding int
	// err is the first capture that failed; with quit the game ends with it.
	err error
	// timeout, with quit, bounds the time since the first Update.
	timeout time.Duration
	started time.Time
	// script is the file of WPIX_SCRIPT, whose run auto controls once package
	// script asked for it.
	script string
	auto   *AutoRun
	// ended, when set, is called with the exit code once the run is over. New
	// sets it for the process's own environment, tests do not.
	ended func(code int)
}

// active reports whether ticks are left to capture.
func (s *shotEnv) active() bool { return len(s.at) > 0 }

// maxFraming is how long a game that goes on after its captures stands still
// for the frame of one.
const maxFraming = time.Second

// endGrace is how long the game loop may take to stop after the last
// capture, before the process ends without it ([shotenv.EndWithin]). A program
// that wants another exit code calls that with less.
const endGrace = 5 * time.Second

// pending reports whether the run has something left to do: a capture, or the
// script from outside.
func (s *shotEnv) pending() bool {
	return s.active() || s.outstanding > 0 || s.auto != nil && !s.auto.over
}

// counts reports whether the schedule wants to know when the initial load is
// over.
func (s *shotEnv) counts() bool { return s.active() || s.auto != nil }

// tick counts one tick after the initial load and requests the capture that
// is due.
func (s *shotEnv) tick(e *Engine) {
	s.n++
	if len(s.at) == 0 || s.at[0] > s.n {
		return
	}
	file := s.file
	if file != "" && s.several {
		file = shotenv.FileAt(file, s.at[0])
	}
	s.at = s.at[1:]
	s.request(e, file)
}

// request captures the frame of the running tick into file and holds the game
// until it is drawn.
func (s *shotEnv) request(e *Engine, file string) {
	s.outstanding++
	s.framing, s.framingAt = true, time.Now()
	e.Screenshot(ShotRequest{Path: file, MaxSize: s.max, Done: s.delivered})
}

// delivered receives the result of a scheduled capture.
func (s *shotEnv) delivered(res ShotResult) {
	s.outstanding--
	switch {
	case res.Err != nil:
		if s.err == nil {
			s.err = res.Err
		}
		log.Print(res.Err)
	case res.Path != "":
		log.Printf("game: screenshot saved to %s", res.Path)
	}
}

// update runs at the start of every Update. It reports whether the tick is
// left out, because a capture waits for its frame or, when the game is over,
// for its file, and returns what ends the run of WPIX_SCREENSHOT_QUIT.
func (s *shotEnv) update(e *Engine) (wait bool, err error) {
	wait, err = s.check(e)
	if err != nil && s.auto != nil {
		if err == ebiten.Termination {
			err = nil
		}
		if err = s.auto.result(err); err == nil {
			err = ebiten.Termination
		}
	}
	if err != nil && s.ended != nil {
		code := 1
		if err == ebiten.Termination {
			code = 0
		}
		s.ended(code)
		s.ended = nil
	}
	return wait, err
}

// check is update without the end of the process.
func (s *shotEnv) check(e *Engine) (wait bool, err error) {
	if !s.quit {
		// Without a frame for a while nobody draws (a headless run, a
		// minimized window): the game must not stand still for a picture.
		return s.framing && time.Since(s.framingAt) < maxFraming, nil
	}
	if s.started.IsZero() {
		s.started = time.Now()
	}
	switch {
	case s.script != "" && s.auto == nil:
		return false, errNoScripts
	case !s.pending():
		if s.auto != nil && s.auto.err != nil {
			return false, s.auto.err
		}
		if s.err != nil {
			return false, s.err
		}
		return false, ebiten.Termination
	case s.timeout > 0 && s.auto != nil && !s.auto.over && time.Since(s.started) > s.timeout:
		return false, fmt.Errorf("game: %s did not end the game within %v", s.script, s.timeout)
	case s.timeout > 0 && time.Since(s.started) > s.timeout:
		if s.active() {
			return false, fmt.Errorf("game: screenshot: tick %d did not come within %v", s.at[0], s.timeout)
		}
		return false, fmt.Errorf("game: screenshot: no picture within %v", s.timeout)
	case s.framing || (e.quit || s.auto != nil && s.auto.over) && s.outstanding > 0:
		return true, nil
	case e.quit && s.auto != nil:
		return false, fmt.Errorf("game: the game ended before %s ended it", s.script)
	case e.quit:
		return false, fmt.Errorf("game: screenshot: the game ended before tick %d", s.at[0])
	}
	return false, nil
}

// resolveShotEnv applies the WPIX_SCREENSHOT_* variables (read with
// getenv) to cfg and returns the schedule. A bad value is logged and
// ignored: a development switch must not stop the game.
func resolveShotEnv(cfg ScreenshotConfig, getenv func(string) string) (ScreenshotConfig, shotEnv) {
	cfg, env, errs := parseShotEnv(cfg, getenv)
	for _, err := range errs {
		log.Print(err)
	}
	return cfg, env
}

// parseShotEnv is resolveShotEnv returning the problems instead of logging.
func parseShotEnv(cfg ScreenshotConfig, getenv func(string) string) (ScreenshotConfig, shotEnv, []error) {
	var env shotEnv
	var errs []error
	bad := func(name string, err error) { errs = append(errs, fmt.Errorf("game: %s: %w", name, err)) }
	if v := getenv(shotenv.Key); v != "" && cfg.Key == 0 {
		if k, ok := input.ParseKey(v); ok {
			cfg.Key = k
		} else {
			bad(shotenv.Key, fmt.Errorf("unknown key %q", v))
		}
	}
	if v := getenv(shotenv.Dir); v != "" {
		cfg.Dir = v
	}
	env.file = getenv(shotenv.File)
	if v := getenv(shotenv.At); v != "" {
		at, problems := shotenv.ParseAt(v)
		for _, err := range problems {
			bad(shotenv.At, err)
		}
		slices.Sort(at)
		env.at = slices.Compact(at)
	} else if env.file != "" {
		env.at = []int{1}
	}
	env.several = len(env.at) > 1
	if v := getenv(shotenv.Max); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			bad(shotenv.Max, fmt.Errorf("%q is not a size in pixels", v))
		} else {
			env.max = n
		}
	}
	if v := getenv(shotenv.Timeout); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			bad(shotenv.Timeout, fmt.Errorf("%q is not a duration such as 60s", v))
		} else {
			env.timeout = d
		}
	}
	// Without a picture to wait for, the game would end at its first tick.
	env.script = getenv(shotenv.Script)
	env.quit = getenv(shotenv.Quit) == "1" && len(env.at) > 0 || env.script != ""
	return cfg, env, errs
}

// IsHidden reports whether the environment asks for a game that nobody sees
// (WPIX_HIDDEN=1): [New] then keeps Ebiten's window invisible, plays no sound,
// reads no input device and finishes every asset in the tick that loads it.
// The game still draws, so screenshots work, and it needs a display.
func IsHidden() bool { return os.Getenv(shotenv.Hidden) == "1" }

// hide returns cfg for a hidden run; see [IsHidden].
func (c Config) hide() Config {
	c.NoAudio = true
	c.InlineAssets = true
	c.Startup = nil
	c = c.withoutDevices()
	if c.Window == nil && c.Tool == nil {
		c.Window = hiddenWindow{}
	}
	return c
}

// withoutDevices returns c with an input source that reads no device, unless
// it has one: nobody plays a hidden game, and a script from outside presses
// the controls itself.
func (c Config) withoutDevices() Config {
	if c.Input.Source == nil {
		c.Input.Source = &input.ManualSource{}
	}
	return c
}

// hiddenWindow is Ebiten's window without the calls that would show it, take
// the mouse from the user or stop the game because it has no focus.
type hiddenWindow struct{ ebitenWindow }

func (hiddenWindow) SetFullscreen(bool)          {}
func (hiddenWindow) Maximize()                   {}
func (hiddenWindow) Minimize()                   {}
func (hiddenWindow) Restore()                    {}
func (hiddenWindow) RequestAttention()           {}
func (hiddenWindow) SetCursorMode(CursorMode)    {}
func (hiddenWindow) SetRunnableOnUnfocused(bool) {}

// DevScreenshotKey is the hotkey development builds turn on with
// ScreenshotConfig.Key: F12, or F9 in js/wasm, because a browser keeps F12
// for its developer tools and the game never sees it.
func DevScreenshotKey() input.Key {
	if runtime.GOOS == "js" {
		return input.KeyF9
	}
	return input.KeyF12
}
