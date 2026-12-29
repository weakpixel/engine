package gameconfig

import "testing"

func TestCompare(t *testing.T) {
	const crt = `{"name": "crt", "shader": "crt.kage", "params": [1, 2]}`
	const bloom = `{"name": "glow", "bloom": {"strength": 2}}`
	tests := []struct {
		name, old, new string
		want           Change
	}{
		{"the same", `{"title": "A", "post": [` + crt + `]}`, `{"title": "A", "post": [` + crt + `]}`, ChangeNone},
		{"formatting and order", `{"title": "A", "post": [` + bloom + `], "window": {"width": 2, "height": 1}}`,
			"{\n\t\"window\": {\"height\": 1, \"width\": 2},\n\t\"post\": [" + bloom + "],\n\t\"title\": \"A\"}", ChangeNone},
		{"an empty list is no list", `{}`, `{"post": []}`, ChangeNone},
		{"default written out", `{"post": [{"name": "glow", "bloom": {}}]}`, `{"post": [{"name": "glow", "bloom": {"strength": 1}}]}`, ChangeNone},
		{"added", `{"post": [` + crt + `]}`, `{"post": [` + crt + `, ` + bloom + `]}`, ChangePost},
		{"removed with the key", `{"title": "A", "post": [` + crt + `]}`, `{"title": "A"}`, ChangePost},
		{"order", `{"post": [` + crt + `, ` + bloom + `]}`, `{"post": [` + bloom + `, ` + crt + `]}`, ChangePost},
		{"bloom value", `{"post": [` + bloom + `]}`, `{"post": [{"name": "glow", "bloom": {"strength": 3}}]}`, ChangePost},
		{"title", `{"title": "A"}`, `{"title": "B"}`, ChangeOther},
		{"title and post", `{"title": "A"}`, `{"title": "B", "post": [` + crt + `]}`, ChangeOther},
		{"a layer's effect", `{"screenLayers": [{"id": "ui"}]}`, `{"screenLayers": [{"id": "ui", "effect": {"glow": {}}}]}`, ChangeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parse := func(text string) *Config {
				c, err := Parse(FileName, []byte(text))
				if err != nil {
					t.Fatal(err)
				}
				return c
			}
			a, b := parse(tt.old), parse(tt.new)
			if got := Compare(a, b); got != tt.want {
				t.Errorf("Compare = %d, want %d", got, tt.want)
			}
			if got := Compare(b, a); got != tt.want {
				t.Errorf("the other way round = %d, want %d", got, tt.want)
			}
		})
	}
}
