package gameconfig

import (
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

const full = `{
  "title": "Mygame",
  "window": { "width": 960, "height": 540 },
  "screen": { "width": 320, "height": 180, "integerScale": true, "zoom": 1.5, "background": "#14121a" },
  "tps": 30,
  "startupScreen": false,
  "input": { "bindings": "global/input/player.bindings.json", "mappings": ["gameplay"], "players": 2 },
  "start": { "world": "start/start.world.json", "runtime/room": "start", "spawn": "door" },
  "screenLayers": [
    { "id": "dialog" },
    { "id": "menus", "effect": { "shader": "global/dim.kage", "params": [1, 2], "blend": "screen", "clear": "#00000080", "sampleBelow": true } }
  ],
  "transitions": [
    { "name": "iris", "shader": "global/iris.kage" },
    { "name": "dissolve", "shader": "global/dissolve.kage", "out": 0, "in": 0.7 }
  ],
  "defaultTransition": "iris",
  "scripts": { "objects": "runtime/camera" },
  "collisionLayers": [{ "name": "wall", "layer": 4 }, { "name": "solid", "layer": 0 }],
  "post": [
    { "name": "bloom", "bloom": { "threshold": 0.8 } },
    { "name": "crt", "shader": "global/crt.kage", "params": [0.35], "off": true, "final": true }
  ]
}
`

func ptr[T any](v T) *T { return &v }

func TestParse(t *testing.T) {
	c, err := Parse("game.json", []byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Pos("title"); got != "game.json:2:3" {
		t.Errorf("Pos(title) = %q", got)
	}
	if got := c.Pos("screen.zoom"); got != "game.json:4:66" {
		t.Errorf("Pos(screen.zoom) = %q", got)
	}
	for _, key := range Keys() {
		if !c.Has(key) {
			t.Errorf("the full sample does not set %s", key)
		}
	}
	if got := c.TransitionPos("dissolve"); got != "game.json:15:5" {
		t.Errorf("TransitionPos(dissolve) = %q", got)
	}
	if got := c.PostPos("crt"); got != "game.json:22:5" {
		t.Errorf("PostPos(crt) = %q", got)
	}
	c.pos = nil
	want := &Config{
		Title:  ptr("Mygame"),
		Window: &Size{960, 540},
		Screen: Screen{
			Size: &Size{320, 180}, IntegerScale: ptr(true), Zoom: ptr(1.5),
			Background: &color.NRGBA{R: 0x14, G: 0x12, B: 0x1a, A: 0xff},
		},
		TPS:           ptr(30),
		StartupScreen: ptr(false),
		Input:         Input{Bindings: ptr("global/input/player.bindings.json"), Mappings: []string{"gameplay"}, Players: ptr(2)},
		Start:         &Start{World: "start/start.world.json", Room: "start", Spawn: "door"},
		ScreenLayers: []ScreenLayer{{ID: "dialog"}, {ID: "menus", Effect: &worldfile.Effect{
			Shader: "global/dim.kage", Params: [4]float32{1, 2}, Blend: "screen", Clear: "#00000080", SampleBelow: true,
		}}},
		CollisionLayers: []CollisionLayer{{Name: "wall", Layer: ptr(4)}, {Name: "solid", Layer: ptr(0)}},
		Transitions: []Transition{
			{Name: "iris", Shader: "global/iris.kage"},
			{Name: "dissolve", Shader: "global/dissolve.kage", Out: ptr(float32(0)), In: ptr(float32(0.7))},
		},
		DefaultTransition: ptr("iris"),
		Scripts:           Scripts{Objects: ptr("runtime/camera")},
		Post: []PostEffect{
			{Name: "bloom", Bloom: &worldfile.Glow{Threshold: 0.8, Strength: 1, Radius: 1}},
			{Name: "crt", Shader: "global/crt.kage", Params: [4]float32{0.35}, Off: true, Final: true},
		},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("Parse = %+v, want %+v", c, want)
	}
}

func TestParseLeavesOutKeysNil(t *testing.T) {
	for _, text := range []string{`{}`, `{"screen": {}, "input": {}, "window": {}}`} {
		c, err := Parse("game.json", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		c.pos = nil
		if !reflect.DeepEqual(c, &Config{}) {
			t.Errorf("%s: %+v, want nothing set", text, c)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, text string
		want       []string
	}{
		{"empty file", "", []string{"game.json:1:1: "}},
		{"syntax", "{\n  \"title\": \"A\",\n}", []string{"game.json:3:1: "}},
		{"cut off", "{\n  \"title\": ", []string{"game.json:2:"}},
		{"not an object", `[]`, []string{"game.json:1:1: want an object"}},
		{"unknown keys", "{\n  \"titel\": \"A\",\n  \"screen\": {\"size\": {\"a\": 1}}\n}", []string{
			`game.json:2:3: unknown key "titel"`, `game.json:3:14: unknown key "screen.size"`}},
		{"repeated", `{"tps": 1, "tps": 2}`, []string{`game.json:1:12: "tps" is set twice`}},
		{"repeated object", `{"window": {}, "window": {}}`, []string{`1:16: "window" is set twice`}},
		{"title type", `{"title": 3}`, []string{"game.json:1:11: title: want a string, got 3"}},
		{"null", `{"title": null}`, []string{"title: want a string, got null"}},
		{"object type", `{"window": 3}`, []string{"1:12: window: want an object"}},
		{"width type", `{"window": {"width": 1.5, "height": 2}}`, []string{"window.width: want a whole number, got 1.5"}},
		{"width alone", `{"window": {"width": 3}}`, []string{"1:13: window.width needs window.height too"}},
		{"height alone", `{"screen": {"height": 3}}`, []string{"screen.height needs screen.width too"}},
		{"size not positive", `{"screen": {"width": 0, "height": -1}}`, []string{"screen.width: 0 is not greater", "screen.height: -1 is not greater"}},
		{"integerScale", `{"screen": {"integerScale": 1}}`, []string{"screen.integerScale: want true or false"}},
		{"zoom", `{"screen": {"zoom": 0}}`, []string{"screen.zoom: 0 is not greater than 0"}},
		{"zoom type", `{"screen": {"zoom": "2"}}`, []string{"screen.zoom: want a number"}},
		{"color name", `{"screen": {"background": "red"}}`, []string{`screen.background: "red" is not a color`}},
		{"color short", `{"screen": {"background": "#fff"}}`, []string{"is not a color"}},
		{"color without hash", `{"screen": {"background": "14121a"}}`, []string{"is not a color"}},
		{"tps", `{"tps": 0}`, []string{"tps: 0 is not greater than 0"}},
		{"startupScreen", `{"startupScreen": "no"}`, []string{"startupScreen: want true or false"}},
		{"bindings", `{"input": {"bindings": ""}}`, []string{"input.bindings: the value is empty"}},
		{"mappings type", `{"input": {"mappings": "gameplay"}}`, []string{"input.mappings: want a list of strings"}},
		{"mapping empty", `{"input": {"mappings": [""]}}`, []string{"input.mappings: a mapping name is empty"}},
		{"players", `{"input": {"players": 9}}`, []string{"input.players: 9 is not in 1..8"}},
		{"world", `{"start": {"world": "a.tmj"}}`, []string{`start.world: "a.tmj" is not a *.world.json file`}},
		{"layers type", `{"screenLayers": {}}`, []string{"1:18: screenLayers: want a list of objects"}},
		{"layers entries", "{\"screenLayers\": [\n{\"id\": \"a\"}, {\"id\": \"a\"},\n{},\n{\"id\": \"b\", \"efect\": {}}, 3,\n{\"id\": \"c\", \"effect\": {\"blend\": \"x\", \"clear\": \"red\"}}]}", []string{
			`2:14: screenLayers: "a" is listed twice`, `3:1: screenLayers: entry 2: "id" is missing`,
			`4:1: screenLayers: entry 3: unknown field "efect"`, "4:27: screenLayers: entry 4: want an object with an id and an effect, got 3",
			`5:1: screenLayers: "c": effect.blend: unknown blend "x"`, `5:1: screenLayers: "c": effect.clear: color "red"`}},
		{"collision layers type", `{"collisionLayers": {"wall": 4}}`, []string{"1:21: collisionLayers: want a list of objects"}},
		{"collision layers entries", "{\"collisionLayers\": [\n{\"name\": \"a\", \"layer\": 1}, {\"name\": \"a\", \"layer\": 1},\n{\"layer\": 2}, {\"name\": \"b\"},\n{\"name\": \"c\", \"layer\": 32}, {\"name\": \"d\", \"layer\": -1}, \"e\", {\"name\": \"f\", \"layer\": \"1\"}]}", []string{
			`2:28: collisionLayers: "a" is listed twice`, `2:28: collisionLayers: "a": layer 1 is "a" already`,
			`3:1: collisionLayers: entry 2: "name" is missing`, `3:15: collisionLayers: "b": "layer" is missing`,
			`4:1: collisionLayers: "c": layer 32 is not in 0..31`, `collisionLayers: "d": layer -1 is not in 0..31`,
			`collisionLayers: entry 6: want an object with a name and a layer, got "e"`, "collisionLayers: entry 7: layer: a string does not fit here"}},
		{"transitions type", `{"transitions": 1}`, []string{"1:17: transitions: want a list of objects"}},
		{"transitions entries", "{\"transitions\": [\n{\"name\": \"a\", \"shader\": \"a.kage\"}, {\"name\": \"a\", \"shader\": \"b.kage\"},\n{\"shader\": \"a.kage\"}, 3,\n{\"name\": \"cut\", \"shader\": \"c.png\", \"out\": -1},\n{\"name\": \"d\", \"in\": \"x\"}, {\"name\": \"e\", \"in\": -2}, {\"name\": \"f\", \"shade\": 1}]}", []string{
			`2:36: transitions: "a" is listed twice`, `3:1: transitions: entry 2: "name" is missing`,
			"3:23: transitions: entry 3: want an object with a name and a shader, got 3",
			`4:1: transitions: "cut" is built in`, `4:1: transitions: "cut": "c.png" is not a shader: want a .kage asset key`,
			`4:1: transitions: "cut": out: -1 is less than 0`, "5:1: transitions: entry 5: in: a string does not fit here",
			`transitions: "e": "shader" is missing`, `transitions: "e": in: -2 is less than 0`, `transitions: entry 7: unknown field "shade"`}},
		{"post type", `{"post": {}}`, []string{"1:10: post: want a list of objects"}},
		{"post entries", "{\"post\": [\n{\"name\": \"a\", \"shader\": \"a.kage\", \"final\": true}, {\"name\": \"a\", \"bloom\": {}},\n{\"bloom\": {\"strength\": -1}}, 3,\n{\"name\": \"b\"}, {\"name\": \"c\", \"shader\": \"c.png\", \"bloom\": {}},\n{\"name\": \"d\", \"shader\": \"d.png\"}, {\"name\": \"e\", \"shader\": \"e.kage\", \"params\": 1},\n{\"name\": \"f\", \"bloom\": {}, \"final\": true}]}", []string{
			`2:1: post: "a": only the last effect can be final`, `post: "a" is listed twice`,
			`3:1: post: entry 2: "name" is missing`, `3:1: post: "": bloom.strength: -1 is not in 0..10`,
			"post: entry 3: want an object with a name and a shader or a bloom, got 3",
			`4:1: post: "b": "shader" or "bloom" is missing`, `post: "c": "shader" and "bloom" are two effects: give each an entry`,
			`5:1: post: "d": "d.png" is not a shader: want a .kage asset key`, "post: entry 7: params: want a list of up to 4 numbers",
			`6:1: post: "f": a bloom cannot be final`}},
		{"default transition", `{"defaultTransition": ""}`, []string{"defaultTransition: the value is empty"}},
		{"object scripts stage", `{"scripts": {"objects": "Simulate"}}`, []string{`scripts.objects: "Simulate" is not one of input, simulate, camera, post, none`}},
		{"object scripts empty", `{"scripts": {"objects": ""}}`, []string{`scripts.objects: "" is not one of`}},
		{"object scripts type", `{"scripts": {"objects": 3}}`, []string{"scripts.objects: want a string, got 3"}},
		{"object scripts custom", `{"scripts": {"objects": "custom"}}`, []string{`scripts.objects: "custom" is not one of`}},
		{"object scripts twice", `{"scripts": {"objects": "post", "objects": "none"}}`, []string{`"scripts.objects" is set twice`}},
		{"scripts type", `{"scripts": "simulate"}`, []string{"scripts: want an object"}},
		{"scripts unknown", `{"scripts": {"object": "post"}}`, []string{`unknown key "scripts.object"`}},
		{"layer types", `{"screenLayers": [{"id": "a", "effect": {"params": "1"}}]}`, []string{"screenLayers: entry 0: effect.params: want a list of up to 4 numbers"}},
		{"too many layers", `{"screenLayers": [` + strings.Repeat(`{},`, 100) + `{}]}`, []string{"101 layers, at most 100"}},
		{"room without world", `{"start": {"runtime/room": "a"}}`, []string{`1:2: start: "world" is missing`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse("game.json", []byte(tt.text))
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v\nwant %q", err, want)
				}
			}
			if n := strings.Count(err.Error(), "\n") + 1; n != len(tt.want) {
				t.Errorf("%d problems, want %d:\n%v", n, len(tt.want), err)
			}
		})
	}
}

// TestObjectScriptsValues: every stage name and "none" parses, and the
// file keeps what it says.
func TestObjectScriptsValues(t *testing.T) {
	for _, v := range ObjectScriptStages {
		t.Run(v, func(t *testing.T) {
			c, err := Parse("game.json", []byte(`{"scripts": {"objects": "`+v+`"}}`))
			if err != nil {
				t.Fatal(err)
			}
			if c.Scripts.Objects == nil || *c.Scripts.Objects != v {
				t.Errorf("Scripts.Objects = %v, want %q", c.Scripts.Objects, v)
			}
		})
	}
}

func TestColorWithAlpha(t *testing.T) {
	c, err := Parse("game.json", []byte(`{"screen": {"background": "#14121A80"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatColor(*c.Screen.Background); got != "#14121a80" {
		t.Errorf("color = %s", got)
	}
}
