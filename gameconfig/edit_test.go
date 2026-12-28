package gameconfig

import (
	"strings"
	"testing"
)

func TestSet(t *testing.T) {
	tests := []struct {
		name, text, key string
		value           any
		want            string
	}{
		{"new file", "", "title", "A", "{\n  \"title\": \"A\"\n}\n"},
		{"replace keeps the rest", "{\n\t\"tps\":  30,\n\t\"title\": \"A\"\n}\n", "title", "B & C", "{\n\t\"tps\":  30,\n\t\"title\": \"B & C\"\n}\n"},
		{"replace in an object", `{"screen": {"zoom": 1}}`, "screen.zoom", 2.5, `{"screen": {"zoom": 2.5}}`},
		{"add to an object", `{"start": {"world": "a.world.json"}}`, "start.room", "r1", `{"start": {"world": "a.world.json", "runtime/room": "r1"}}`},
		{"transitions", `{"tps": 30}`, "transitions", []Transition{{Name: "a", Shader: "a.kage"}}, `{"tps": 30, "transitions": [{"name": "a", "shader": "a.kage"}]}`},
		{"layers", `{"tps": 30}`, "screenLayers", []ScreenLayer{{ID: "a"}}, `{"tps": 30, "screenLayers": [{"id": "a"}]}`},
		{"add an object", `{"tps": 30}`, "input.mappings", []string{"a"}, `{"tps": 30, "input": {"mappings": ["a"]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Set([]byte(tt.text), tt.key, tt.value)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestSetErrors(t *testing.T) {
	tests := []struct {
		name, text, key string
		value           any
		want            string
	}{
		{"unknown key", "{}", "titel", "A", `unknown key "titel"`},
		{"object key", "{}", "window", 1, `unknown key "window"`},
		{"wrong type", "{}", "title", 3, "title: want a string"},
		{"bad value", "{}", "window.width", 0, "window.width: 0 is not greater than 0"},
		{"bad world", "{}", "start.world", "x", "start.world"},
		{"bad transitions", "{}", "transitions", []Transition{{Name: "a"}}, `"shader" is missing`},
		{"bad layers", "{}", "screenLayers", []ScreenLayer{{}}, `"id" is missing`},
		{"broken file", "{", "title", "A", "invalid JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Set([]byte(tt.text), tt.key, tt.value); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one with %q", err, tt.want)
			}
		})
	}
}

func TestUnset(t *testing.T) {
	tests := []struct{ name, text, key, want string }{
		{"top key", `{"tps": 30, "title": "A"}`, "title", `{"tps": 30}`},
		{"one of an object", `{"start": {"world": "a.world.json", "runtime/room": "r"}}`, "start.room", `{"start": {"world": "a.world.json"}}`},
		{"last of an object", `{"tps": 30, "screen": {"zoom": 2}}`, "screen.zoom", `{"tps": 30}`},
		{"not set", `{"tps": 30}`, "screen.zoom", `{"tps": 30}`},
		{"empty file", "", "title", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Unset([]byte(tt.text), tt.key)
			if err != nil || string(got) != tt.want {
				t.Errorf("got %s, %v\nwant %s", got, err, tt.want)
			}
		})
	}
	if _, err := Unset([]byte("{}"), "nope"); err == nil {
		t.Error("an unknown key should fail")
	}
}
