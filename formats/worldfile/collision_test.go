package worldfile

import (
	"fmt"
	"testing"
)

func TestCheckCollision(t *testing.T) {
	for _, tt := range []struct{ name, layer, want string }{
		{"category", `"collisionCategory": "wall", "oneWay": "up"`, ""},
		{"none", `"name": "Grass"`, ""},
		{"old key", `"collisionLayer": "wall", "oneWay": "up"`, `layers[a].collisionLayer: the key is "collisionCategory" now`},
		{"one-way without a category", `"oneWay": "up"`, "layers[a].oneWay: needs a collisionCategory: without one the tiles block nothing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckCollision(fmt.Appendf(nil, `{"layers": [{"id": "a", %s}]}`, tt.layer))
			if got := fmt.Sprint(err); got != tt.want && !(tt.want == "" && err == nil) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
