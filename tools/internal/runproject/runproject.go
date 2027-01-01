// Package runproject implements `wpix run`: it runs the game project in a
// folder. A script project (a game.gs and no go.mod) runs on the wpix-runtime
// of the engine version its .weakpixel.json pins, downloaded once from the
// release; a Go project runs with `go run .`. With Web the script project is
// served to a browser with hot reload instead.
package runproject

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/support/project"
	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/devserver"
)

// Options are the arguments of `wpix run`.
type Options struct {
	Dir  string // the project folder; "" is the working folder
	Web  bool   // serve the game to a browser (script projects only)
	Addr string // address of the web server

	// World, Room and Spawn open a script project in a chosen room instead
	// of its own first one; "" for World leaves the choice to the game.
	World, Room, Spawn string

	// Shot takes pictures of the game and ends it; the zero value runs it.
	Shot shotenv.Flags

	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Project is a game folder as the tools see it.
type Project struct {
	Dir      string
	Settings *project.Settings // nil without a .weakpixel.json
	IsScript bool              // a game.gs and no go.mod
}

// Find recognizes the project in dir. A folder with a go.mod is a Go
// project, even with a game.gs (the Go program loads it); one with only a
// game.gs is a script project; any other folder is a usage error.
func Find(dir string) (Project, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	p := Project{Dir: abs}
	if !exists(filepath.Join(abs, "go.mod")) {
		if !exists(filepath.Join(abs, project.ScriptGameFile)) {
			return Project{}, cli.Usagef("%s has no %s and no go.mod: not a game project (wpix new makes one)", abs, project.ScriptGameFile)
		}
		p.IsScript = true
	}
	p.Settings, _, err = project.Load(abs)
	return p, err
}

// AssetsDir is the asset folder of a script project: assets.root of the
// project file, else assets/.
func (p Project) AssetsDir() string {
	if p.Settings != nil && p.Settings.AssetsRoot != "" {
		return p.Settings.AssetsRoot
	}
	return filepath.Join(p.Dir, "assets")
}

// Engine is the engine release a script project pins: "" when the project
// file has no engine key.
func (p Project) Engine() string {
	if p.Settings == nil {
		return ""
	}
	return p.Settings.Engine
}

// GameFile is the path of game.gs.
func (p Project) GameFile() string { return filepath.Join(p.Dir, project.ScriptGameFile) }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Run runs the project until the game ends or ctx is done. The exit code of
// the game (the runtime, or go run) is passed on as a [cli.ExitError].
func Run(ctx context.Context, o Options) error {
	p, err := Find(o.Dir)
	if err != nil {
		return err
	}
	start, err := o.startArgs()
	if err != nil {
		return err
	}
	if err := o.Shot.Check(); err != nil {
		return cli.Usagef("%v", err)
	}
	switch {
	case o.Shot.Active() && o.Web:
		return cli.Usagef("--shot and --script do not work with --web: a browser tool such as Playwright takes pictures of a page")
	case start != nil && !p.IsScript:
		return cli.Usagef("--world needs a script project: %s has a go.mod, and its own main opens the first room", p.Dir)
	case start != nil && o.Web:
		return cli.Usagef("--world does not work with --web: run the game in a window")
	case o.Web && !p.IsScript:
		return cli.Usagef("--web needs a script project: %s has a go.mod (a Go game builds its own web version, see doc/guide/engine/web.md)", p.Dir)
	case o.Web:
		return runWeb(ctx, p, o)
	}
	var env []string
	if o.Shot.Active() {
		if env, err = o.shotEnv(p); err != nil {
			return err
		}
	}
	if !p.IsScript {
		return passThrough(ctx, o, p.Dir, env, "go", "run", ".")
	}
	rt, err := RuntimePath(p)
	if err != nil {
		return err
	}
	args := append(start, o.Shot.Args()...)
	return passThrough(ctx, o, p.Dir, nil, rt, append(args, p.Dir)...)
}

// startArgs returns the runtime's arguments for the chosen room, nil for
// none. The runtime checks the names.
func (o Options) startArgs() ([]string, error) {
	if o.World == "" {
		if o.Room != "" || o.Spawn != "" {
			return nil, cli.Usagef("--room and --spawn need --world")
		}
		return nil, nil
	}
	args := []string{"--world", o.World}
	if o.Room != "" {
		args = append(args, "--room", o.Room)
	}
	if o.Spawn != "" {
		args = append(args, "--spawn", o.Spawn)
	}
	return args, nil
}

// RuntimePath returns the wpix-runtime binary for p: the file WPIX_RUNTIME
// names, else the verified download of the pinned engine release.
func RuntimePath(p Project) (string, error) {
	if rt := os.Getenv(release.EnvRuntime); rt != "" {
		if _, err := os.Stat(rt); err != nil {
			return "", fmt.Errorf("%s: %w", release.EnvRuntime, err)
		}
		return filepath.Abs(rt)
	}
	v := p.Engine()
	if v == "" {
		return "", errors.New(`.weakpixel.json has no "engine" key, so there is no release to download: add one such as "engine": "v0.1.0", or set ` + release.EnvRuntime + ` to a wpix-runtime binary`)
	}
	return release.Ensure(v, release.RuntimeAsset())
}

// EditorPath returns the program of the native editor prog for the script
// project p: built from the engine checkout that WPIX_ENGINE_DIR names, else
// the verified download of the pinned engine release.
func EditorPath(ctx context.Context, p Project, prog release.EditorProgram) (string, error) {
	if dir := os.Getenv(release.EnvEngineDir); dir != "" {
		return prog.FromSource(ctx, dir)
	}
	v := p.Engine()
	if v == "" {
		return "", errors.New(`.weakpixel.json has no "engine" key, so there is no release to download the editor from: add one such as "engine": "v0.1.0", or set ` + release.EnvEngineDir + ` to an engine checkout`)
	}
	path, err := prog.Ensure(v)
	if errors.Is(err, release.ErrNoAsset) {
		return "", fmt.Errorf(`%w: set "engine" in .weakpixel.json to a newer release`, err)
	}
	return path, err
}

// passThrough runs a program with the caller's standard streams in dir, with
// env added to the environment, and
// returns its exit code as a [cli.ExitError].
func passThrough(ctx context.Context, o Options, dir string, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = o.Stdin, o.Stdout, o.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit):
		if ctx.Err() != nil { // Ctrl-C: the program was stopped, not broken
			return nil
		}
		return &cli.ExitError{Code: exit.ExitCode()}
	}
	return fmt.Errorf("%s: %w", name, err)
}

// runWeb serves the web build of the pinned release with the project's
// game.gs and assets, and pushes their changes to the open page.
func runWeb(ctx context.Context, p Project, o Options) error {
	v := p.Engine()
	if v == "" {
		return errors.New(`--web needs the "engine" key of .weakpixel.json to find the web build, for example "engine": "v0.1.0"`)
	}
	web, err := release.EnsureWeb(v)
	if err != nil {
		return err
	}
	return devserver.Run(ctx, devserver.Options{
		Dir: web, Addr: o.Addr, Assets: p.AssetsDir(), Game: p.GameFile(), Query: "?dev",
	}, o.Stdout)
}
