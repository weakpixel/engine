package runproject

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/support/release"
)

func TestRunShot(t *testing.T) {
	needShell(t)
	t.Setenv("DISPLAY", ":99")
	rt := filepath.Join(t.TempDir(), "rt.sh")
	write(t, rt, fakeRuntime(0))
	os.Chmod(rt, 0o755)
	t.Setenv(release.EnvRuntime, rt)
	dir := scriptProject(t, "v0.1.0") // old, but WPIX_RUNTIME replaces it
	var out bytes.Buffer
	shot := shotenv.Flags{File: "/tmp/a.png", At: "1,60", Max: 800}
	err := Run(context.Background(), Options{Dir: dir, World: "a.world.json", Stdout: &out, Shot: shot})
	if err != nil {
		t.Fatal(err)
	}
	if want := "args: --world a.world.json --shot /tmp/a.png --shot-at 1,60 --shot-max 800 " + dir; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}
}

func TestRunShotErrors(t *testing.T) {
	t.Setenv(release.EnvRuntime, "")
	t.Setenv("DISPLAY", ":99")
	oldGo := t.TempDir()
	write(t, filepath.Join(oldGo, "go.mod"), "module x\n\nrequire (\n\tgithub.com/weakpixel/engine "+lastWithoutShots+"\n)\n")
	script := scriptProject(t, lastWithoutShots)
	shot := shotenv.Flags{File: "a.png"}
	for _, tt := range []struct {
		name string
		o    Options
		want string
	}{
		{"old script game", Options{Dir: script, Shot: shot}, "a release after " + lastWithoutShots},
		{"old Go game", Options{Dir: oldGo, Shot: shot}, "in go.mod to a release after " + lastWithoutShots},
		{"web", Options{Dir: script, Web: true, Shot: shot}, "--shot does not work with --web"},
		{"bad flag", Options{Dir: script, Shot: shotenv.Flags{File: "a.gif"}}, "not a .png file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := Run(context.Background(), tt.o); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestGoEngine(t *testing.T) {
	for mod, want := range map[string]string{
		"require github.com/weakpixel/engine v0.8.0\n":                                                   "v0.8.0",
		"require (\n\tgithub.com/weakpixel/ecs v0.3.0\n\tgithub.com/weakpixel/engine v0.8.0 // x\n)\n":   "v0.8.0",
		"require github.com/weakpixel/engine v0.1.0\nreplace github.com/weakpixel/engine => ../engine\n": "",
		"require github.com/weakpixel/ecs v0.3.0\n":                                                      "",
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "go.mod"), mod)
		if got := goEngine(dir); got != want {
			t.Errorf("goEngine of %q = %q, want %q", mod, got, want)
		}
	}
}
