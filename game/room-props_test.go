package game

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// propWorld is [mapWorld] with custom properties on the world, the layer b
// and the room m2.
var propWorld = strings.NewReplacer(
	`"tileSize":{"x":8,"y":8},`, `"tileSize":{"x":8,"y":8},"props":{"music":"forest.ogg","chapter":2},`,
	`{"id":"b","kind":"tiles",`, `{"id":"b","props":{"friction":0.8},"kind":"tiles",`,
	`{"id":"m2",`, `{"id":"m2","props":{"music":"cave.ogg","dark":true},`,
).Replace(mapWorld)

func propText(t *testing.T, p worldfile.Props) string {
	t.Helper()
	b, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRoomProps(t *testing.T) {
	files := mapFiles(t)
	files["m.world.json"].Data = []byte(propWorld)
	e := New(Config{InlineAssets: true, NoAudio: true, FS: files})
	defer e.Close()
	loading, err := e.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if loading.Props() != nil || loading.WorldProps() != nil || loading.LayerProps("b") != nil {
		t.Error("a room that has not spawned has properties")
	}
	m, m2 := mustLoadRoom(t, e, "m.world.json", "m"), mustLoadRoom(t, e, "m.world.json", "m2")

	for _, tc := range []struct {
		name string
		got  worldfile.Props
		want string
	}{
		{"inherited", m.Props(), `{"music":"forest.ogg","chapter":2}`},
		{"overridden", m2.Props(), `{"music":"cave.ogg","chapter":2,"dark":true}`},
		{"world", m2.WorldProps(), `{"music":"forest.ogg","chapter":2}`},
		{"layer", m2.LayerProps("b"), `{"friction":0.8}`},
		{"layer without", m2.LayerProps("a"), `{}`},
		{"unknown layer", m2.LayerProps("nope"), `{}`},
	} {
		if got := propText(t, tc.got); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.name, got, tc.want)
		}
	}
	if !raceEnabled {
		if n := testing.AllocsPerRun(100, func() {
			m2.Props().String("music")
			m2.WorldProps().Int("chapter")
			m2.LayerProps("b").Float("friction")
		}); n != 0 {
			t.Errorf("reading properties allocates %v times", n)
		}
	}

	// New text of the world brings new values to the spawned rooms.
	next := strings.Replace(propWorld, `"chapter":2`, `"chapter":3`, 1)
	e.SetWorldData("m.world.json", []byte(strings.Replace(next, `"dark":true`, `"dark":false`, 1)))
	tickUntil(t, e, func() bool { v, _ := m.Props().Int("chapter"); return v == 3 }, func() {})
	if got, want := propText(t, m2.Props()), `{"music":"cave.ogg","chapter":3,"dark":false}`; got != want {
		t.Errorf("after the reload = %s, want %s", got, want)
	}
	e.UnloadRoom(m)
	doc, err := e.LoadDocument("d", []byte(`{"objects":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Props() != nil || doc.LayerProps("b") != nil {
		t.Error("a document has properties")
	}
}
