// Package roompos shares room placement between the game and level editor.
package roompos

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// UsesOrigin reports whether the room origin translates the object's Transform.
// Children follow their parent and screen coordinates are already absolute.
func UsesOrigin(w *ecs.World, en ecs.Entity) bool {
	return !ecs.HasComp[hierarchy.Parent](w, en) && !ecs.HasComp[gfx.ScreenSpace](w, en)
}
