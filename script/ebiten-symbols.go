package script

import (
	"slices"
	"strings"
	"sync"

	"github.com/weakpixel/engine/goscript"
)

// ebitenSymbols collects the names the ebiten namespace registers, with
// their docs, while the registration code runs. The registration is the
// only list of the namespace, so tools that read [EbitenSymbols] cannot
// drift from what a running game offers. A nil *ebitenSymbols collects
// nothing, which is what a running game passes.
type ebitenSymbols struct {
	list []goscript.Symbol
}

// fn collects the function ebiten.<name>.
func (s *ebitenSymbols) fn(name, doc string, sig goscript.Signature) {
	if s == nil {
		return
	}
	s.list = append(s.list, goscript.Symbol{Name: "ebiten." + name, Kind: goscript.SymbolFunc, Signature: name + sig.String(), Doc: doc})
}

// constant collects the constant ebiten.<name> of type typ.
func (s *ebitenSymbols) constant(name, typ, doc string) {
	if s == nil {
		return
	}
	s.list = append(s.list, goscript.Symbol{Name: "ebiten." + name, Kind: goscript.SymbolConst, Type: typ, Doc: doc})
}

// EbitenSymbols returns every function and constant of the ebiten
// namespace that a running game registers, sorted by name, for tools such
// as an editor's completion list. Names are full ("ebiten.IsKeyPressed");
// a function's Signature is derived from its registered types
// ("IsKeyPressed(ebiten.Key) bool"); a constant's Type is its enum type
// ("ebiten.Key"). game.gs's main offers the constants and the window
// setters only; the list does not say which.
//
// The list is built once per process by running the namespace's
// registration on a scratch environment; each call returns a new copy, so
// the caller may keep or change it.
func EbitenSymbols() []goscript.Symbol {
	ebitenSymbolsOnce.Do(func() {
		syms := &ebitenSymbols{}
		env := goscript.NewEnv()
		addEbitenSetup(env, applyWindowOp, syms)
		reg := &ebitenReg{env: env, syms: syms}
		reg.window()
		reg.input()
		slices.SortFunc(syms.list, func(a, b goscript.Symbol) int { return strings.Compare(a.Name, b.Name) })
		ebitenSymbolList = syms.list
	})
	return slices.Clone(ebitenSymbolList)
}

var (
	ebitenSymbolsOnce sync.Once
	ebitenSymbolList  []goscript.Symbol
)
