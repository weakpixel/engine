package script

import (
	"encoding/json"

	"strings"
	"testing"

	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/goscript"
)

const paramScript = `package behavior
var Speed = 40.0 // +script:param min=0 max=200 step=5
// Aggro is the range.
// +script:param label="Aggro range"
var Aggro float = 80
var Lives = 3    // +script:param enum=one,two,three
var Name = "bat"
var On bool
var Home Vec2
var Tint = rgba(255, 0, 0, 255)
var shared = 1
func Update(self, dt) {}
`

func TestParamSchema(t *testing.T) {
	te := newTestEngine(t, map[string]string{"p.gs": paramScript})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	en := te.behaviorEntity("p.gs", nil)
	gametest.Step(t, te.e, 3)
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	h := behaviorOf(te, en).File
	ps := te.rt.ScriptParams(h)
	var got []string
	for _, p := range ps {
		s := p.Name + ":" + string(p.Type) + "=" + p.Default.String()
		if p.Min != nil {
			s += " min"
		}
		if p.Max != nil && *p.Max == 200 {
			s += " max"
		}
		if p.Step != nil {
			s += " step"
		}
		if p.Label != "" {
			s += " label=" + p.Label
		}
		if len(p.Enum) > 0 {
			s += " enum=" + strings.Join(p.Enum, "|")
		}
		got = append(got, s)
	}
	want := []string{
		"Speed:float=40 min max step",
		"Aggro:float=80 label=Aggro range",
		"Lives:int=3 enum=one|two|three",
		`Name:string=bat`,
		"On:bool=false",
		"Home:Vec2=Vec2(0, 0)",
		"Tint:Color=#ff0000ff",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("params:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if te.rt.ScriptParams(Load(te.e.Assets().Global(), "other.gs")) != nil {
		t.Fatal("ScriptParams of a script no runner ran is not nil")
	}

	// Overrides by type, from JSON as GOD decodes it.
	byName := map[string]*Param{}
	for i := range ps {
		byName[ps[i].Name] = &ps[i]
	}
	for _, tc := range []struct{ param, json, want, err string }{
		{"Speed", `7`, "7", ""},
		{"Speed", `"x"`, "", `want a number, got "x"`},
		{"Lives", `2`, "2", ""},
		{"Lives", `"three"`, "2", ""},
		{"Lives", `1.5`, "", "want an int, got 1.5"},
		{"Name", `"cat"`, "cat", ""},
		{"Name", `1`, "", "want a string, got 1"},
		{"On", `true`, "true", ""},
		{"On", `0`, "", "want a bool, got 0"},
		{"Home", `{"X":1,"Y":2}`, "Vec2(1, 2)", ""},
		{"Home", `{"X":1}`, "", `want {"X": x, "Y": y}`},
		{"Tint", `"#00ff00ff"`, "#00ff00ff", ""},
		{"Tint", `"green"`, "", `want a color "#rrggbbaa"`},
	} {
		t.Run(tc.param+" "+tc.json, func(t *testing.T) {
			var x any
			if err := json.Unmarshal([]byte(tc.json), &x); err != nil {
				t.Fatal(err)
			}
			v, err := byName[tc.param].convert(x)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil || v.String() != tc.want {
				t.Fatalf("= %s, %v; want %s", v, err, tc.want)
			}
		})
	}
}

func TestParamMarkerErrors(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`var A = 1 // +script:param min=x`, "min=x is not a number"},
		{`var A = "s" // +script:param min=1`, "min= needs an int or float parameter"},
		{`var A = 1.5 // +script:param enum=a,b`, "enum= needs an int parameter"},
		{`var A = 1 // +script:param enum=a,,b`, "enum= has an empty name"},
		{`var A = 1 // +script:param label="x`, "unterminated string"},
		{`var A = 1 // +script:param flag`, `marker argument "flag" is not key=value`},
		{`var A Query`, "type Query is not a parameter type"},
		{`var A = list{}`, "a list default is not a parameter type"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			te := newTestEngine(t, nil)
			m := te.load(t, tc.src)
			_, err := paramsOf(m)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	// Other markers and +script:parameters are not this marker.
	te := newTestEngine(t, nil)
	if _, err := paramsOf(te.load(t, "var A = 1 // +script:parameters x\n// +other a b\nvar B = 2")); err != nil {
		t.Fatal(err)
	}
}

func behaviorOf(te *testEngine, en ecs.Entity) *Behavior { return ecs.GetCompOrNil[Behavior](te.w, en) }

func TestParamSchemaJSON(t *testing.T) {
	te := newTestEngine(t, nil)
	prog, err := goscript.Compile("p.gs", testScript("p.gs", paramScript), te.rt.Env())
	if err != nil {
		t.Fatal(err)
	}
	ps, err := te.rt.ParamsOf(prog)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(ParamSchema(ps))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","nullable":true,"properties":{` +
		`"Aggro":{"type":"number","default":80,"x-editor":{"name":"Aggro range","order":1}},` +
		`"Home":{"type":"object","properties":{"X":{"type":"number"},"Y":{"type":"number"}},"default":{"X":0,"Y":0},"x-editor":{"order":5}},` +
		`"Lives":{"type":"integer","default":3,"x-enum":[{"value":0,"name":"one"},{"value":1,"name":"two"},{"value":2,"name":"three"}],"x-editor":{"order":2}},` +
		`"Name":{"type":"string","default":"bat","x-editor":{"order":3}},` +
		`"On":{"type":"boolean","default":false,"x-editor":{"order":4}},` +
		`"Speed":{"type":"number","default":40,"x-editor":{"min":0,"max":200,"step":5,"order":0}},` +
		`"Tint":{"type":"string","format":"color","default":"#ff0000ff","x-editor":{"order":6}}}}`
	if string(out) != want {
		t.Fatalf("schema:\n%s\nwant\n%s", out, want)
	}
	// The schema validates the overrides it describes.
	if err := ParamSchema(ps).Validate(json.RawMessage(`{"Speed":7,"Home":{"X":1,"Y":2},"Tint":"#00ff00ff","Lives":2}`)); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	// Initializers that touch the world fail instead of changing it.
	bad, err := goscript.Compile("w.gs", testScript("w.gs", "var X = 1\nfunc init() { world.Spawn(comp.test.Tag{}) }"), te.rt.Env())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := te.rt.ParamsOf(bad); err == nil || !strings.Contains(err.Error(), "outside a script call") {
		t.Fatalf("world access at load: %v", err)
	}
	if _, err := te.rt.ParamsOf(nil); err == nil {
		t.Fatal("ParamsOf(nil) did not fail")
	}
}
