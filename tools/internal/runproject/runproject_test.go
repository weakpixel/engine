package runproject

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/cli"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scriptProject writes a script project that pins engine ("" for no key).
func scriptProject(t *testing.T, engine string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "game.gs"), "package main\n\nfunc main() {}\n")
	write(t, filepath.Join(dir, "assets", "a.txt"), "a")
	settings := `{"assets": {"root": "assets"}}`
	if engine != "" {
		settings = fmt.Sprintf(`{"engine": %q, "assets": {"root": "assets"}}`, engine)
	}
	write(t, filepath.Join(dir, ".weakpixel.json"), settings)
	return dir
}

// fakeRuntime is a shell script that prints its arguments and working
// folder, then exits with code.
func fakeRuntime(code int) string {
	return fmt.Sprintf("#!/bin/sh\necho \"args: $@\"\necho \"cwd: $(pwd)\"\nexit %d\n", code)
}

func needShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake runtime is a shell script")
	}
}

func TestFind(t *testing.T) {
	script := scriptProject(t, "v0.1.0")
	goDir := t.TempDir()
	write(t, filepath.Join(goDir, "go.mod"), "module x\n")
	write(t, filepath.Join(goDir, "game.gs"), "package main\n")
	for name, tc := range map[string]struct {
		dir      string
		isScript bool
		wantErr  string
	}{
		"script":       {script, true, ""},
		"go with game": {goDir, false, ""},
		"empty":        {t.TempDir(), false, "not a game project"},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := Find(tc.dir)
			if tc.wantErr != "" {
				var usage *cli.UsageError
				if !errors.As(err, &usage) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || p.IsScript != tc.isScript {
				t.Fatalf("%+v, %v", p, err)
			}
		})
	}
	p, _ := Find(script)
	if p.Engine() != "v0.1.0" || p.AssetsDir() != filepath.Join(script, "assets") {
		t.Errorf("engine %q, assets %s", p.Engine(), p.AssetsDir())
	}
}

