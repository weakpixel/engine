// Package shotenv is the contract between the programs that start a game for
// a picture (wpix run --shot, wpix-runtime, wpix-editor) and the engine that
// takes it: the environment variables, and the flags that set them. Variables
// reach a Go game with a main of its own, which a flag would not. It imports
// the standard library only, so wpix does not link Ebiten for it.
package shotenv

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// The environment variables of the engine's screenshots. See
// doc/guide/engine/dev-tools.md#screenshots.
const (
	// Key names the hotkey ("F12"); Config.Screenshots.Key wins.
	Key = "WPIX_SCREENSHOT_KEY"
	// At is a comma-separated list of ticks that each take a picture.
	At = "WPIX_SCREENSHOT_AT"
	// Dir overrides Config.Screenshots.Dir.
	Dir = "WPIX_SCREENSHOT_DIR"
	// File is the file the pictures of At are written to (see [FileAt]).
	File = "WPIX_SCREENSHOT_FILE"
	// Max is the longest side of the pictures of At in pixels.
	Max = "WPIX_SCREENSHOT_MAX"
	// Quit ("1") ends the game once the pictures of At are written.
	Quit = "WPIX_SCREENSHOT_QUIT"
	// Timeout is how long the game may take for them with Quit ("60s").
	Timeout = "WPIX_SCREENSHOT_TIMEOUT"
	// Hidden ("1") runs the game without a visible window, sound and input
	// devices.
	Hidden = "WPIX_HIDDEN"
)

// DefaultTimeout is how long a start with --shot may take.
const DefaultTimeout = 60 * time.Second

// Flags are the flags of a start that takes pictures. The zero value, and
// one without File, is an ordinary start.
type Flags struct {
	File    string        // --shot
	At      string        // --shot-at, "" means tick 1
	Max     int           // --shot-max, 0 means the full size
	Timeout time.Duration // --shot-timeout, 0 means DefaultTimeout
	Show    bool          // --show
}

// flagSet is what the flag package and pflag have in common.
type flagSet interface {
	StringVar(p *string, name, value, usage string)
	IntVar(p *int, name string, value int, usage string)
	BoolVar(p *bool, name string, value bool, usage string)
	DurationVar(p *time.Duration, name string, value time.Duration, usage string)
}

// Register adds the flags to fs.
func (f *Flags) Register(fs flagSet) {
	fs.StringVar(&f.File, "shot", "", "save a picture to this PNG `file` and quit, without showing a window or playing sound")
	fs.StringVar(&f.At, "shot-at", "", "tick of the picture, 1 for the first one after loading (default 1); with several, such as 1,60, each file name gets its tick")
	fs.IntVar(&f.Max, "shot-max", 0, "scale the picture down to at most this many pixels on its longer side")
	fs.DurationVar(&f.Timeout, "shot-timeout", 0, "fail when the pictures take longer than this (default 1m0s)")
	fs.BoolVar(&f.Show, "show", false, "with --shot, show the window while the game runs")
}

// Check returns an error for flags that do not go together or a value out of
// range.
func (f Flags) Check() error {
	if f.File == "" {
		if f != (Flags{}) {
			return errors.New("--shot-at, --shot-max, --shot-timeout and --show need --shot")
		}
		return nil
	}
	if !strings.EqualFold(filepath.Ext(f.File), ".png") {
		return fmt.Errorf("--shot %q is not a .png file", f.File)
	}
	if f.Max < 0 {
		return fmt.Errorf("--shot-max %d is negative", f.Max)
	}
	if f.Timeout < 0 {
		return fmt.Errorf("--shot-timeout %v is negative", f.Timeout)
	}
	if f.At != "" {
		if _, errs := ParseAt(f.At); len(errs) > 0 {
			return fmt.Errorf("--shot-at: %w", errors.Join(errs...))
		}
	}
	return nil
}

// Env returns the variables that make the engine do what f says, as
// "NAME=value"; nil for an ordinary start. A relative File is made absolute,
// because the game may run in another folder.
func (f Flags) Env() ([]string, error) {
	if f.File == "" {
		return nil, nil
	}
	file, err := filepath.Abs(f.File)
	if err != nil {
		return nil, err
	}
	hidden := "1"
	if f.Show {
		hidden = ""
	}
	return []string{
		File + "=" + file, At + "=" + cmp.Or(f.At, "1"), Max + "=" + strconv.Itoa(f.Max), Quit + "=1",
		Timeout + "=" + cmp.Or(f.Timeout, DefaultTimeout).String(), Hidden + "=" + hidden,
	}, nil
}

// Args returns f as command line flags, with an absolute File as in Env; nil
// for an ordinary start.
func (f Flags) Args() []string {
	if f.File == "" {
		return nil
	}
	file, err := filepath.Abs(f.File)
	if err != nil {
		file = f.File
	}
	args := []string{"--shot", file}
	if f.At != "" {
		args = append(args, "--shot-at", f.At)
	}
	if f.Max != 0 {
		args = append(args, "--shot-max", strconv.Itoa(f.Max))
	}
	if f.Timeout != 0 {
		args = append(args, "--shot-timeout", f.Timeout.String())
	}
	if f.Show {
		args = append(args, "--show")
	}
	return args
}

// Apply sets the variables of Env in this process, for the engine it makes
// later.
func (f Flags) Apply() error {
	env, err := f.Env()
	if err != nil {
		return err
	}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

// ParseAt reads a list of ticks such as "1,60". A bad entry is left out and
// reported.
func ParseAt(list string) (ticks []int, errs []error) {
	for s := range strings.SplitSeq(list, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%q is not a tick number (1 or more)", s))
			continue
		}
		ticks = append(ticks, n)
	}
	return ticks, errs
}

// FileAt is the file of the picture of tick when a start takes several:
// hall.png becomes hall-60.png.
func FileAt(file string, tick int) string {
	ext := filepath.Ext(file)
	return strings.TrimSuffix(file, ext) + "-" + strconv.Itoa(tick) + ext
}

// EndWithin ends the process with code after d, when it has not ended by then.
// Call it when the pictures are written and the game loop was told to stop:
// on Linux, closing the connection to the X server sometimes blocks forever
// (seen in XCloseDisplay under Xvfb, called by Ebiten's loop after the last
// tick), and a CI job must not hang on a window nobody sees.
func EndWithin(d time.Duration, code int) {
	time.AfterFunc(d, func() { os.Exit(code) })
}

// CheckDisplay returns an error that names xvfb-run when this is a Linux
// machine without a display: Ebiten draws only where it can open a window,
// also when nobody sees it.
func CheckDisplay() error {
	return checkDisplay(runtime.GOOS, os.Getenv)
}

func checkDisplay(goos string, getenv func(string) string) error {
	if goos != "linux" || getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != "" {
		return nil
	}
	return errors.New("a picture needs a display, and this machine has none: run the command with xvfb-run -a in front (package xvfb)")
}
