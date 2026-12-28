//go:build !(js && wasm)

package hostlink

import (
	"encoding/json"
	"os"
)

// ConnectPage returns false: outside a browser there is no host page.
func ConnectPage(func(msg []byte)) (Transport, bool) { return nil, false }

// AssetBase returns false: a native game reads its assets from the game's
// own FS, not from a host page.
func AssetBase() (string, bool) { return "", false }

// Stage returns the WPIX_STAGE environment variable ("world" or "runtime/prefab"; or
// "runtime/prefab"), "" when it is not set.
func Stage() string { return os.Getenv(EnvStage) }

// Untitled returns false: a native editor opens files on disk; a missing
// file starts from its kind's starter instead.
func Untitled() bool { return false }

// Path returns the WPIX_PATH environment variable, the asset key of
// the file to open first, "" when it is not set.
func Path() string { return os.Getenv(EnvPath) }

// AssetList returns false: a native game lists its own assets.
func AssetList() (string, bool) { return "", false }

// GOD returns nil: a native game registers its own components.
func GOD() []string { return nil }

// Headless reports whether WPIX_HEADLESS is "1": the game runs without
// a window (see editor/host).
func Headless() bool { return os.Getenv(EnvHeadless) == "1" }

// Initial returns nil: a native game has no host page to start it with
// initial control values.
func Initial() map[string]json.RawMessage { return nil }

// GameScript returns "": a native editor reads game.gs from disk.
func GameScript() string { return "" }

// GameConfig returns "": a native editor reads game.json from disk.
func GameConfig() string { return "" }
