package app

import (
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game"
)

// Extension is what a game adds to the engine's wpix-editor. The zero value
// is the engine's own editor.
type Extension struct {
	// Prefab adds systems and state to the prefab stage's engine after it
	// exists, like host.Game.Setup does in the level stage: the prefab
	// stage has no Play, so only game.EditRunner systems run (in edit
	// mode). Nil adds nothing. Tools ignore the extension.
	Prefab func(e *game.Engine)
	// DataOnly keeps the components of the project's GOD files that the
	// build does not link as data only instead of building them from
	// their schemas (see host.Game.DataOnly).
	DataOnly bool
}

// prefabGame is the host game of the prefab stage with x's hooks.
func (x Extension) prefabGame() host.Game {
	g := host.PrefabGame()
	g.Prefab = x.Prefab
	g.DataOnly = x.DataOnly
	return g
}
