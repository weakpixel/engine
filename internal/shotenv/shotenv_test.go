package shotenv

import (
	"flag"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFlags(t *testing.T) {
	abs, err := filepath.Abs("out/a.png")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args string
		env  []string
		err  string
	}{
		{"", nil, ""},
		{"--shot out/a.png", []string{File + "=" + abs, At + "=1", Max + "=0", Quit + "=1", Timeout + "=1m0s", Hidden + "=1"}, ""},
		{"--shot out/a.png --shot-at 1,60 --shot-max 800 --shot-timeout 5s --show",
			[]string{File + "=" + abs, At + "=1,60", Max + "=800", Quit + "=1", Timeout + "=5s", Hidden + "="}, ""},
		{"--shot a.jpg", nil, `"a.jpg" is not a .png file`},
		{"--shot a.png --shot-at 0,x", nil, `"0" is not a tick number`},
		{"--shot a.png --shot-max -1", nil, "--shot-max -1 is negative"},
		{"--shot a.png --shot-timeout -1s", nil, "--shot-timeout -1s is negative"},
		{"--shot-at 3", nil, "need --shot"},
		{"--show", nil, "need --shot"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			var f Flags
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			f.Register(fs)
			if err := fs.Parse(strings.Fields(tt.args)); err != nil {
				t.Fatal(err)
			}
			err := f.Check()
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("Check() = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			env, err := f.Env()
			if err != nil || !slices.Equal(env, tt.env) {
				t.Errorf("Env() = %q, %v, want %q", env, err, tt.env)
			}
			var again Flags
			fs = flag.NewFlagSet("", flag.ContinueOnError)
			again.Register(fs)
			if err := fs.Parse(f.Args()); err != nil {
				t.Fatal(err)
			}
			if f.File != "" {
				f.File = abs
			}
			if again != f {
				t.Errorf("Args() = %q, which reads as %+v, want %+v", f.Args(), again, f)
			}
		})
	}
}

func TestFileAt(t *testing.T) {
	if got := FileAt("a.b/hall.png", 60); got != "a.b/hall-60.png" {
		t.Error(got)
	}
}

func TestCheckDisplay(t *testing.T) {
	for _, tt := range []struct {
		goos, name string
		ok         bool
	}{{"linux", "", false}, {"linux", "DISPLAY", true}, {"linux", "WAYLAND_DISPLAY", true}, {"darwin", "", true}, {"windows", "", true}} {
		err := checkDisplay(tt.goos, func(s string) string {
			if s == tt.name {
				return ":1"
			}
			return ""
		})
		if (err == nil) != tt.ok || err != nil && !strings.Contains(err.Error(), "xvfb-run") {
			t.Errorf("%s with %q: %v", tt.goos, tt.name, err)
		}
	}
}

func TestDefaultTimeoutInHelp(t *testing.T) {
	var f Flags
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	f.Register(fs)
	if u := fs.Lookup("shot-timeout").Usage; !strings.Contains(u, DefaultTimeout.String()) {
		t.Errorf("the help %q does not name %v", u, DefaultTimeout)
	}
}
