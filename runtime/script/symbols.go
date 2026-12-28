package script

import (
	"slices"
	"strings"
	"sync"

	"github.com/weakpixel/engine/goscript"
)

// Symbols returns every name the engine gives scripts, for tools such as
// an editor's completion list: goscript's built-ins are not in it (see
// [goscript.Builtins]), everything else a running game's scripts can name
// from the engine is: the namespaces' functions and constants, the
// globals world and res with their methods and fields, the value
// constructors, the host types and their members, and the component types
// under comp. with their fields, each with its doc and its signature or
// type (see [goscript.Env.Symbols]). The fields of Entity are left out:
// they are the components again, and a tool reads them from comp.
//
// Components and resources are the ones registered in this process: a
// tool that does not link a game's packages sees the engine's own only,
// and reads the game's from its GOD files. Registrations of a game's
// script.Config.Env are not in it.
//
// The list is built once per process from a scratch runtime's environment
// (no engine, nothing runs); each call returns a new copy.
func Symbols() []goscript.Symbol {
	symbolsOnce.Do(func() {
		env := (&Runtime{}).buildEnv()
		for _, s := range env.Symbols() {
			if !strings.HasPrefix(s.Name, "Entity.") {
				symbolList = append(symbolList, s)
			}
		}
	})
	return slices.Clone(symbolList)
}

var (
	symbolsOnce sync.Once
	symbolList  []goscript.Symbol
)
