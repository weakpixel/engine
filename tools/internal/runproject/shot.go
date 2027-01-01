package runproject

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/support/release"
)

// lastWithoutShots is the last engine release that does not know --shot and
// its variables. A game on it would open a window and run on.
const lastWithoutShots = "v0.7.2"

// shotEnv checks that p can take the pictures of o.Shot and returns the
// variables that ask a Go game for them.
func (o Options) shotEnv(p Project) ([]string, error) {
	if err := checkShots(p); err != nil {
		return nil, err
	}
	return o.Shot.Env()
}

// checkShots returns an error when the engine of p or this machine cannot take
// pictures.
func checkShots(p Project) error {
	v, from := p.Engine(), `"engine" in .weakpixel.json`
	if !p.IsScript {
		v, from = goEngine(p.Dir), "github.com/weakpixel/engine in go.mod"
	} else if os.Getenv(release.EnvRuntime) != "" {
		v = ""
	}
	if v != "" && !newer(v, lastWithoutShots) {
		return fmt.Errorf("the project runs on engine %s, which takes no pictures from the command line: set %s to a release after %s", v, from, lastWithoutShots)
	}
	return shotenv.CheckDisplay()
}

var (
	engineRequire = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/weakpixel/engine\s+(v\S+)`)
	engineReplace = regexp.MustCompile(`(?m)^\s*(?:replace\s+)?github\.com/weakpixel/engine\s.*=>`)
)

// goEngine is the engine version that the go.mod in dir requires, "" when it
// names none or replaces it, such as with a checkout.
func goEngine(dir string) string {
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || engineReplace.Match(mod) {
		return ""
	}
	if m := engineRequire.FindSubmatch(mod); m != nil {
		return string(m[1])
	}
	return ""
}
