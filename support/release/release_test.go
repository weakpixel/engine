package release

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// server serves a release v1.0.0 with the given files and a checksums.txt
// built from sums (name -> file content to sum), and counts the requests.
func server(t *testing.T, files, sums map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	mux := http.NewServeMux()
	for name, body := range files {
		mux.HandleFunc("/v1.0.0/"+name, func(w http.ResponseWriter, r *http.Request) {
			n.Add(1)
			fmt.Fprint(w, body)
		})
	}
	var list strings.Builder
	for name, body := range sums {
		fmt.Fprintf(&list, "%s  %s\n", sha256Hex([]byte(body)), name)
	}
	mux.HandleFunc("/v1.0.0/"+ChecksumsFile, func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		fmt.Fprint(w, list.String())
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &n
}

func env(t *testing.T, url string) string {
	t.Helper()
	cache := t.TempDir()
	t.Setenv(EnvURL, url)
	t.Setenv(EnvCache, cache)
	return cache
}

func TestEnsure(t *testing.T) {
	asset := RuntimeAssetFor("linux_amd64")
	t.Run("downloads once and uses the cache offline", func(t *testing.T) {
		srv, n := server(t, map[string]string{asset: "binary"}, map[string]string{asset: "binary", "other": "x"})
		cache := env(t, srv.URL)
		path, err := Ensure("v1.0.0", asset)
		if err != nil {
			t.Fatal(err)
		}
		if path != filepath.Join(cache, "v1.0.0", asset) {
			t.Errorf("path = %s", path)
		}
		if data, _ := os.ReadFile(path); string(data) != "binary" {
			t.Errorf("content = %q", data)
		}
		if runtime.GOOS != "windows" {
			if info, _ := os.Stat(path); info.Mode()&0o111 == 0 {
				t.Errorf("mode %v is not executable", info.Mode())
			}
		}
		requests := n.Load()
		srv.Close() // offline
		if again, err := Ensure("v1.0.0", asset); err != nil || again != path {
			t.Errorf("offline: %s, %v", again, err)
		}
		if n.Load() != requests {
			t.Error("a cached asset made a request")
		}
		if left, _ := filepath.Glob(filepath.Join(cache, "v1.0.0", "*.part*")); len(left) > 0 {
			t.Errorf("temporary files left: %v", left)
		}
	})
	t.Run("zip is not executable", func(t *testing.T) {
		srv, _ := server(t, map[string]string{WebAsset: "zip"}, map[string]string{WebAsset: "zip"})
		env(t, srv.URL)
		path, err := Ensure("v1.0.0", WebAsset)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode()&0o111 != 0 {
			t.Errorf("mode %v", info.Mode())
		}
	})
	tests := []struct {
		name    string
		files   map[string]string
		sums    map[string]string
		version string
		want    string
	}{
		{"bad checksum", map[string]string{asset: "tampered"}, map[string]string{asset: "binary"}, "v1.0.0", "checksum mismatch"},
		{"asset not in checksums", map[string]string{asset: "binary"}, map[string]string{"other": "x"}, "v1.0.0", "has no asset " + asset},
		{"asset missing on the server", nil, map[string]string{asset: "binary"}, "v1.0.0", "404"},
		{"unknown release", nil, nil, "v9.9.9", "404"},
		{"no version", nil, nil, "", "built from a checkout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := server(t, tt.files, tt.sums)
			cache := env(t, srv.URL)
			_, err := Ensure(tt.version, asset)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			if matches, _ := filepath.Glob(filepath.Join(cache, "*", asset)); len(matches) > 0 {
				t.Errorf("a failed download left %v in the cache", matches)
			}
		})
	}
}

func TestAssetNames(t *testing.T) {
	if got := RuntimeAssetFor("windows_arm64"); got != "wpix-runtime_windows_arm64.exe" {
		t.Errorf("windows: %s", got)
	}
	if got := RuntimeAssetFor("darwin_arm64"); got != "wpix-runtime_darwin_arm64" {
		t.Errorf("darwin: %s", got)
	}
}

func TestChecksumFormats(t *testing.T) {
	list := []byte("aa  one\nbb *two\n\nmalformed\n")
	for name, want := range map[string]string{"one": "aa", "two": "bb"} {
		if got, err := checksum(list, name); err != nil || got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestThisVersion(t *testing.T) {
	// The test binary is built from a checkout: no release version.
	if v := ThisVersion(); v != "" {
		t.Errorf("ThisVersion() = %q in a test binary", v)
	}
	old := Version
	defer func() { Version = old }()
	Version = "v0.3.0"
	if v := ThisVersion(); v != "v0.3.0" {
		t.Errorf("ThisVersion() = %q with ldflags", v)
	}
	for v, want := range map[string]bool{"v0.3.0": true, "v1.20.3": true, "v0.0.0-20261212215116-57814e34e281+dirty": false, "(devel)": false, "0.3.0": false} {
		if releaseVersion.MatchString(v) != want {
			t.Errorf("releaseVersion(%q) = %v", v, !want)
		}
	}
}

// webZip builds a web asset with the given file names.
func webZip(t *testing.T, names ...string) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, "content of "+n)
	}
	zw.Close()
	return b.String()
}

