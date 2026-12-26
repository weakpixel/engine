package tilecheck

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestFindings(t *testing.T) {
	const small = `{"name":"s","image":"s.png","imagewidth":16,"imageheight":8,"tilewidth":8,"tileheight":8,"tilecount":2,"columns":2}`
	const big = `{"name":"b","image":"b.png","imagewidth":32,"imageheight":16,"tilewidth":16,"tileheight":16,"tilecount":2,"columns":2}`
	world := func(roomX, layers string) string {
		return `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
			"tilesets":[{"id":"small","source":"t/small.tsj"},{"id":"big","source":"t/big.tsj"},{"id":"gone","source":"t/gone.tsj"}],
			"layers":[` + layers + `],
			"rooms":[{"id":"a","position":{"x":` + roomX + `,"y":0},"size":{"x":16,"y":8},"objects":[]}]}`
	}
	tests := []struct {
		name, world string
		want        []string
	}{
		{"fits", world("8", `{"id":"g","kind":"tiles","tilesets":["small"]}`), nil},
		{"big tileset", world("0", `{"id":"g","kind":"tiles","tilesets":["small","big"]}`),
			[]string{`w.world.json: warn: layers[g].tilesets: "big" does not fit: its tiles are 16x16, the world's 8x8`}},
		{"room off the grid", world("4", `{"id":"g","kind":"tiles","tilesets":["small"]}`),
			[]string{`w.world.json: warn: rooms[a].position: 4, 0 is not whole tiles of 8x8`}},
		{"no tile layer", world("4", `{"id":"o","kind":"objects"}`), nil},
		{"a missing tileset is the library's finding", world("0", `{"id":"g","kind":"tiles","tilesets":["gone"]}`), nil},
		{"a broken world is the library's finding", `{`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Findings(fstest.MapFS{
				"w.world.json": {Data: []byte(tt.world)},
				"t/small.tsj":  {Data: []byte(small)},
				"t/big.tsj":    {Data: []byte(big)},
			})
			if err != nil {
				t.Fatal(err)
			}
			var text []string
			for _, f := range got {
				text = append(text, f.String())
			}
			if !slices.Equal(text, tt.want) {
				t.Errorf("findings %q, want %q", text, tt.want)
			}
		})
	}
}
