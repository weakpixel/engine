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
	Timeout = "WPIX_TIMEOUT"
	// Script is the script from outside that runs with the game and ends it
	// (package script, auto.go); its pictures go to Dir.
	Script = "WPIX_SCRIPT"
	// Hidden ("1") runs the game without a visible window, sound and input
	// devices.
	Hidden = "WPIX_HIDDEN"
)

// DefaultTimeout is how long a start with --shot may take.
const DefaultTimeout = 60 * time.Second

// DefaultShots is the folder for the pictures of a script.
const DefaultShots = "build/shots"

// Flags are the flags of a start that takes pictures, with a file for one
// picture or with a script. Without both it is an ordinary start.
type Flags struct {
	File    string        // --shot
	Script  string        // --script
	Shots   string        // --shots, "" means DefaultShots
	At      string        // --shot-at, "" means tick 1
	Max     int           // --shot-max, 0 means the full size
	Timeout time.Duration // --timeout, 0 means DefaultTimeout
	Show    bool          // --show
}

// flagSet is what the flag package and pflag have in common.
type flagSet interface {
	StringVar(p *string, name, value, usage string)
	IntVar(p *int, name string, value int, usage string)
	BoolVar(p *bool, name string, value bool, usage string)
	DurationVar(p *time.Duration, name string, value time.Duration, usage string)
}

// Active reports whether f asks for more than an ordinary start.
func (f Flags) Active() bool { return f.File != "" || f.Script != "" }

// RegisterScript adds the flags of [Flags.Register] and those of a script.
func (f *Flags) RegisterScript(fs flagSet) {
	f.Register(fs)
	fs.StringVar(&f.Script, "script", "", "run this goscript `file` with the game, which takes pictures and ends the game (auto.Shot, auto.Exit)")
	fs.StringVar(&f.Shots, "shots", "", "`folder` for the pictures of --script (default "+DefaultShots+")")
}

// Register adds the flags of a single picture to fs.
func (f *Flags) Register(fs flagSet) {
	fs.StringVar(&f.File, "shot", "", "save a picture to this PNG `file` and quit, without showing a window or playing sound")
	fs.StringVar(&f.At, "shot-at", "", "tick of the picture, 1 for the first one after loading (default 1); with several, such as 1,60, each file name gets its tick")
	fs.IntVar(&f.Max, "shot-max", 0, "scale the picture down to at most this many pixels on its longer side")
	fs.DurationVar(&f.Timeout, "timeout", 0, "fail when it takes longer than this (default 1m0s)")
	fs.BoolVar(&f.Show, "show", false, "show the window while it runs")
}

// Check returns an error for flags that do not go together or a value out of
// range.
func (f Flags) Check() error {
	switch {
	case !f.Active():
		if f != (Flags{}) {
			return errors.New("--shot-at, --shot-max, --timeout and --show need --shot")
		}
		return nil
	case f.File != "" && f.Script != "":
		return errors.New("--shot does not work with --script: the script takes the pictures with auto.Shot")
	case f.Script != "" && f.At != "":
		return errors.New("--shot-at does not work with --script")
	case f.Shots != "" && f.Script == "":
		return errors.New("--shots needs --script")
	case f.Script != "" && !strings.EqualFold(filepath.Ext(f.Script), ".gs"):
		return fmt.Errorf("--script %q is not a .gs file", f.Script)
	case f.File != "" && !strings.EqualFold(filepath.Ext(f.File), ".png"):
		return fmt.Errorf("--shot %q is not a .png file", f.File)
	}
	if f.Max < 0 {
		return fmt.Errorf("--shot-max %d is negative", f.Max)
	}
	if f.Timeout < 0 {
		return fmt.Errorf("--timeout %v is negative", f.Timeout)
	}
	if f.At != "" {
		if _, errs := ParseAt(f.At); len(errs) > 0 {
			return fmt.Errorf("--shot-at: %w", errors.Join(errs...))
		}
	}
	return nil
}

// Env returns the variables that make the engine do what f says, as
// "NAME=value"; nil for an ordinary start. Relative paths are made absolute,
// because the game may run in another folder.
func (f Flags) Env() ([]string, error) {
	if !f.Active() {
		return nil, nil
	}
	f, err := f.absolute()
	if err != nil {
		return nil, err
	}
	hidden, timeout := "1", cmp.Or(f.Timeout, DefaultTimeout)
	if f.Show {
		hidden = ""
		if f.Script != "" {
			timeout = f.Timeout // somebody watches
		}
	}
	env := []string{File + "=" + f.File, At + "=" + cmp.Or(f.At, "1")}
	if f.Script != "" {
		env = []string{Script + "=" + f.Script, Dir + "=" + f.Shots}
	}
	return append(env, Max+"="+strconv.Itoa(f.Max), Quit+"=1", Timeout+"="+timeout.String(), Hidden+"="+hidden), nil
}

// absolute returns f with absolute paths and the folder for the pictures of a
// script.
func (f Flags) absolute() (Flags, error) {
	if f.Script != "" {
		f.Shots = cmp.Or(f.Shots, DefaultShots)
	}
	for _, p := range []*string{&f.File, &f.Script, &f.Shots} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return f, err
		}
		*p = abs
	}
	return f, nil
}

// Args returns f as command line flags, with absolute paths as in Env; nil
// for an ordinary start.
func (f Flags) Args() []string {
	if !f.Active() {
		return nil
	}
	if abs, err := f.absolute(); err == nil {
		f = abs
	}
	var args []string
	for _, v := range []struct{ name, value string }{
		{"--shot", f.File}, {"--script", f.Script}, {"--shots", f.Shots}, {"--shot-at", f.At},
	} {
		if v.value != "" {
			args = append(args, v.name, v.value)
		}
	}
	if f.Max != 0 {
		args = append(args, "--shot-max", strconv.Itoa(f.Max))
	}
	if f.Timeout != 0 {
		args = append(args, "--timeout", f.Timeout.String())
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