func TestRunWithLocalRuntime(t *testing.T) {
	needShell(t)
	dir := scriptProject(t, "")
	rt := filepath.Join(t.TempDir(), "rt.sh")
	write(t, rt, fakeRuntime(0))
	os.Chmod(rt, 0o755)
	t.Setenv(release.EnvRuntime, rt)
	var out bytes.Buffer
	if err := Run(context.Background(), Options{Dir: dir, Stdout: &out, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "args: "+dir) {
		t.Errorf("the runtime did not get the project folder:\n%s", out.String())
	}
}

func TestRunPassesExitCode(t *testing.T) {
	needShell(t)
	dir := scriptProject(t, "")
	rt := filepath.Join(t.TempDir(), "rt.sh")
	write(t, rt, fakeRuntime(7))
	os.Chmod(rt, 0o755)
	t.Setenv(release.EnvRuntime, rt)
	err := Run(context.Background(), Options{Dir: dir, Stdout: io.Discard, Stderr: io.Discard})
	var exit *cli.ExitError
	if !errors.As(err, &exit) || exit.Code != 7 {
		t.Fatalf("err = %v, want exit 7", err)
	}
}

func TestRunErrors(t *testing.T) {
	t.Setenv(release.EnvRuntime, "")
	if err := Run(context.Background(), Options{Dir: scriptProject(t, "")}); err == nil || !strings.Contains(err.Error(), `no "engine" key`) {
		t.Errorf("no engine key: %v", err)
	}
	t.Setenv(release.EnvRuntime, filepath.Join(t.TempDir(), "missing"))
	if err := Run(context.Background(), Options{Dir: scriptProject(t, "v1.0.0")}); err == nil || !strings.Contains(err.Error(), release.EnvRuntime) {
		t.Errorf("missing local runtime: %v", err)
	}
	goDir := t.TempDir()
	write(t, filepath.Join(goDir, "go.mod"), "module x\n")
	var usage *cli.UsageError
	if err := Run(context.Background(), Options{Dir: goDir, Web: true}); !errors.As(err, &usage) {
		t.Errorf("--web on a Go project: %v", err)
	}
}

// TestRunDownloadsRuntime fetches the pinned runtime from a fake release.
func TestRunDownloadsRuntime(t *testing.T) {
	needShell(t)
	asset := release.RuntimeAsset()
	body := fakeRuntime(0)
	srv := fakeRelease(t, "v1.2.3", map[string]string{asset: body})
	t.Setenv(release.EnvURL, srv.URL)
	t.Setenv(release.EnvCache, t.TempDir())
	t.Setenv(release.EnvRuntime, "")
	dir := scriptProject(t, "v1.2.3")
	var out bytes.Buffer
	if err := Run(context.Background(), Options{Dir: dir, Stdout: &out, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "args: "+dir) {
		t.Errorf("output:\n%s", out.String())
	}
}

// TestEditorPath: the native editors come from the pinned release, and a
// release that is too old says so.
func TestEditorPath(t *testing.T) {
	srv := fakeRelease(t, "v1.2.3", map[string]string{release.LevelEditor.Asset(): "EDITOR"})
	t.Setenv(release.EnvURL, srv.URL)
	t.Setenv(release.EnvCache, t.TempDir())
	t.Setenv(release.EnvEngineDir, "")
	p, err := Find(scriptProject(t, "v1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	path, err := EditorPath(context.Background(), p, release.LevelEditor)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "EDITOR" {
		t.Errorf("%s holds %q, %v", path, data, err)
	}
	if _, err := EditorPath(context.Background(), p, release.ToolEditor); err == nil || !strings.Contains(err.Error(), "newer release") {
		t.Errorf("a release without the editor: %v", err)
	}
	t.Setenv(release.EnvEngineDir, t.TempDir())
	if _, err := EditorPath(context.Background(), p, release.ToolEditor); err == nil || !strings.Contains(err.Error(), "not an engine checkout") {
		t.Errorf("a wrong checkout: %v", err)
	}
}

// TestRunGoProject: go run reports a failing program as exit status 1, so only
// "not zero" is passed on.
func TestRunGoProject(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module example.com/x\n\ngo 1.27\n")
	write(t, filepath.Join(dir, "main.go"), "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() { fmt.Println(\"hello\"); os.Exit(3) }\n")
	var out bytes.Buffer
	err := Run(context.Background(), Options{Dir: dir, Stdout: &out, Stderr: io.Discard})
	var exit *cli.ExitError
	if !errors.As(err, &exit) || exit.Code == 0 || !strings.Contains(out.String(), "hello") {
		t.Fatalf("err = %v, output %q", err, out.String())
	}
}

// fakeRelease serves a release of version: the given assets and a
// checksums.txt of them.
func fakeRelease(t *testing.T, version string, assets map[string]string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var sums strings.Builder
	for name, body := range assets {
		mux.HandleFunc("/"+version+"/"+name, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		fmt.Fprintf(&sums, "%s  %s\n", sha256Hex(body), name)
	}
	mux.HandleFunc("/"+version+"/"+release.ChecksumsFile, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, sums.String()) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// webZip is a web asset with placeholder files.
func webZip(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, name := range release.WebFiles {
		w, _ := zw.Create(name)
		io.WriteString(w, "web "+name)
	}
	zw.Close()
	return b.String()
}

// freeAddr returns a local address nothing listens on yet.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// TestRunWeb serves the downloaded web build with the project's game.gs and
// assets, and publishes a change of game.gs.
func TestRunWeb(t *testing.T) {
	srv := fakeRelease(t, "v1.2.3", map[string]string{release.WebAsset: webZip(t)})
	t.Setenv(release.EnvURL, srv.URL)
	t.Setenv(release.EnvCache, t.TempDir())
	dir := scriptProject(t, "v1.2.3")
	addr := freeAddr(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var out syncBuffer
	go func() { done <- Run(ctx, Options{Dir: dir, Web: true, Addr: addr, Stdout: &out}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	}()

	get := func(path string) string {
		t.Helper()
		var lastErr error
		for range 100 {
			resp, err := http.Get("http://" + addr + path)
			if err == nil {
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				if resp.StatusCode != 200 {
					t.Fatalf("%s: %s", path, resp.Status)
				}
				return string(b)
			}
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: %v", path, lastErr)
		return ""
	}
	if got := get("/index.html"); got != "web index.html" {
		t.Errorf("index.html = %q", got)
	}
	if got := get("/game.gs"); !strings.Contains(got, "func main") {
		t.Errorf("game.gs = %q", got)
	}
	if got := get("/assets/a.txt"); got != "a" {
		t.Errorf("assets/a.txt = %q", got)
	}
	if !strings.Contains(out.String(), "/?dev") {
		t.Errorf("the printed address lacks ?dev: %q", out.String())
	}
}

func sha256Hex(s string) string { return fmt.Sprintf("%x", sum256([]byte(s))) }

// TestRunWorld checks that a chosen room reaches the runtime, and which
// projects and flags refuse one.
func TestRunWorld(t *testing.T) {
	needShell(t)
	dir := scriptProject(t, "")
	goDir := t.TempDir()
	write(t, filepath.Join(goDir, "go.mod"), "module x\n")
	rt := filepath.Join(t.TempDir(), "rt.sh")
	write(t, rt, fakeRuntime(0))
	os.Chmod(rt, 0o755)
	t.Setenv(release.EnvRuntime, rt)
	tests := []struct {
		name string
		o    Options
		want string // in the runtime's output
		err  string
	}{
		{"world", Options{Dir: dir, World: "a.world.json"}, "args: --world a.world.json " + dir, ""},
		{"all", Options{Dir: dir, World: "a.world.json", Room: "r2", Spawn: "door"}, "args: --world a.world.json --room r2 --spawn door " + dir, ""},
		{"room alone", Options{Dir: dir, Room: "r2"}, "", "--room and --spawn need --world"},
		{"web", Options{Dir: dir, World: "a.world.json", Web: true}, "", "--world does not work with --web"},
		{"go project", Options{Dir: goDir, World: "a.world.json"}, "", "--world needs a script project"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			tt.o.Stdout, tt.o.Stderr = &out, io.Discard
			err := Run(context.Background(), tt.o)
			var usage *cli.UsageError
			if tt.err != "" && (!errors.As(err, &usage) || !strings.Contains(err.Error(), tt.err)) || tt.err == "" && err != nil {
				t.Fatalf("error = %v, want %q", err, tt.err)
			}
			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("output %q lacks %q", out.String(), tt.want)
			}
		})
	}
}
