// Package eject implements `wpix eject`: it turns a script project into a Go
// module that runs the same game.gs. The folder gets a go.mod that requires
// the engine version the project pins, a main.go that loads game.gs through
// package scriptgame and opens the window, and an editor.go for the level
// editor build. game.gs and the assets stay as they are, so the game runs
// as before and can grow Go systems after scriptgame's Setup.
package eject

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

//go:embed template
var templates embed.FS

// goVersion is the go line of the new module: the engine's own.
const goVersion = "1.27"

// replaceVersion is required next to a replace directive.
const replaceVersion = "v0.0.0-00010101000000-000000000000"

// Options are the arguments of `wpix eject`.
type Options struct {
	Dir     string // the project folder; "" is the working folder
	Replace string // engine checkout for a replace directive, or ""
	NoTidy  bool   // only write the files, skip go mod tidy
}

type data struct {
	Module, Title, Assets, Version, GoVersion, Replace string
}

// Run writes go.mod, main.go and editor.go into the project and runs go mod
// tidy. A folder with a go.mod, or with a main.go or editor.go, is refused
// before anything is written.
func Run(o Options, stdout, stderr io.Writer) error {
	p, err := runproject.Find(o.Dir)
	if err != nil {
		return err
	}
	if !p.IsScript {
		return cli.Usagef("%s has a go.mod already: nothing to eject", p.Dir)
	}
	d := data{Module: moduleName(p.Dir), Title: filepath.Base(p.Dir), Version: p.Engine(), GoVersion: goVersion}
	rel, err := filepath.Rel(p.Dir, p.AssetsDir())
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("the asset root %s is outside the project folder", p.AssetsDir())
	}
	d.Assets = filepath.ToSlash(rel)
	if o.Replace != "" {
		if d.Replace, err = filepath.Abs(o.Replace); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(d.Replace, "go.mod")); err != nil {
			return fmt.Errorf("--replace %s: no go.mod there", o.Replace)
		}
		if d.Version == "" {
			d.Version = replaceVersion
		}
	}
	if d.Version == "" {
		return errors.New(`.weakpixel.json has no "engine" key, so there is no engine version to require: add one such as "engine": "v0.1.0", or use --replace with an engine checkout`)
	}
	files := map[string]string{"go.mod": "go.mod.tmpl", "main.go": "main.go.tmpl", "editor.go": "editor.go.tmpl"}
	rendered := map[string][]byte{}
	var exist []string
	for out, name := range files {
		if _, err := os.Lstat(filepath.Join(p.Dir, out)); err == nil {
			exist = append(exist, out)
		}
		src, err := templates.ReadFile("template/" + name)
		if err != nil {
			return err
		}
		t, err := template.New(name).Option("missingkey=error").Parse(string(src))
		if err != nil {
			return err
		}
		var b bytes.Buffer
		if err := t.Execute(&b, d); err != nil {
			return err
		}
		rendered[out] = b.Bytes()
	}
	if len(exist) > 0 {
		return fmt.Errorf("%s: these files exist, nothing was written: %s", p.Dir, strings.Join(exist, ", "))
	}
	for out, content := range rendered {
		if err := os.WriteFile(filepath.Join(p.Dir, out), content, 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "ejected %s: go.mod, main.go, editor.go\n", p.Dir)
	if o.NoTidy {
		return nil
	}
	fmt.Fprintln(stdout, "$ go mod tidy")
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = p.Dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go mod tidy: %v\n%s", err, out)
	}
	fmt.Fprintln(stdout, "\nnext:\n  go run .")
	return nil
}

// nameRE matches the characters a module path element may not hold.
var nameRE = regexp.MustCompile(`[^A-Za-z0-9._~+-]+`)

// moduleName is the module path of the ejected project: the folder's name
// with characters a module path does not allow replaced by "-".
func moduleName(dir string) string {
	name := strings.Trim(nameRE.ReplaceAllString(filepath.Base(dir), "-"), "-.")
	if name == "" {
		return "game"
	}
	return name
}
