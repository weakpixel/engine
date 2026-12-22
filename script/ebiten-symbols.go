package script

import (
	"strings"

	"github.com/weakpixel/engine/goscript"
)

// EbitenSymbols returns the functions and constants of the ebiten
// namespace from [Symbols], sorted by name, for tools such as an editor's
// completion list: names are full ("ebiten.IsKeyPressed"), a function's
// Signature is derived from its registered types
// ("IsKeyPressed(ebiten.Key) bool"), a constant's Type is its enum type
// ("ebiten.Key"). The namespace's types and their members are left out.
// game.gs's main offers the constants and the window setters only; the
// list does not say which. Each call returns a new slice.
func EbitenSymbols() []goscript.Symbol {
	var out []goscript.Symbol
	for _, s := range Symbols() {
		name, ok := strings.CutPrefix(s.Name, "ebiten.")
		if ok && !strings.Contains(name, ".") && (s.Kind == goscript.SymbolFunc || s.Kind == goscript.SymbolConst) {
			out = append(out, s)
		}
	}
	return out
}
