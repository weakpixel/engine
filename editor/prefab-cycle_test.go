package editor

import (
	"strings"
	"testing"
	"testing/fstest"
)

// In the stage of a.prefab.json, a document holding an instance of a, or
// of b (which nests a), is refused and the stage stays as it was; an
// unrelated prefab applies. A document takes all of them.
func TestStageRefusesPrefabCycle(t *testing.T) {
	plain := doc(visual("x", 0, 0, 1))
	files := func() fstest.MapFS {
		fs := testFiles(t)
		fs["a.prefab.json"] = &fstest.MapFile{Data: []byte(plain)}
		fs["b.prefab.json"] = &fstest.MapFile{Data: []byte(doc(visual("b", 0, 0, 1), `{"id":"inner","runtime/prefab":"a.prefab.json","components":{"Parent":{"Entity":"b"}}}`))}
		fs["c.prefab.json"] = &fstest.MapFile{Data: []byte(plain)}
		return fs
	}
	root := visual("a", 0, 0, 1)
	inst := func(id, key string) string {
		return `{"id":"` + id + `","runtime/prefab":"` + key + `","components":{"Parent":{"Entity":"a"}}}`
	}
	tests := []struct {
		name, key, want string
	}{
		{"itself", "a.prefab.json", `objects[1] (i): prefab "a.prefab.json" is the prefab being edited`},
		{"nesting it", "b.prefab.json", `objects[1] (i): prefab "b.prefab.json" is built from "a.prefab.json"`},
		{"unrelated", "c.prefab.json", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixtureFS(t, Config{Path: "a.prefab.json", Stage: &Stage{}}, files())
			f.open(doc(root))
			f.settle()
			err := f.s.Apply([]byte(doc(root, inst("i", tt.key))))
			if err == nil && f.s.Pending() {
				err = f.waitApplied()
			}
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("Apply: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("Apply: %v, want %q", err, tt.want)
			case tt.want != "" && len(f.s.IDs()) != 1:
				t.Errorf("ids %v after the refused document", f.s.IDs())
			}
		})
	}

	f := newFixtureFS(t, Config{Path: "world.prefab.json"}, files())
	f.open(doc(root))
	if err := f.s.Apply([]byte(doc(root, inst("i", "b.prefab.json")))); err != nil {
		t.Fatal(err)
	}
	if err := f.waitApplied(); err != nil {
		t.Errorf("level: %v", err)
	}
}
