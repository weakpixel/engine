package app

import (
	"testing"

	"github.com/weakpixel/engine/game"
)

// TestExtensionPrefabGame: the prefab stage's game carries the extension's
// Prefab hook, and the zero Extension adds none.
func TestExtensionPrefabGame(t *testing.T) {
	if g := (Extension{}).prefabGame(); g.Prefab != nil || g.DataOnly {
		t.Error("the engine's editor has a Prefab hook or keeps GOD components data only")
	}
	if !(Extension{DataOnly: true}).prefabGame().DataOnly {
		t.Error("the prefab game lost DataOnly")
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
