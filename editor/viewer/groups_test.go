package viewer

import (
	"encoding/json"
	"slices"
	"testing"
	"testing/fstest"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/weakpixel/engine/editor/toolshell"
	testassets "github.com/weakpixel/engine/testdata/assets"
)

// TestGroups checks the groups of each view tool, in order, and that their
// states are valid. Where a host shows them is the host's choice.
func TestGroups(t *testing.T) {
	lib := testassets.Lib()
	atlas := fstest.MapFS{"hero.atlas.json": {Data: []byte(hash)}, "hero.png": {Data: pngBytes(t, 32, 16)}}
	texture := fstest.MapFS{"box.png": {Data: pngBytes(t, 32, 16)}}
	font := fstest.MapFS{"ui.ttf": {Data: goregular.TTF}}
	tests := []struct {
		name   string
		files  fstest.MapFS
		key    string
		groups []string
	}{
		{"texture", texture, "box.png", []string{"image", "view"}},
		{"atlas", atlas, "hero.atlas.json", []string{"frames", "atlas", "image", "view"}},
		{"font", font, "ui.ttf", []string{"font", "sizes", "view"}},
		{"map", lib, "world-1/level-1.tmj", []string{"map", "layers", "objects", "object", "levels", "view"}},
		{"tileset", lib, "temple/temple.tsj", []string{"tileset", "show", "tile", "view"}},
		{"world", lib, "world-1/world-1.world", []string{"maps", "world", "map", "view"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, v, _, _ := openFiles(t, tt.files, tt.key)
			assertGroups(t, v.State(), tt.groups)
		})
	}
	t.Run("shader", func(t *testing.T) {
		_, v, _, _ := openShader(t, flashKage)
		assertGroups(t, v.State(), []string{"shader", "params", "image", "view"})
	})
}

// assertGroups checks the group ids in order and that the state is valid.
func assertGroups(t *testing.T, p toolshell.State, want []string) {
	t.Helper()
	if err := p.Check(); err != nil {
		t.Fatalf("state: %v", err)
	}
	var got []string
	for _, g := range p.Groups {
		got = append(got, g.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("groups %v, want %v", got, want)
	}
}

func TestAtlasFrameList(t *testing.T) {
	_, v, _ := open(t, fstest.MapFS{"hero.atlas.json": {Data: []byte(hash)}, "hero.png": {Data: pngBytes(t, 32, 16)}}, "hero.atlas.json")
	list, ok := v.State().Find("atlas.frame")
	if !ok || len(list.Items) != 2 || list.Items[1].ID != "1" || list.Items[1].Label != "1 a_first" {
		t.Fatalf("frame collection = %+v", list)
	}
	if err := v.Set("atlas.frame", []byte(`"1"`)); err != nil {
		t.Fatal(err)
	}
	if got := label(t, v, "frame.which"); got != "1 (selected)" {
		t.Errorf("after Set 1 = %q, want frame 1 selected", got)
	}
	// Choosing the selected frame again keeps it, unlike a click.
	if err := v.Set("atlas.frame", []byte(`"1"`)); err != nil {
		t.Fatal(err)
	}
	if got := label(t, v, "frame.which"); got != "1 (selected)" {
		t.Errorf("after Set 1 again = %q", got)
	}
	if err := v.Set("atlas.frame", []byte(`""`)); err != nil {
		t.Fatal(err)
	}
	if got := label(t, v, "frame.which"); got != "click a frame to select it" {
		t.Errorf("after clearing = %q, want no selection", got)
	}
	if err := v.Set("atlas.frame", []byte(`"2"`)); err == nil {
		t.Error("a frame out of range was accepted")
	}
}

func TestWorldMapList(t *testing.T) {
	_, v, _, rec := openFiles(t, testassets.Lib(), "world-1/world-1.world")
	list, ok := v.State().Find("world.map")
	if !ok || len(list.Items) != 2 || list.Items[1].ID != v.inner.(*worldView).maps[1].key {
		t.Fatalf("map collection = %+v", list)
	}
	if err := v.Set("world.map", mustJSON(t, list.Items[1].ID)); err != nil {
		t.Fatal(err)
	}
	if got := label(t, v, "map.which"); got != "1 (selected)" {
		t.Errorf("after Set 2 = %q, want map 1 selected", got)
	}
	if got := opens(rec); len(got) != 0 {
		t.Errorf("selecting by list opened %v", got)
	}
	if err := v.Set("world.map", []byte(`""`)); err != nil {
		t.Fatal(err)
	}
	if got := label(t, v, "map.which"); got == "1 (selected)" || got == "0 (selected)" {
		t.Errorf("after clearing = %q, want no selection", got)
	}
	if err := v.Set("world.map", []byte(`"nope.tmj"`)); err == nil {
		t.Error("a map out of range was accepted")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
