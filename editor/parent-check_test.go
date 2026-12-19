package editor

import (
	"strings"
	"testing"
)

// A document whose Parent links the World cannot hold is refused, and the
// level stays as it was: in a prefab stage every object must reach the root,
// and nowhere may an object be attached to itself.
func TestApplyRefusesBadParents(t *testing.T) {
	knight, sword := visual("knight", 0, 0, 1), kid("sword", 50, "knight", 2)
	nullParent := strings.Replace(sword, `"Entity":"knight"`, `"Entity":null`, 1)
	tests := []struct {
		name  string
		stage bool
		doc   string
		want  []string
	}{
		{"stage: null parent", true, doc(knight, nullParent),
			[]string{`objects[1] (sword): Parent: object "sword" is not attached to the root "knight"`}},
		{"stage: no parent", true, doc(knight, visual("sword", 50, 0, 2)),
			[]string{`objects[1] (sword): object "sword" is not attached to the root "knight" (no Parent)`}},
		{"stage: attached to itself", true, doc(knight, kid("sword", 50, "sword", 2)),
			[]string{`objects[1] (sword): Parent: object "sword" is attached to itself`, `objects[1] (sword): Parent: object "sword" is not attached to the root "knight"`}},
		{"level: cycle", false, doc(knight, kid("a", 1, "b", 2), kid("b", 1, "a", 2)),
			[]string{`objects[1] (a): Parent: object "a" is attached to itself`, `objects[2] (b): Parent: object "b" is attached to itself`}},
		{"level: root attached to its own child", false, doc(kid("knight", 0, "sword", 1), sword),
			[]string{`objects[0] (knight): Parent: object "knight" is attached to itself`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{}
			if tt.stage {
				cfg.Stage = &Stage{Grid: 16}
			}
			f := newFixture(t, cfg)
			f.open(doc(knight, sword))
			f.settle()
			f.update()
			err := f.s.Apply([]byte(tt.doc))
			if err == nil {
				t.Fatal("Apply accepted the document")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q\nlacks %q", err, w)
				}
			}
			// Refused before anything changed: the sword is still attached
			// and survives the next hierarchy run.
			f.update()
			if got := f.s.IDs(); len(got) != 2 {
				t.Fatalf("ids %v after the refused Apply", got)
			}
			if !f.e.World().IsAlive(f.entity("sword")) {
				t.Error("sword was deleted")
			}
			if got := f.parent("sword").Entity; got != f.entity("knight") {
				t.Errorf("sword's parent %v, want the knight", got)
			}
		})
	}
}

// A prefab stage refuses to open a file whose parts are not attached, as
// the game would refuse to load it.
func TestStageOpenRefusesUnattached(t *testing.T) {
	f := newFixture(t, Config{Stage: &Stage{Grid: 16}})
	err := f.s.Open([]byte(doc(visual("knight", 0, 0, 1), visual("sword", 50, 0, 2))))
	if err == nil || !strings.Contains(err.Error(), `object "sword" is not attached to the root "knight"`) {
		t.Errorf("Open: %v", err)
	}
}

// A level may hold several unattached objects; only a stage needs a root.
func TestLevelAllowsUnattached(t *testing.T) {
	f := newFixture(t, Config{})
	f.open(doc(visual("a", 0, 0, 1), visual("b", 50, 0, 2)))
}
