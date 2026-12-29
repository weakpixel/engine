package scriptgame

import (
	"strings"
	"testing"
)

func TestParsePost(t *testing.T) {
	list, err := ParsePost([]byte(`[{"name": "crt", "shader": "crt.kage", "params": [1, 2], "off": true}, {"name": "glow", "bloom": {"threshold": 0}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Shader != "crt.kage" || list[0].Params != [4]float32{1, 2} || !list[0].Off {
		t.Fatalf("list %+v", list)
	}
	// Zero is zero in the file, and absent is the default.
	if b := list[1].Bloom; b == nil || b.Threshold == 0 || b.Threshold > 0.001 || b.Strength != 1 {
		t.Errorf("bloom %+v", b)
	}
	if list, err := ParsePost([]byte(`[]`)); err != nil || len(list) != 0 {
		t.Errorf("[] gives %v, %v", list, err)
	}

	tests := []struct {
		name, list string
		want       []string
	}{
		{"nothing", ``, []string{"no list"}},
		{"no JSON", `[`, []string{"JSON"}},
		{"another type", `{"name": "crt"}`, []string{"post"}},
		{"every problem", `[{"name": "crt"}, {"shader": "a.png"}]`, []string{`"shader" or "bloom" is missing`, `"name" is missing`, "a.png"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := ParsePost([]byte(tt.list))
			if err == nil {
				t.Fatalf("no error, list %+v", list)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
		})
	}
}
