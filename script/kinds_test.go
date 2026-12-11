package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
)

func TestLibraryOf(t *testing.T) {
	tests := []struct {
		path  string
		name  string
		inLib bool
	}{
		{"global/lib/combat/combat.gs", "combat", true},
		{"lib/combat/combat.gs", "combat", true},
		{"global/lib/combat.gs", "", true},
		{"global/lib/combat/ai/x.gs", "", true},
		{"global/scripts/lib/x/y.gs", "", false},
		{"global/scripts/golem.gs", "", false},
		{"golem.gs", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			name, inLib := LibraryOf(tt.path)
			if name != tt.name || inLib != tt.inLib {
				t.Fatalf("LibraryOf = %q, %v; want %q, %v", name, inLib, tt.name, tt.inLib)
			}
		})
	}
}

func TestCheckFileKind(t *testing.T) {
	tests := []struct {
		path, pkg, want string
	}{
		{"forest/golem.gs", PackageBehavior, ""},
		{"forest/spawner.gs", PackageSystem, ""},
		{"global/lib/combat/combat.gs", "combat", ""},
		{"forest/golem.gs", "combat", "a script starts with package behavior or package system; a library goes in <package>/lib/combat/"},
		{"global/lib/combat/combat.gs", "loot", "a file of library combat starts with package combat"},
		{"global/lib/combat/combat.gs", PackageBehavior, "behaviors and systems do not belong in a library folder"},
		{"global/lib/combat.gs", "combat", "a library folder holds one folder per library"},
	}
	for _, tt := range tests {
		t.Run(tt.path+" "+tt.pkg, func(t *testing.T) {
			err := checkFileKind(tt.path, tt.pkg)
			switch {
			case tt.want == "" && err != nil:
				t.Fatal(err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestScriptKindsInUse(t *testing.T) {
	te := newTestEngine(t, map[string]string{
		"b.gs":   "package behavior\nfunc Update(self, dt) {}",
		"s.gs":   "package system\nfunc Update(dt) {}",
		"lib.gs": "package combat\nfunc Damage() {}",
	})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	te.e.AddRunner(game.StageSimulate, "b.gs", System("b.gs"))
	te.e.AddRunner(game.StageSimulate, "lib.gs", System("lib.gs"))
	te.behaviorEntity("s.gs", nil)
	gametest.StepUntil(t, te.e, 20, "three errors", func() bool { return len(te.errors) >= 3 })
	var all strings.Builder
	for _, err := range te.errors {
		all.WriteString(err.Error() + "\n")
	}
	for _, want := range []string{
		"b.gs: package behavior: a script system starts with package system",
		"s.gs: package system: a behavior starts with package behavior",
		"lib.gs: package combat: a script starts with package behavior or package system",
	} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("errors lack %q:\n%s", want, all.String())
		}
	}
}
