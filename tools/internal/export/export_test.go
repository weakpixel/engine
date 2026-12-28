package export

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/newgame"
)

// fakeRelease serves release v1.2.3 with the given assets and their
// checksums.txt, and points the release package at it.
func fakeRelease(t *testing.T, assets map[string]string) {
	t.Helper()
	mux := http.NewServeMux()
	var sums strings.Builder
	for name, body := range assets {
		mux.HandleFunc("/v1.2.3/"+name, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(body)), name)
	}
	mux.HandleFunc("/v1.2.3/"+release.ChecksumsFile, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, sums.String()) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	t.Setenv(release.EnvURL, srv.URL)
	t.Setenv(release.EnvCache, t.TempDir())
	t.Setenv(release.EnvRuntime, "")
}

func webZip() string {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, name := range release.WebFiles {
		w, _ := zw.Create(name)
		io.WriteString(w, "web "+name)
	}
	zw.Close()
	return b.String()
}

// project writes a script project that pins v1.2.3 (needs a wpix with a
// version, so the project file is edited after wpix new).
func project(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "My Game")
	if err := newgame.Run(newgame.Options{Dir: dir, NoGit: true}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	settings := `{"engine": "v1.2.3", "assets": {"root": "assets"}}`
	if err := os.WriteFile(filepath.Join(dir, ".weakpixel.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExportNative(t *testing.T) {
	fakeRelease(t, map[string]string{"wpix-runtime_windows_amd64.exe": "RUNTIME"})
	dir := project(t)
	var out bytes.Buffer
	if err := Run(Options{Dir: dir, Target: "windows_amd64"}, &out); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "build", "export", "windows_amd64")
	if data, err := os.ReadFile(filepath.Join(dst, "My-Game.exe")); err != nil || string(data) != "RUNTIME" {
		t.Errorf("program: %q, %v", data, err)
	}
	for _, name := range []string{"game.gs", "game.json"} {
		want, err := os.ReadFile(filepath.Join(dir, name))
		if data, _ := os.ReadFile(filepath.Join(dst, name)); err != nil || !bytes.Equal(data, want) {
			t.Errorf("%s differs (%v)", name, err)
		}
	}
	// The packed library opens over a plain folder, as the runtime does.
	lib, err := library.Open(os.DirFS(filepath.Join(dst, "assets")))
	if err != nil {
		t.Fatal(err)
	}
	if lib == nil {
		t.Fatal("no library")
	}
	if _, err := os.Stat(filepath.Join(dst, "assets", "global", "sprites", "player.png")); err == nil {
		t.Error("the packed library holds loose files")
	}
	if !strings.Contains(out.String(), "exported windows_amd64") {
		t.Errorf("output %q", out.String())
	}

	// The default folder is replaced on a second run.
	stale := filepath.Join(dst, "stale.txt")
	os.WriteFile(stale, []byte("x"), 0o644)
	if err := Run(Options{Dir: dir, Target: "windows_amd64"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the default folder kept a stale file")
	}
}

func TestExportWeb(t *testing.T) {
	fakeRelease(t, map[string]string{release.WebAsset: webZip()})
	dir := project(t)
	dst := filepath.Join(t.TempDir(), "site")
	if err := Run(Options{Dir: dir, Target: "web", Out: dst}, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, name := range append([]string{"game.gs", "assets/assets.catalog.json"}, release.WebFiles...) {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(name))); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	// An explicit folder that is not empty is refused.
	err := Run(Options{Dir: dir, Target: "web", Out: dst}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Errorf("second run into the same -o: %v", err)
	}
}

// TestExportWithoutConfig: a native export has no game.json when the project
// has none; a site gets an empty one.
func TestExportWithoutConfig(t *testing.T) {
	fakeRelease(t, map[string]string{release.WebAsset: webZip(), "wpix-runtime_linux_amd64": "RUNTIME"})
	dir := project(t)
	if err := os.Remove(filepath.Join(dir, "game.json")); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"web", "linux_amd64"} {
		if err := Run(Options{Dir: dir, Target: target}, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "build", "export", "web", "game.json")); err != nil || string(data) != "{}\n" {
		t.Errorf("the site's game.json = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "export", "linux_amd64", "game.json")); err == nil {
		t.Error("the native export made a game.json")
	}
}

func TestExportWithLocalRuntime(t *testing.T) {
	dir := project(t)
	rt := filepath.Join(t.TempDir(), "rt")
	os.WriteFile(rt, []byte("LOCAL"), 0o755)
	t.Setenv(release.EnvRuntime, rt)
	t.Setenv(release.EnvURL, "http://127.0.0.1:1") // no network
	if err := Run(Options{Dir: dir, Target: "linux_arm64"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "build", "export", "linux_arm64", "My-Game"))
	if err != nil || string(data) != "LOCAL" {
		t.Errorf("program %q, %v", data, err)
	}
}

func TestExportErrors(t *testing.T) {
	dir := project(t)
	var usage *cli.UsageError
	if err := Run(Options{Dir: dir, Target: "amiga"}, io.Discard); !errors.As(err, &usage) {
		t.Errorf("unknown target: %v", err)
	}
	goDir := t.TempDir()
	os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module x\n"), 0o644)
	if err := Run(Options{Dir: goDir, Target: "web"}, io.Discard); !errors.As(err, &usage) {
		t.Errorf("Go project: %v", err)
	}
	t.Setenv(release.EnvRuntime, "")
	t.Setenv(release.EnvURL, "http://127.0.0.1:1")
	t.Setenv(release.EnvCache, t.TempDir())
	if err := Run(Options{Dir: dir, Target: "linux_amd64"}, io.Discard); err == nil {
		t.Error("a failed download did not fail the export")
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "export", "linux_amd64", "game.gs")); err == nil {
		t.Error("a failed export left files")
	}
	noEngine := project(t)
	os.WriteFile(filepath.Join(noEngine, ".weakpixel.json"), []byte(`{"assets": {"root": "assets"}}`), 0o644)
	if err := Run(Options{Dir: noEngine, Target: "web"}, io.Discard); err == nil || !strings.Contains(err.Error(), `"engine" key`) {
		t.Errorf("no engine key: %v", err)
	}
}