func TestEnsureWeb(t *testing.T) {
	good := webZip(t, WebFiles...)
	srv, n := server(t, map[string]string{WebAsset: good}, map[string]string{WebAsset: good})
	cache := env(t, srv.URL)
	dir, err := EnsureWeb("v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(cache, "v1.0.0", "web") {
		t.Errorf("dir = %s", dir)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "index.html")); string(data) != "content of index.html" {
		t.Errorf("index.html = %q", data)
	}
	requests := n.Load()
	srv.Close()
	if again, err := EnsureWeb("v1.0.0"); err != nil || again != dir || n.Load() != requests {
		t.Errorf("second call: %s, %v", again, err)
	}

	for name, z := range map[string]string{
		"missing file": webZip(t, "index.html"),
		"zip slip":     webZip(t, "../evil", "index.html"),
		"not a zip":    "plain text",
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := server(t, map[string]string{WebAsset: z}, map[string]string{WebAsset: z})
			cache := env(t, srv.URL)
			if _, err := EnsureWeb("v1.0.0"); err == nil {
				t.Fatal("no error")
			}
			if _, err := os.Stat(filepath.Join(cache, "v1.0.0", "web")); err == nil {
				t.Error("a bad archive left a web folder")
			}
			if _, err := os.Stat(filepath.Join(cache, "v1.0.0", "evil")); err == nil {
				t.Error("zip slip wrote outside")
			}
		})
	}
}

func TestEnsureEditor(t *testing.T) {
	zips := map[string]string{
		LevelAsset: webZip(t, EditorFiles...),
		ToolsAsset: webZip(t, EditorFiles...),
	}
	t.Run("downloads once and works offline", func(t *testing.T) {
		srv, n := server(t, zips, zips)
		cache := env(t, srv.URL)
		level, tools, err := EnsureEditor("v1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if level != filepath.Join(cache, "v1.0.0", "editor-level") || tools != filepath.Join(cache, "v1.0.0", "editor-tools") {
			t.Errorf("dirs = %s, %s", level, tools)
		}
		for _, dir := range []string{level, tools} {
			if data, _ := os.ReadFile(filepath.Join(dir, "game.wasm")); string(data) != "content of game.wasm" {
				t.Errorf("%s/game.wasm = %q", dir, data)
			}
		}
		requests := n.Load()
		srv.Close()
		if l2, t2, err := EnsureEditor("v1.0.0"); err != nil || l2 != level || t2 != tools || n.Load() != requests {
			t.Errorf("offline: %s, %s, %v", l2, t2, err)
		}
	})
	t.Run("bad checksum", func(t *testing.T) {
		srv, _ := server(t, zips, map[string]string{LevelAsset: "other", ToolsAsset: zips[ToolsAsset]})
		cache := env(t, srv.URL)
		if _, _, err := EnsureEditor("v1.0.0"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(cache, "v1.0.0", "editor-level")); err == nil {
			t.Error("a bad download left a folder")
		}
	})
	t.Run("missing asset", func(t *testing.T) {
		only := map[string]string{LevelAsset: zips[LevelAsset]}
		srv, _ := server(t, only, only)
		env(t, srv.URL)
		if _, _, err := EnsureEditor("v1.0.0"); err == nil || !strings.Contains(err.Error(), ToolsAsset) {
			t.Fatalf("error = %v, want one naming %s", err, ToolsAsset)
		}
	})
	t.Run("archive without game.wasm", func(t *testing.T) {
		bad := map[string]string{LevelAsset: webZip(t, "wasm_exec.js"), ToolsAsset: zips[ToolsAsset]}
		srv, _ := server(t, bad, bad)
		env(t, srv.URL)
		if _, _, err := EnsureEditor("v1.0.0"); err == nil || !strings.Contains(err.Error(), "game.wasm") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("no version", func(t *testing.T) {
		if _, _, err := EnsureEditor(""); err == nil {
			t.Fatal("no error")
		}
	})
}

// TestDefaultURL checks the shape of the address, <owner>/<repo>/releases/download,
// because no other test uses the real one.
func TestDefaultURL(t *testing.T) {
	const want = "https://github.com/*/*/releases/download"
	if ok, _ := path.Match(want, DefaultURL); !ok {
		t.Errorf("DefaultURL = %s, want the form %s", DefaultURL, want)
	}
}
