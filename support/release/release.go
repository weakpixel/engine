// Package release finds and downloads the prebuilt programs of a Weakpixel
// engine release: the wpix-runtime that runs a script game and the zip of its
// web build (see doc/design/script-games.md, releases).
//
// A release is a GitHub release of the tag v<version> with the assets that
// tools/release/build.sh builds and a checksums.txt of them. [Ensure]
// downloads one asset on first use into a cache folder and checks it against
// checksums.txt; later calls use the cached file without a network call.
package release

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

// Environment variables that override the defaults.
const (
	// EnvURL is the base URL of the releases, for mirrors and tests. The
	// asset URL is <base>/<version>/<asset>.
	EnvURL = "WPIX_RELEASE_URL"
	// EnvCache is the cache folder.
	EnvCache = "WPIX_CACHE"
	// EnvRuntime names a local wpix-runtime binary that is used instead of
	// a download (engine development, CI).
	EnvRuntime = "WPIX_RUNTIME"
)

// DefaultURL is where the releases live.
const DefaultURL = "https://github.com/weakpixel/engine/releases/download"

// ChecksumsFile is the name of the checksum list of a release.
const ChecksumsFile = "checksums.txt"

// ErrNoAsset is in the error of [Ensure] for a release without the asset, such
// as one older than the asset.
var ErrNoAsset = errors.New(ChecksumsFile + " has no asset")

// Version is the engine release this program belongs to, set by the release
// build with -ldflags "-X github.com/weakpixel/engine/support/release.Version=v0.3.0".
// "" for a program built from a checkout.
var Version string

// ThisVersion returns the release version of the running program: the
// ldflags value, else the module version of a build with go run or go
// install ...@version. It is "" for a build from a checkout, which cannot
// download anything.
func ThisVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Path == "github.com/weakpixel/engine" {
		// A build from a checkout is stamped with a pseudo-version
		// (v0.0.0-<time>-<commit>, maybe +dirty): not a release.
		if v := info.Main.Version; releaseVersion.MatchString(v) {
			return v
		}
	}
	return ""
}

// releaseVersion is the form of a release tag: v and three numbers.
var releaseVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// RuntimeAsset is the asset name of the native wpix-runtime of this
// machine, such as wpix-runtime_linux_amd64.
func RuntimeAsset() string { return RuntimeAssetFor(runtime.GOOS + "_" + runtime.GOARCH) }

// RuntimeAssetFor is the asset name of the native wpix-runtime of target
// ("<os>_<arch>"), with .exe on windows.
func RuntimeAssetFor(target string) string { return programAsset("wpix-runtime", target) }

// programAsset is the asset name of program for target.
func programAsset(program, target string) string {
	name := program + "_" + target
	if strings.HasPrefix(target, "windows_") {
		name += ".exe"
	}
	return name
}

// WebAsset is the asset name of the zip of the web build of wpix-runtime.
const WebAsset = "wpix-runtime_web.zip"

// The assets of the editor files (see [EnsureEditor]): zips that each hold
// the module and the loader the editor's web page needs, see [EditorFiles].
const (
	// LevelAsset is the zip of the level editor of script games: the
	// wpix-runtime built with -tags editor for js/wasm.
	LevelAsset = "wpix-editor_level.zip"
	// ToolsAsset is the zip of the tool editors (prefab stage, sheets,
	// animations, effects): tools/wpix-editor built for js/wasm.
	ToolsAsset = "wpix-editor_tools.zip"
)

// Cache returns the cache folder of a version:
// <user cache dir>/weakpixel/engine/<version>, or <WPIX_CACHE>/<version>.
func Cache(version string) (string, error) {
	root := os.Getenv(EnvCache)
	if root == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("no cache folder (set %s): %w", EnvCache, err)
		}
		root = filepath.Join(dir, "weakpixel", "engine")
	}
	return filepath.Join(root, version), nil
}

// Ensure returns the path of a verified release asset of version, in the
// cache. The first call downloads the asset and the release's checksums.txt
// from <base>/<version>/, checks the SHA-256 sum, writes the file under a
// temporary name and renames it, so a cached file is always complete. A file
// that is already cached is used as it is, with no network call. Binaries
// are made executable. An empty version is an error that says how to run
// without a release.
func Ensure(version, asset string) (string, error) {
	if version == "" {
		return "", errors.New("this wpix was built from a checkout and cannot download a release: set " + EnvRuntime + " to a wpix-runtime binary, or use go run ./tools/wpix-runtime")
	}
	dir, err := Cache(version)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, asset)
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	base := os.Getenv(EnvURL)
	if base == "" {
		base = DefaultURL
	}
	base = strings.TrimSuffix(base, "/") + "/" + version + "/"
	sums, err := fetch(base + ChecksumsFile)
	if err != nil {
		return "", err
	}
	want, err := checksum(sums, asset)
	if err != nil {
		return "", fmt.Errorf("release %s: %w", version, err)
	}
	data, err := fetch(base + asset)
	if err != nil {
		return "", err
	}
	if got := sha256Hex(data); got != want {
		return "", fmt.Errorf("%s%s: checksum mismatch: got %s, %s lists %s", base, asset, got, ChecksumsFile, want)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	mode := os.FileMode(0o644)
	if !strings.HasSuffix(asset, ".zip") {
		mode = 0o755
	}
	if err := writeAtomic(target, data, mode); err != nil {
		return "", err
	}
	return target, nil
}

// fetch downloads url. A status other than 200 is an error that names the
// URL.
func fetch(url string) ([]byte, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	return data, nil
}

// checksum finds asset in a checksums.txt in the format of sha256sum
// ("<hex>  <name>", the name optionally after a "*").
func checksum(list []byte, asset string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		sum, name, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if !ok {
			continue
		}
		if strings.TrimPrefix(strings.TrimSpace(name), "*") == asset {
			return sum, nil
		}
	}
	return "", fmt.Errorf("%w %s", ErrNoAsset, asset)
}

// writeAtomic writes data to a temporary file next to path and renames it.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".part*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
