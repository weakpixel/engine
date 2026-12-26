//go:build js && wasm

package bridge

import (
	"syscall/js"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/hostlink"
)

// ConnectHost returns a bridge to the page's host script, or false when the
// page has none. The host's web view defines globalThis.weakpixelHost with a
// fromGame(text) function before the game starts; ConnectHost adds toGame(text),
// which the script calls with each message from the editor host.
func ConnectHost(cfg editor.Config) (*Bridge, bool) {
	// The transport is needed to build the bridge and the bridge to receive:
	// messages that arrive in between are not possible, since the page only
	// posts after the game's ready message.
	var b *Bridge
	t, ok := hostlink.ConnectPage(func(msg []byte) { b.Receive(msg) })
	if !ok {
		return nil, false
	}
	b = New(cfg, t)
	watchPointer(b.Session)
	return b, true
}

// watchPointer tells s when the pointer leaves and enters the page: Ebiten
// keeps the last cursor position after the pointer left, which would leave
// the brush's preview hanging at the view's edge. The listeners live as
// long as the page.
func watchPointer(s *editor.Session) {
	root := js.Global().Get("document").Get("documentElement")
	if !root.Truthy() {
		return
	}
	on := func(in bool) js.Func {
		return js.FuncOf(func(js.Value, []js.Value) any {
			s.SetPointerInView(in)
			return nil
		})
	}
	root.Call("addEventListener", "pointerleave", on(false))
	root.Call("addEventListener", "pointerenter", on(true))
}
