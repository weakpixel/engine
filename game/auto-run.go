package game

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/internal/shotenv"
)

// AutoRun is the control over a game that a program started with a script
// from outside (wpix run --script): that script decides when to take pictures
// and when the game ends. Package script runs it; a game does not need this
// type. Like the Engine it is single-goroutine.
type AutoRun struct {
	e    *Engine
	file string
	// began is set by the end of the first tick after the initial load.
	began bool
	// over is set by End, with the error the run ends with.
	over bool
	err  error
	// onEnd runs once, when the pictures are written.
	onEnd func() error
	shots map[string]bool // the names saved so far
}

// AutoRun returns the control over the run when the environment names a script
// from outside (WPIX_SCRIPT), and nil for an ordinary start. Whoever calls it
// takes over: the game then runs until [AutoRun.End]. When nobody did before
// the first Update, that Update returns an error, because the game has no
// scripts.
func (e *Engine) AutoRun() *AutoRun {
	s := &e.shots.env
	if s.script != "" && s.auto == nil {
		s.auto = &AutoRun{e: e, file: s.script, shots: map[string]bool{}}
	}
	return s.auto
}

// File is the path of the script.
func (a *AutoRun) File() string { return a.file }

// Ready reports whether the initial load is over and its rooms are there: a
// tick has run with them.
func (a *AutoRun) Ready() bool { return a.began }

// Input returns the source that the controls of the run are set on, or nil
// when the game has an input source of its own.
func (a *AutoRun) Input() *input.ManualSource {
	src, _ := a.e.cfg.Input.Source.(*input.ManualSource)
	return src
}

// Shot saves the frame of the running tick as <name>.png in the folder of the
// run's pictures, replacing a file from an earlier run. The game stands still
// until the frame is drawn. A name that this run saved before is ignored.
func (a *AutoRun) Shot(name string) error {
	if a.over {
		return errors.New("the game is ending")
	}
	if err := checkShotName(name); err != nil {
		return err
	}
	if a.shots[name] {
		return nil
	}
	a.shots[name] = true
	s := &a.e.shots.env
	s.request(a.e, filepath.Join(a.e.cfg.Screenshots.Dir, name+".png"))
	return nil
}

// checkShotName accepts what is a file name on every system.
func checkShotName(name string) error {
	if strings.Trim(name, ". ") != name || name == "" || strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }) {
		return fmt.Errorf("%q is not a file name: use letters, digits, - and _", name)
	}
	return nil
}

// End ends the game after the running tick, once the pictures are written.
// Update then returns ebiten.Termination, or err when it is not nil. The
// first error of several calls counts.
func (a *AutoRun) End(err error) {
	a.over = true
	if a.err == nil {
		a.err = err
	}
}

// OnEnd makes the run call fn once at its end, whatever the reason is, when
// the pictures are written and before the game closes. An error of fn is the
// run's when it has none.
func (a *AutoRun) OnEnd(fn func() error) { a.onEnd = fn }

// result runs the OnEnd function and returns what the run ends with.
func (a *AutoRun) result(err error) error {
	if fn := a.onEnd; fn != nil {
		a.onEnd = nil
		err = errors.Join(err, fn())
	}
	return err
}

// errNoScripts is the end of a run with WPIX_SCRIPT of a game that nobody
// asked for its AutoRun.
var errNoScripts = fmt.Errorf("game: %s: this game runs no scripts: it does not call script.Install", shotenv.Script)
