//go:build js && wasm

package hostlink

import (
	"encoding/json"
	"syscall/js"
)

// ConnectPage connects to the page's host script and returns the [Transport]
// to it, or false when the page has none. It sets globalThis.weakpixelHost.toGame,
// which the script calls with each message from the editor host; receive is
// called with the message text on a JavaScript event, not on the game
// goroutine, so it must only queue the message.
func ConnectPage(receive func(msg []byte)) (Transport, bool) {
	host := js.Global().Get("weakpixelHost")
	if host.Type() != js.TypeObject {
		return nil, false
	}
	host.Set("toGame", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			receive([]byte(args[0].String()))
		}
		return nil
	}))
	return jsTransport{host: host}, true
}

// jsTransport sends messages to the host script as JSON text.
type jsTransport struct{ host js.Value }

func (t jsTransport) Send(msg []byte) { t.host.Call("fromGame", string(msg)) }

// AssetBase returns the URL the host serves the game's assets from
// (globalThis.weakpixelHost.assetBase: the host web view's URI of the asset
// root), for httpfs. It returns false outside such a page.
func AssetBase() (string, bool) {
	base := hostString("assetBase")
	return base, base != ""
}

// Stage returns the stage the host page asks for
// (globalThis.weakpixelHost.stage: "world" or "runtime/prefab"), "" when it names
// none.
func Stage() string { return hostString("stage") }

// Untitled reports whether the host page opens [Path] as an untitled
// document (globalThis.weakpixelHost.untitled is true): a file that has no
// name on disk yet, such as a host's new particle effect. The page still
// names a path, whose suffix picks the file's kind.
func Untitled() bool {
	host := js.Global().Get("weakpixelHost")
	if host.Type() != js.TypeObject {
		return false
	}
	v := host.Get("untitled")
	return v.Type() == js.TypeBoolean && v.Bool()
}

// Path returns the asset key of the file the host page opens first
// (globalThis.weakpixelHost.path), "" when it names none. Its file name
// picks the tool of wpix-editor.
func Path() string { return hostString("path") }

// AssetList returns the URL of the host's listing endpoint
// (globalThis.weakpixelHost.assetList), for the page's file system: HTTP
// cannot list directories, so the host answers "which folders and files are
// in this folder" (doc/design/tool-shell.md#the-listing-endpoint). It
// returns false outside such a page, and for one that names none.
func AssetList() (string, bool) {
	url := hostString("assetList")
	return url, url != ""
}

// stringList reads the array of strings weakpixelHost.key, "" entries dropped.
func stringList(key string) []string {
	host := js.Global().Get("weakpixelHost")
	if host.Type() != js.TypeObject {
		return nil
	}
	v := host.Get(key)
	if v.Type() != js.TypeObject {
		return nil
	}
	list := make([]string, 0, v.Length())
	for i := range v.Length() {
		if s := v.Index(i); s.Type() == js.TypeString && s.String() != "" {
			list = append(list, s.String())
		}
	}
	return list
}

// GOD returns the texts of the GOD files of the project
// (globalThis.weakpixelHost.god), "" entries dropped. A page that opens a
// prefab without the game's code names its components this way (see
// host.Page.GOD).
func GOD() []string { return stringList("runtime/god") }

// GameScript returns the text of the project's game.gs
// (globalThis.weakpixelHost.gameScript), "" when the page has none. A script
// game's level editor builds its game from it (see host.Page.GameScript).
func GameScript() string { return hostString("gameScript") }

// GameConfig returns the text of the project's game.json
// (globalThis.weakpixelHost.gameConfig), "" when the page has none (see
// host.Page.GameConfig).
func GameConfig() string { return hostString("gameConfig") }

// Initial returns the initial control values of the page
// (globalThis.weakpixelHost.initial, an object of control ID to value), nil
// when it has none or it is not an object. The tool shell applies them
// before ready (see doc/design/tool-protocol.md).
func Initial() map[string]json.RawMessage {
	host := js.Global().Get("weakpixelHost")
	if host.Type() != js.TypeObject {
		return nil
	}
	v := host.Get("initial")
	if v.Type() != js.TypeObject {
		return nil
	}
	text := js.Global().Get("JSON").Call("stringify", v).String()
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil // an array, or a value JSON cannot hold
	}
	return out
}

// Headless returns false: a page always has a window.
func Headless() bool { return false }

func hostString(key string) string {
	host := js.Global().Get("weakpixelHost")
	if host.Type() != js.TypeObject {
		return ""
	}
	v := host.Get(key)
	if v.Type() != js.TypeString {
		return ""
	}
	return v.String()
}
