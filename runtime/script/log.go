package script

import (
	"log"
	"math"
	"strings"

	"github.com/weakpixel/engine/goscript"

	// The engine's namespaces (sound, camera, prefab, math, rect): their
	// glue registers them with package bind, and Install adds every
	// registered function.
	_ "github.com/weakpixel/engine/runtime/script/api"
)

// addHandwritten registers the parts of the engine namespaces that are not
// exported Go functions: the constant math.Pi and log.Print, which takes
// values of any type.
func addHandwritten(env *goscript.Env) {
	env.Global("math.Pi", goscript.Float(math.Pi))
	env.Func("log.Print", func(c *goscript.Call) error {
		var b strings.Builder
		for i, a := range c.Args() {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(a.String())
		}
		log.Print("script: ", b.String())
		return nil
	})
}
