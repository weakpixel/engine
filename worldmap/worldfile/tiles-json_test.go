package worldfile

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestRoomLayerTiles: the reader of the cells gives what the JSON decoder
// gives for the same list.
func TestRoomLayerTiles(t *testing.T) {
	for _, src := range []string{
		`null`, `[]`, ` [ ] `, `[0]`, `[1,null,23]`, "[ 1 ,\n\tnull , 23 ]", `[-1]`, `[1.5]`, `[1e2]`, `[123456789012]`,
		`[{"id":3}]`, `[{"set":"a]},b","id":3,"flip":["horizontal","diagonal"]},7]`, `[{"set":"a\"b","id":1}, 2]`,
		`[{"flip":["up"],"id":1}]`, `[{}]`, `["x,y"]`, `[[1,2],3]`, `[true]`,
	} {
		var want []Tile
		if err := json.Unmarshal([]byte(src), &want); err != nil {
			t.Fatal(err)
		}
		var got RoomLayer
		if err := json.Unmarshal([]byte(`{"width":2,"height":1,"tiles":`+src+`}`), &got); err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got.Width != 2 || len(got.Tiles) != len(want) || len(want) > 0 && !reflect.DeepEqual(got.Tiles, want) {
			t.Errorf("%s = %+v, want %+v", src, got.Tiles, want)
		}
	}
	for _, src := range []string{`5`, `{"a":1}`, `"x"`} {
		var got RoomLayer
		if err := json.Unmarshal([]byte(`{"tiles":`+src+`}`), &got); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
	var none RoomLayer
	if err := json.Unmarshal([]byte(`{"image":"a.png"}`), &none); err != nil || none.Image != "a.png" || none.Tiles != nil {
		t.Errorf("a layer without cells: %+v, %v", none, err)
	}
}

func BenchmarkRoomLayerTiles(b *testing.B) {
	data := []byte(`{"width":128,"height":128,"tiles":[` + strings.TrimSuffix(strings.Repeat("12,", 128*128), ",") + `]}`)
	for b.Loop() {
		var l RoomLayer
		if err := json.Unmarshal(data, &l); err != nil {
			b.Fatal(err)
		}
	}
}
