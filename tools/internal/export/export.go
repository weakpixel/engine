// Package export implements `wpix export`: it writes the folder that ships a
// script game. A native target holds the wpix-runtime of that platform
// renamed to the project's name, the game's files (game.gs and game.json) and
// the packed asset library next to it; the web target holds the web build of
// wpix-runtime, the game's files and the packed library, ready for any static file server.
//
// The packs sit next to the program and not inside it, which keeps the
// program a plain file that code signing and macOS bundles can wrap later.
package export

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/assets"
	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

// WebTarget is the target of the static site.
const WebTarget = "web"

// NativeTargets are the platforms with a wpix-runtime in a release,
// "<os>_<arch>".
var NativeTargets = []string{
	"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64", "windows_amd64", "windows_arm64",
}

// Options are the arguments of `wpix export`.
type Options struct {
	Dir    string // the project folder; "" is the working folder
	Target string // a native target or [WebTarget]
	Out    string // output folder; "" is build/export/<target> below the project
}

// Run writes the export folder and prints what it wrote. A bad target or a
// project that is not a script project is a usage error. Without Out the
// default folder is replaced; an explicit Out must not exist or be empty.
func Run(o Options, stdout io.Writer) error {
	if o.Target != WebTarget && !slices.Contains(NativeTargets, o.Target) {
		return cli.Usagef("unknown target %q: want web or one of %s", o.Target, strings.Join(NativeTargets, ", "))
	}
	p, err := runproject.Find(o.Dir)
	if err != nil {
		return err
	}
	if !p.IsScript {
		return cli.Usagef("%s has a go.mod: export is for script projects; a Go game builds its own program (go build, web/build.sh)", p.Dir)
	}
	out, err := outputDir(p, o)
	if err != nil {
		return err
	}
	// Everything that can fail on the network or in the assets runs before
	// the folder exists, so a failed export leaves nothing half-written.
	var runtimeFile, webDir string
	if o.Target == WebTarget {
		if p.Engine() == "" {
			return errors.New(`the "engine" key of .weakpixel.json is missing: the web build comes from that release, for example "engine": "v0.1.0"`)
		}
		if webDir, err = release.EnsureWeb(p.Engine()); err != nil {
			return err
		}
	} else if runtimeFile, err = nativeRuntime(p, o.Target); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := assets.Pack(assets.PackOptions{Root: p.AssetsDir(), Out: filepath.Join(out, "assets")}, io.Discard); err != nil {
		return fmt.Errorf("pack the assets: %w", err)
	}
	if err := copyGame(p, o.Target, out); err != nil {
		return err
	}
	if o.Target == WebTarget {
		err = copyWeb(webDir, out)
	} else {
		err = copyFile(runtimeFile, filepath.Join(out, programName(p, o.Target)), 0o755)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "exported %s to %s\n", o.Target, out)
	return nil
}

// outputDir resolves the output folder. The default one is owned by export
// and is emptied; an explicit one must be new or empty.
func outputDir(p runproject.Project, o Options) (string, error) {
	if o.Out == "" {
		out := filepath.Join(p.Dir, "build", "export", o.Target)
		return out, os.RemoveAll(out)
	}
	out, err := filepath.Abs(o.Out)
	if err != nil {
		return "", err
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return "", fmt.Errorf("%s is not empty: export never overwrites files (use another -o, or none for build/export/%s)", out, o.Target)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return out, nil
}

// nativeRuntime returns the wpix-runtime to ship for target: the file
// WPIX_RUNTIME names, else the release's.
func nativeRuntime(p runproject.Project, target string) (string, error) {
	if os.Getenv(release.EnvRuntime) != "" {
		return runproject.RuntimePath(p)
	}
	if p.Engine() == "" {
		return "", errors.New(`the "engine" key of .weakpixel.json is missing: the runtime comes from that release, for example "engine": "v0.1.0" (or set ` + release.EnvRuntime + ` to a wpix-runtime binary)`)
	}
	return release.Ensure(p.Engine(), release.RuntimeAssetFor(target))
}

// nameRE matches the characters that are kept in a program name.
var nameRE = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// programName is the file name of the exported program: the project folder's
// name, with .exe for windows.
func programName(p runproject.Project, target string) string {
	name := strings.Trim(nameRE.ReplaceAllString(filepath.Base(p.Dir), "-"), "-.")
	if name == "" {
		name = "game"
	}
	if strings.HasPrefix(target, "windows_") {
		name += ".exe"
	}
	return name
}

// copyGame copies game.gs and, when the project has one, game.json into out.
// A site always gets a game.json: some web hosts answer a missing file with
// another status than 404 or with a page, which would look like a broken
// file.
func copyGame(p runproject.Project, target, out string) error {
	if err := copyFile(p.GameFile(), filepath.Join(out, filepath.Base(p.GameFile())), 0o644); err != nil {
		return err
	}
	config := filepath.Join(out, gameconfig.FileName)
	err := copyFile(filepath.Join(p.Dir, gameconfig.FileName), config, 0o644)
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if target != WebTarget {
		return nil
	}
	return os.WriteFile(config, []byte("{}\n"), 0o644)
}

// copyWeb copies the web build into out.
func copyWeb(webDir, out string) error {
	for _, name := range release.WebFiles {
		if err := copyFile(filepath.Join(webDir, name), filepath.Join(out, name), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// copyFile copies src to dst with mode.
func copyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode)
}
