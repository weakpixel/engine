package runproject

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/cli"
)

func TestTest(t *testing.T) {
	needShell(t)
	rt := filepath.Join(t.TempDir(), "rt.sh")
	write(t, rt, fakeRuntime(1))
	os.Chmod(rt, 0o755)
	t.Setenv(release.EnvRuntime, rt)
	dir := scriptProject(t, "v0.1.0") // old, but WPIX_RUNTIME replaces it
	var out bytes.Buffer
	err := Test(context.Background(), TestOptions{Options: Options{Dir: dir, Stdout: &out}, Run: "A|B", Verbose: true, JSON: true})
	var exit *cli.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Errorf("err = %v, want exit 1", err)
	}
	if want := "args: --test --run A|B -v --json " + dir; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}
	out.Reset()
	t.Setenv("DISPLAY", ":99")
	Test(context.Background(), TestOptions{Options: Options{Dir: dir, Stdout: &out}, Shots: "/tmp/shots"})
	if want := "args: --test --shots /tmp/shots " + dir; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}
}

func TestTestErrors(t *testing.T) {
	t.Setenv(release.EnvRuntime, "")
	err := Test(context.Background(), TestOptions{Options: Options{Dir: scriptProject(t, lastWithoutTests)}})
	if err == nil || !strings.Contains(err.Error(), "a release after "+lastWithoutTests) {
		t.Errorf("old engine: %v", err)
	}
	err = Test(context.Background(), TestOptions{Options: Options{Dir: scriptProject(t, lastWithoutShots)}, Shots: "shots"})
	if err == nil || !strings.Contains(err.Error(), "a release after "+lastWithoutShots) {
		t.Errorf("old engine with --shots: %v", err)
	}
	goDir := t.TempDir()
	write(t, filepath.Join(goDir, "go.mod"), "module x\n")
	var usage *cli.UsageError
	if err := Test(context.Background(), TestOptions{Options: Options{Dir: goDir}}); !errors.As(err, &usage) || !strings.Contains(err.Error(), "go test") {
		t.Errorf("Go project: %v", err)
	}
}

func TestNewer(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"v0.7.0", "v0.7.0", false}, {"v0.7.1", "v0.7.0", true}, {"v0.10.0", "v0.7.0", true},
		{"v0.6.9", "v0.7.0", false}, {"v1.0.0", "v0.7.0", true}, {"v0.8.0-rc1", "v0.7.0", true}, {"nonsense", "v0.7.0", false},
	} {
		if got := newer(tt.a, tt.b); got != tt.want {
			t.Errorf("newer(%s, %s) = %v", tt.a, tt.b, got)
		}
	}
}
