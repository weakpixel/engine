package eject

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/newgame"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func scriptProject(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "my game")
	if err := newgame.Run(newgame.Options{Dir: dir, NoGit: true}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestEjectBuilds turns the scaffold into a Go module against this checkout
// and builds it, with and without the editor tag and for the browser. The
// game still has its game.gs and assets, and the module is named after the
// folder.
func TestEjectBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping module builds in -short mode")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not found on PATH")
	}
	dir := scriptProject(t)
	var out bytes.Buffer
	if err := Run(Options{Dir: dir, Replace: repoRoot(t)}, &out, io.Discard); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	mod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if !strings.HasPrefix(string(mod), "module my-game\n") {
		t.Errorf("go.mod:\n%s", mod)
	}
	for _, name := range []string{"game.gs", "assets/start/start.level.json", "main.go", "editor.go", "go.sum"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	for _, c := range []struct {
		env  []string
		args []string
	}{
		{nil, []string{"vet", "./..."}},
		{nil, []string{"build", "-o", filepath.Join(t.TempDir(), "game"), "."}},
		{nil, []string{"vet", "-tags", "editor", "./..."}},
		{[]string{"GOOS=js", "GOARCH=wasm"}, []string{"build", "-o", filepath.Join(t.TempDir(), "game.wasm"), "."}},
	} {
		cmd := exec.Command(goBin, c.args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), c.env...)
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v go %v: %v\n%s", c.env, c.args, err, o)
		}
	}
}

func TestEjectRefusals(t *testing.T) {
	dir := scriptProject(t)
	var usage *cli.UsageError

	// No engine key, no replace: nothing to require.
	if err := Run(Options{Dir: dir, NoTidy: true}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), `no "engine" key`) {
		t.Errorf("no engine: %v", err)
	}
	// An existing main.go is never overwritten, and nothing else is written.
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644)
	err := Run(Options{Dir: dir, Replace: repoRoot(t), NoTidy: true}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "main.go") {
		t.Errorf("existing main.go: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		t.Error("a refused eject wrote go.mod")
	}
	os.Remove(filepath.Join(dir, "main.go"))

	if err := Run(Options{Dir: dir, Replace: repoRoot(t), NoTidy: true}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	// A second eject sees a Go project.
	if err := Run(Options{Dir: dir, Replace: repoRoot(t), NoTidy: true}, io.Discard, io.Discard); !errors.As(err, &usage) {
		t.Errorf("second eject: %v", err)
	}
}
