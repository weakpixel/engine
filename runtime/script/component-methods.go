package script

import (
	"fmt"
	"reflect"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

// addComponentMethods gives st the methods scripts call on a component,
// e.Transform.Teleport(pos). They are written by hand, not reflected from
// the Go type: a script gets only the methods it needs, with checked
// arguments and no allocation per call. It must run before the type is
// registered with an environment, which reads Methods once.
func (st *structType) addComponentMethods() {
	switch st.rtype {
	case reflect.TypeFor[gfx.Transform]():
		st.t.Methods = map[string]func(*goscript.Call) error{"Teleport": st.teleport}
		st.t.MethodTypes = map[string]goscript.Signature{
			"Teleport": {Params: []goscript.ValueType{goscript.HostValueType(Vec2Type)}},
		}
	}
}

// teleport is Transform.Teleport(pos), see [gfx.Transform.Teleport].
func (st *structType) teleport(c *goscript.Call) error {
	p, _, err := st.ptr(c.VM(), c.Arg(0))
	if err != nil {
		return fmt.Errorf("Transform.Teleport: %w", err)
	}
	pos, ok := AsVec2(c.Arg(1))
	if !ok {
		return fmt.Errorf("Transform.Teleport: argument 1: want Vec2, got %s", kindName(c.Arg(1)))
	}
	(*gfx.Transform)(p).Teleport(pos)
	return nil
}
