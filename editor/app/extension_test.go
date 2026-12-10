package app

import (
	"testing"

	"github.com/weakpixel/engine/game"
)

// TestExtensionPrefabGame: the prefab stage's game carries the extension's
// Prefab hook, and the zero Extension adds none.
func TestExtensionPrefabGame(t *testing.T) {
	if (Extension{}).prefabGame().Prefab != nil {
		t.Error("the engine's editor has a Prefab hook")
	}
	called := false
	g := Extension{Prefab: func(*game.Engine) { called = true }}.prefabGame()
	if g.Prefab == nil || g.Config == nil {
		t.Fatal("the prefab game lost the hook or its config")
	}
	g.Prefab(nil)
	if !called {
		t.Error("the hook is not the extension's")
	}
}
