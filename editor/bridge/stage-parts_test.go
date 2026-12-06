package bridge

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/editor"
)

// TestStagePartsAttachToRoot: in a prefab stage, an object created from a
// class, a dropped file or a dropped prefab is attached to the prefab's
// root (Parent), at its offset from the root; in a level it is not.
func TestStagePartsAttachToRoot(t *testing.T) {
	files := fstest.MapFS{"lamp.prefab.json": {Data: []byte(`{"objects":[{"id":"lamp","class":"Visual","components":{"Transform":{},"Sprite":{"ID":"box.png"}}}]}`)}}
	stage := newFixtureConfig(t, editor.Config{Path: "crate.prefab.json", Stage: &editor.Stage{}}, files)
	stage.recv(documentMsg(visual("crate", 10, 0)))
	stage.e.Camera().Pos.X, stage.e.Camera().Pos.Y = 30, 40

	for _, msg := range []string{
		`{"type":"create","class":"Visual"}`,
		`{"type":"create","prefab":"lamp.prefab.json"}`,
	} {
		stage.recv(msg)
		created := stage.host.take("create")
		if len(created) != 1 {
			t.Fatalf("%s: create = %v (errors %v)", msg, created, stage.host.take("error"))
		}
		comps := created[0]["object"].(map[string]any)["components"].(map[string]any)
		p, _ := comps["Parent"].(map[string]any)
		if p == nil || p["Entity"] != "crate" {
			t.Fatalf("%s: components %v, want a Parent on crate", msg, comps)
		}
		pos := p["Local"].(map[string]any)["Pos"].(map[string]any)
		if pos["X"] != 20.0 || pos["Y"] != 40.0 {
			t.Errorf("%s: Local.Pos %v, want the offset (20, 40) from crate", msg, pos)
		}
	}

	// A dropped file too, wherever it lands.
	stage.recv(`{"type":"drop","path":"box.png","x":5,"y":5,"class":"Visual"}`)
	created := stage.host.take("create")
	if len(created) != 1 {
		t.Fatalf("drop: create = %v (errors %v)", created, stage.host.take("error"))
	}
	if p, _ := created[0]["object"].(map[string]any)["components"].(map[string]any)["Parent"].(map[string]any); p == nil || p["Entity"] != "crate" {
		t.Errorf("drop: object %v, want a Parent on crate", created[0]["object"])
	}

	level := newFixtureFiles(t, files)
	level.recv(documentMsg(visual("crate", 10, 0)))
	level.recv(`{"type":"create","class":"Visual"}`)
	created = level.host.take("create")
	if len(created) != 1 {
		t.Fatalf("level create = %v", created)
	}
	if comps := created[0]["object"].(map[string]any)["components"].(map[string]any); comps["Parent"] != nil {
		t.Errorf("a level object got a Parent: %v", comps)
	}
}
