package script

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
)

const refScript = `package behavior
var Target Entity // +script:param label="Follow"
var Next Script
var Speed = 2.0
func Spawn(self) {
	print(Target == nil, Next == nil, Next == self.Script.File)
	if Target != nil {
		print(Target.test.Health.HP)
	}
}
`

func TestEntityAndAssetParams(t *testing.T) {
	te := newTestEngine(t, map[string]string{"r.gs": refScript})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	target := te.w.NewEntity(tHealth{HP: 7})
	te.w.NewEntity(Behavior{
		File:   Load(te.e.Assets().Global(), "r.gs"),
		Params: map[string]any{"Next": "r.gs"},
		Refs:   map[string]ecs.Entity{"Target": target},
	})
	te.behaviorEntity("r.gs", nil) // both nil
	gametest.Step(t, te.e, 3)
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	if got, want := te.out.String(), "false false true\n7\ntrue true false\n"; got != want {
		t.Fatalf("output %q, want %q", got, want)
	}
}

func TestEntityAndAssetParamErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params map[string]any
		refs   map[string]ecs.Entity
		want   string
	}{
		{"entity in Params", map[string]any{"Target": "x"}, nil, "override Target: an Entity parameter is set in Refs, not Params"},
		{"empty key", map[string]any{"Next": ""}, nil, `override Next: want an asset key, got ""`},
		{"number key", map[string]any{"Next": 3.0}, nil, "override Next: want an asset key, got 3"},
		{"ref to a number", nil, map[string]ecs.Entity{"Speed": {ID: 1}}, "reference Speed: the parameter is a float, not an Entity"},
		{"unknown ref", nil, map[string]ecs.Entity{"Who": {ID: 1}}, "reference Who: the script has no parameter Who"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			te := newTestEngine(t, map[string]string{"r.gs": refScript})
			te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
			te.w.NewEntity(Behavior{File: Load(te.e.Assets().Global(), "r.gs"), Params: tc.params, Refs: tc.refs})
			gametest.Step(t, te.e, 3)
			if len(te.errors) != 1 || !strings.Contains(te.errors[0].Error(), tc.want) {
				t.Fatalf("errors %v, want %q", te.errors, tc.want)
			}
			if !strings.HasPrefix(te.out.String(), "true true false\n") {
				t.Errorf("a bad override did not keep the default: %q", te.out.String())
			}
		})
	}
}

func TestRefAndAssetSchema(t *testing.T) {
	te := newTestEngine(t, nil)
	ps, err := paramsOf(te.load(t, refScript))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		got  any
		want string
	}{
		{"params", ParamSchema(ps), `{"type":"object","nullable":true,"properties":{` +
			`"Next":{"type":"string","format":"asset","x-asset":"runtime/script","x-editor":{"order":1}},` +
			`"Speed":{"type":"number","default":2,"x-editor":{"order":2}}}}`},
		{"refs", RefSchema(ps), `{"type":"object","nullable":true,"properties":{` +
			`"Target":{"type":"string","format":"entity","nullable":true,"x-editor":{"name":"Follow","order":0}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.got)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != tc.want {
				t.Fatalf("schema\n%s\nwant\n%s", b, tc.want)
			}
		})
	}
}
