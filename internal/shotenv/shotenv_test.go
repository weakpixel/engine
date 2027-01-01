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
		{"--shot out/a.png --shot-at 1,60 --shot-max 800 --timeout 5s --show",
			[]string{File + "=" + abs, At + "=1,60", Max + "=800", Quit + "=1", Timeout + "=5s", Hidden + "="}, ""},
		{"--shot a.jpg", nil, `"a.jpg" is not a .png file`},
		{"--shot a.png --shot-at 0,x", nil, `"0" is not a tick number`},
		{"--shot a.png --shot-max -1", nil, "--shot-max -1 is negative"},
		{"--shot a.png --timeout -1s", nil, "--timeout -1s is negative"},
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
	if u := fs.Lookup("timeout").Usage; !strings.Contains(u, DefaultTimeout.String()) {
		t.Errorf("the help %q does not name %v", u, DefaultTimeout)
	}
}

func TestScriptFlags(t *testing.T) {
	abs := func(p string) string {
		p, err := filepath.Abs(p)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	tests := []struct {
		args string
		want []string // variables
		err  string
	}{
		{"--script a.gs", []string{Script + "=" + abs("a.gs"), Dir + "=" + abs(DefaultShots), Timeout + "=1m0s", Hidden + "=1", Quit + "=1"}, ""},
		{"--script a.gs --shots out --timeout 5s --shot-max 80", []string{Dir + "=" + abs("out"), Timeout + "=5s", Max + "=80"}, ""},
		{"--script a.gs --show", []string{Timeout + "=0s", Hidden + "="}, ""},
		{"--script a.gs --show --timeout 5s", []string{Timeout + "=5s"}, ""},
		{"--script a.txt", nil, "is not a .gs file"},
		{"--script a.gs --shot a.png", nil, "--shot does not work with --script"},
		{"--script a.gs --shot-at 3", nil, "--shot-at does not work with --script"},
		{"--shots out --shot a.png", nil, "--shots needs --script"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			var f Flags
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			f.RegisterScript(fs)
			if err := fs.Parse(strings.Fields(tt.args)); err != nil {
				t.Fatal(err)
			}
			if err := f.Check(); tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Errorf("Check() = %v, want %q", err, tt.err)
				}
				return
			} else if err != nil {
				t.Fatal(err)
			}
			env, err := f.Env()
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !slices.Contains(env, want) {
					t.Errorf("no %s in %v", want, env)
				}
			}
			var again Flags
			fs = flag.NewFlagSet("", flag.ContinueOnError)
			again.RegisterScript(fs)
			if err := fs.Parse(f.Args()); err != nil {
				t.Fatal(err)
			}
			if other, _ := again.Env(); !slices.Equal(env, other) {
				t.Errorf("Args() gives %v, want %v", other, env)
			}
		})
	}
}
