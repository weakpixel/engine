package runproject

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/cli"
)

// lastWithoutTests is the last engine release whose wpix-runtime cannot run
// tests.
const lastWithoutTests = "v0.7.0"

// TestOptions are the arguments of `wpix test`.
type TestOptions struct {
	Options        // Dir and the streams
	Run     string // a regular expression for the names of the tests to run
	Verbose bool
	Shots   string // the folder for the pictures of t.Shot, "" for none
	JSON    bool   // the output of package support/testreport
}

// Test runs the tests of a script project on the runtime that the project
// pins. The exit code of the runtime is passed on as a [cli.ExitError]: 1 when
// a test failed or none ran.
func Test(ctx context.Context, o TestOptions) error {
	p, err := Find(o.Dir)
	if err != nil {
		return err
	}
	if !p.IsScript {
		return cli.Usagef("wpix test needs a script project: %s has a go.mod, so run go test there (a game.gs with *_test.gs files is tested from Go with scripttest.Run)", p.Dir)
	}
	if v := p.Engine(); os.Getenv(release.EnvRuntime) == "" && v != "" && !newer(v, lastWithoutTests) {
		return fmt.Errorf(`the project runs on engine %s, which has no tests in goscript: set "engine" in .weakpixel.json to a release after %s`, v, lastWithoutTests)
	}
	args := []string{"--test"}
	if o.Shots != "" {
		if err := checkShots(p); err != nil {
			return err
		}
		dir, err := filepath.Abs(o.Shots)
		if err != nil {
			return err
		}
		args = append(args, "--shots", dir)
	}
	rt, err := RuntimePath(p)
	if err != nil {
		return err
	}
	if o.Run != "" {
		args = append(args, "--run", o.Run)
	}
	if o.Verbose {
		args = append(args, "-v")
	}
	if o.JSON {
		args = append(args, "--json")
	}
	return passThrough(ctx, o.Options, p.Dir, nil, rt, append(args, p.Dir)...)
}

// newer reports whether release version a comes after b. A pre-release counts
// as its release.
func newer(a, b string) bool {
	x, y := numbers(a), numbers(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// numbers returns the three numbers of "v1.2.3" or "v1.2.3-rc1".
func numbers(version string) (n [3]int) {
	version, _, _ = strings.Cut(version, "-")
	fmt.Sscanf(version, "v%d.%d.%d", &n[0], &n[1], &n[2])
	return n
}
