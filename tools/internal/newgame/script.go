package newgame

import (
	"fmt"
	"io"
	"os/exec"
)

// finishScript runs the one post-step of a script project, git init, and
// prints what to do next. It needs no Go.
func finishScript(o Options, stdout, stderr io.Writer) error {
	fmt.Fprintf(stdout, "created %s\n", o.Dir)
	if o.version == "" {
		fmt.Fprintln(stderr, "wpix new: this wpix was built from a checkout and has no release version: .weakpixel.json has no \"engine\" key, so wpix run needs WPIX_RUNTIME")
	}
	if !o.NoGit {
		if _, err := exec.LookPath("git"); err != nil {
			fmt.Fprintln(stderr, "wpix new: git not found, skipped git init")
		} else {
			fmt.Fprintln(stdout, "$ git init -q")
			cmd := exec.Command("git", "init", "-q")
			cmd.Dir = o.Dir
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("git init: %v\n%s", err, out)
			}
		}
	}
	fmt.Fprintf(stdout, "\nnext:\n  cd %s\n  wpix run\n", o.Dir)
	return nil
}
