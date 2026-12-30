package worldcheck

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestFindings(t *testing.T) {
	world := `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},"script":"caves/lib/setup","layers":[],"tilesets":[],
		"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`
	for _, tt := range []struct{ name, script, want string }{
		{"both", "func Enter(from, spawn string) {}\nfunc Leave(to string) {}", ""},
		{"one", "func Leave(to string) {}", ""},
		{"parameters", "func Enter(from string) {}", "caves/lib/setup/setup.gs: error: line 3: Enter has 1 parameters: the script of a world (caves/caves.world.json) has Enter(from, spawn)"},
		{"neither", "func Start() {}", `caves/caves.world.json: warn: script "caves/lib/setup" has neither Enter(from, spawn) nor Leave(to)`},
		{"does not parse", "func {", ""},
		{"missing", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{"caves/caves.world.json": {Data: []byte(world)}}
			if tt.script != "" {
				fsys["caves/lib/setup/setup.gs"] = &fstest.MapFile{Data: []byte("package setup\n\n" + tt.script + "\n")}
			}
			got, err := Findings(fsys)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" && len(got) > 0 || tt.want != "" && (len(got) != 1 || !strings.Contains(got[0].String(), tt.want)) {
				t.Errorf("findings %v, want %q", got, tt.want)
			}
		})
	}
}
