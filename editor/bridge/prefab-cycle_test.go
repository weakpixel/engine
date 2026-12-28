package bridge

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/editor"
)

// TestStageRefusesPrefabCycle: in the stage of a.prefab.json, creating or
// dropping an instance of a itself, or of b (which nests a), sends an
// error and no object; an unrelated prefab is created. In a document all of
// them are.
func TestStageRefusesPrefabCycle(t *testing.T) {
	plain := `{"objects":[{"id":"x","components":{"Transform":{}}}]}`
	files := fstest.MapFS{
		"a.prefab.json": {Data: []byte(plain)},
		"b.prefab.json": {Data: []byte(`{"objects":[{"id":"b","components":{"Transform":{}}},{"id":"inner","runtime/prefab":"a.prefab.json","components":{"Parent":{"Entity":"b"}}}]}`)},
		"c.prefab.json": {Data: []byte(plain)},
	}
	stage := newFixtureConfig(t, editor.Config{Path: "a.prefab.json", Stage: &editor.Stage{}}, files)
	stage.recv(documentMsg(visual("a", 0, 0)))
	tests := []struct {
		name, msg, want string
	}{
		{"create itself", `{"type":"create","runtime/prefab":"a.prefab.json"}`, "cannot hold an instance of itself"},
		{"drop itself", `{"type":"drop","path":"a.prefab.json","x":5,"y":5}`, "cannot hold an instance of itself"},
		{"create a prefab nesting it", `{"type":"create","runtime/prefab":"b.prefab.json"}`, `prefab "b.prefab.json" is built from "a.prefab.json"`},
		{"drop a prefab nesting it", `{"type":"drop","path":"b.prefab.json","x":5,"y":5}`, "would make a prefab cycle"},
		{"unrelated", `{"type":"create","runtime/prefab":"c.prefab.json"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stage.recv(tt.msg)
			created, errs := stage.host.take("create"), stage.host.take("error")
			if tt.want == "" {
				if len(created) != 1 || len(errs) != 0 {
					t.Fatalf("create %v, errors %v", created, errs)
				}
				return
			}
			if len(created) != 0 || len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), tt.want) {
				t.Fatalf("create %v, errors %v; want an error with %q", created, errs, tt.want)
			}
		})
	}

	level := newFixtureFiles(t, files)
	level.recv(documentMsg(visual("a", 0, 0)))
	level.recv(`{"type":"create","runtime/prefab":"b.prefab.json"}`)
	if created := level.host.take("create"); len(created) != 1 {
		t.Errorf("level: create %v, errors %v", created, level.host.take("error"))
	}
}
