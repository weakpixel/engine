package worldfile

import (
	"encoding/json"
	"strings"
	"testing"
)

// world is the two-room example of doc/guide/engine/worlds.md plus a prefab
// placement and a data-only collision layer.
const world = `{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "start",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [
    { "id": "background", "name": "Background" },
    { "id": "actors", "name": "Actors", "ySort": true },
    { "id": "foreground", "name": "Foreground",
      "effect": { "shader": "shaders/heat-haze.kage", "params": [1, 0, 0, 0], "sampleBelow": true } }
  ],
  "tilesets": [ { "id": "terrain", "source": "tiles/terrain.tsj" } ],
  "editor": { "defaultLayer": "actors" },
  "rooms": [
    {
      "id": "start",
      "name": "Start",
      "position": { "x": 0, "y": 0 },
      "size": { "x": 640, "y": 360 },
      "mapLayers": [
        { "kind": "image", "id": "sky", "layer": "background", "image": "bg/sky.png",
          "repeatX": true, "parallax": { "x": 0.2, "y": 1 } },
        { "kind": "tiles", "id": "ground", "layer": "background", "sublayer": 2, "tileset": "terrain",
          "cellOrigin": { "x": 0, "y": 21 }, "width": 4, "height": 1,
          "tiles": [0, null, 2, { "id": 3, "flip": ["horizontal", "diagonal"] }] },
        { "kind": "tiles", "id": "walls", "tileset": "terrain", "collisionLayer": "wall",
          "cellOrigin": { "x": 0, "y": 22 }, "width": 4, "height": 1, "tiles": [5, 5, 5, 5] }
      ],
      "objects": [
        { "id": "player", "layer": "actors", "components": { "Sprite": { "Layer": 0 } } },
        { "id": "chest", "layer": "actors", "prefab": "prefabs/chest.prefab.json", "components": {} },
        { "id": "to-loft", "components": { "RoomExit": { "Target": "loft" } } }
      ]
    },
    {
      "id": "loft",
      "position": { "x": 640, "y": -360 },
      "size": { "x": 320, "y": 360 },
      "mapLayers": [],
      "objects": [ { "id": "from-start", "components": { "SpawnPoint": { "Name": "from-start" } } } ]
    }
  ]
}`

func TestDecodeExample(t *testing.T) {
	f, err := Decode([]byte(world))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Forest" || f.TileSize != (Point{16, 16}) || len(f.Layers) != 3 || len(f.Rooms) != 2 {
		t.Fatalf("header = %+v", f)
	}
	if !f.Layers[1].YSort || f.Layers[2].Effect == nil || !f.Layers[2].Effect.SampleBelow {
		t.Fatalf("layers = %+v", f.Layers)
	}
	if i, ok := f.LayerIndex("foreground"); !ok || i != 2 {
		t.Fatalf("LayerIndex = %d, %v", i, ok)
	}
	if f.Rooms[1].Position != (Vec{640, -360}) || f.Rooms[1].Size != (Vec{320, 360}) {
		t.Fatalf("room header = %+v", f.Rooms[1])
	}

	r, err := f.Room("")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "start" || len(r.MapLayers) != 3 || len(r.Objects) != 3 {
		t.Fatalf("room = %+v", r)
	}
	sky, ground, walls := r.MapLayers[0], r.MapLayers[1], r.MapLayers[2]
	if sky.Kind != KindImage || !sky.RepeatX || sky.ParallaxOr1() != (Vec{0.2, 1}) || sky.OpacityOr1() != 1 || !sky.IsVisible() {
		t.Fatalf("sky = %+v", sky)
	}
	want := []Tile{{ID: 0}, {Empty: true}, {ID: 2}, {ID: 3, Flip: FlipHorizontal | FlipDiagonal}}
	for i, w := range want {
		if ground.Tiles[i] != w {
			t.Errorf("tiles[%d] = %+v, want %+v", i, ground.Tiles[i], w)
		}
	}
	if ground.Sublayer != 2 || ground.CellOrigin != (Point{0, 21}) {
		t.Fatalf("ground = %+v", ground)
	}
	if walls.Layer != "" || walls.CollisionLayer != "wall" {
		t.Fatalf("walls = %+v", walls)
	}
	chest := r.Objects[1]
	if chest.ID != "chest" || chest.Layer != "actors" || chest.Prefab != "prefabs/chest.prefab.json" {
		t.Fatalf("chest = %+v", chest)
	}
	if strings.Contains(string(chest.Record), "layer") {
		t.Fatalf("record keeps layer: %s", chest.Record)
	}

	var doc struct {
		Objects []map[string]json.RawMessage `json:"objects"`
	}
	if err := json.Unmarshal(r.Document(), &doc); err != nil {
		t.Fatalf("Document: %v\n%s", err, r.Document())
	}
	if len(doc.Objects) != 3 || string(doc.Objects[2]["id"]) != `"to-loft"` {
		t.Fatalf("Document = %s", r.Document())
	}
	if err := Validate([]byte(world)); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestDecodeRoom(t *testing.T) {
	f, r, err := DecodeRoom([]byte(world), "loft")
	if err != nil {
		t.Fatal(err)
	}
	if f.DefaultRoom != "start" || r.ID != "loft" || len(r.Objects) != 1 {
		t.Fatalf("room = %+v", r)
	}
	if _, _, err := DecodeRoom([]byte(world), "attic"); err == nil || !strings.Contains(err.Error(), `rooms: unknown room "attic"`) {
		t.Fatalf("unknown room: %v", err)
	}
}

func TestTileMarshalRoundTrip(t *testing.T) {
	tiles := []Tile{{Empty: true}, {ID: 7}, {ID: 1, Flip: FlipVertical}, {ID: 2, Flip: FlipHorizontal | FlipVertical | FlipDiagonal}}
	data, err := json.Marshal(tiles)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[null,7,{"id":1,"flip":["vertical"]},{"id":2,"flip":["horizontal","vertical","diagonal"]}]`; string(data) != want {
		t.Fatalf("Marshal = %s, want %s", data, want)
	}
	var back []Tile
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	for i := range tiles {
		if back[i] != tiles[i] {
			t.Errorf("tile %d = %+v, want %+v", i, back[i], tiles[i])
		}
	}
}

func TestParseColor(t *testing.T) {
	tests := []struct {
		in   string
		want Color
		err  bool
	}{
		{"", Color{}, false},
		{"#ff8000", Color{255, 128, 0, 255}, false},
		{"#FF800040", Color{255, 128, 0, 64}, false},
		{"ff8000", Color{}, true},
		{"#ff80", Color{}, true},
		{"#gg8000", Color{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseColor(tt.in)
			if (err != nil) != tt.err || got != tt.want {
				t.Fatalf("ParseColor(%q) = %v, %v", tt.in, got, err)
			}
		})
	}
}

// TestValidateErrors breaks the example one way per case and checks the
// error names the JSON path.
func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     []string
	}{
		{"format", `"weakpixel.world"`, `"tiled"`, []string{`format: want "weakpixel.world", got "tiled"`}},
		{"version", `"version": 0`, `"version": 2`, []string{"version: want 0, got 2"}},
		{"tile size", `"tileSize": { "x": 16, "y": 16 }`, `"tileSize": { "x": 0, "y": 16 }`, []string{"tileSize: must be positive"}},
		{"duplicate layer", `{ "id": "actors", "name": "Actors"`, `{ "id": "background", "name": "Actors"`, []string{"layers[background]: duplicate id"}},
		{"missing layer id", `{ "id": "background", "name": "Background" }`, `{ "name": "Background" }`, []string{"layers[0].id: missing"}},
		{"bad blend", `"sampleBelow": true }`, `"sampleBelow": true, "blend": "overlay", "clear": "red" }`, []string{
			`layers[foreground].effect.blend: unknown blend "overlay"`, `layers[foreground].effect.clear: color "red"`}},
		{"duplicate tileset", `"tilesets": [ { "id": "terrain", "source": "tiles/terrain.tsj" } ]`,
			`"tilesets": [ { "id": "terrain", "source": "a.tsj" }, { "id": "terrain" } ]`, []string{"tilesets[terrain]: duplicate id"}},
		{"no default room", `"defaultRoom": "start",`, ``, []string{"defaultRoom: missing"}},
		{"unknown default room", `"defaultRoom": "start"`, `"defaultRoom": "attic"`, []string{`defaultRoom: unknown room "attic"`}},
		{"duplicate room", `"id": "loft"`, `"id": "start"`, []string{"rooms[start]: duplicate id"}},
		{"unknown object layer", `{ "id": "player", "layer": "actors"`, `{ "id": "player", "layer": "actor"`, []string{
			`rooms[start].objects[player].layer: unknown layer "actor"`}},
		{"duplicate object", `{ "id": "chest"`, `{ "id": "player"`, []string{"rooms[start].objects[player]: duplicate id"}},
		{"object layer not a string", `{ "id": "player", "layer": "actors"`, `{ "id": "player", "layer": 3`, []string{
			"rooms[start].objects[player]: layer: not a string"}},
		{"unknown map layer band", `"id": "sky", "layer": "background"`, `"id": "sky", "layer": "sky"`, []string{
			`rooms[start].mapLayers[sky].layer: unknown layer "sky"`}},
		{"sublayer", `"sublayer": 2`, `"sublayer": 100`, []string{"rooms[start].mapLayers[ground].sublayer: 100 outside 0..99"}},
		{"unknown kind", `"kind": "image"`, `"kind": "objects"`, []string{`rooms[start].mapLayers[sky].kind: unknown kind "objects"`}},
		{"duplicate map layer", `"id": "walls"`, `"id": "ground"`, []string{"rooms[start].mapLayers[ground]: duplicate id"}},
		{"unknown tileset", `"id": "walls", "tileset": "terrain"`, `"id": "walls", "tileset": "rock"`, []string{
			`rooms[start].mapLayers[walls].tileset: unknown tileset "rock"`}},
		{"tiles length", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, 5, 5]`, []string{
			"rooms[start].mapLayers[walls].tiles: 3 entries, want width*height = 4"}},
		{"bad flip", `"flip": ["horizontal", "diagonal"]`, `"flip": ["sideways"]`, []string{
			`rooms[start].mapLayers[ground].tiles[3]: unknown flip "sideways"`}},
		{"negative tile", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, -1, 5, 5]`, []string{
			"rooms[start].mapLayers[walls].tiles[1]: negative tile id -1"}},
		{"tile not a number", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, "a", 5, 5]`, []string{
			`rooms[start].mapLayers[walls].tiles[1]: not a tile id: "a"`}},
		{"image collides", `"repeatX": true,`, `"repeatX": true, "collisionLayer": "wall",`, []string{
			"rooms[start].mapLayers[sky].collisionLayer: only tile layers collide"}},
		{"room size", `"size": { "x": 320, "y": 360 }`, `"size": { "x": 0, "y": 360 }`, []string{"rooms[loft].size: must be positive"}},
		{"opacity", `"repeatX": true,`, `"repeatX": true, "opacity": 2,`, []string{"rooms[start].mapLayers[sky].opacity: 2 outside 0..1"}},
		{"tint", `"repeatX": true,`, `"repeatX": true, "tint": "#12",`, []string{"rooms[start].mapLayers[sky].tint: color"}},
		{"several at once", `"id": "sky", "layer": "background"`, `"id": "sky", "layer": "sky", "sublayer": -1`, []string{
			`rooms[start].mapLayers[sky].layer: unknown layer "sky"`, "rooms[start].mapLayers[sky].sublayer: -1 outside 0..99"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(world, tt.old) {
				t.Fatalf("example has no %q", tt.old)
			}
			doc := strings.Replace(world, tt.old, tt.new, 1)
			err := Validate([]byte(doc))
			if err == nil {
				t.Fatal("Validate: no error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q\nmissing %q", err, w)
				}
			}
		})
	}
}

func TestTooManyLayers(t *testing.T) {
	var b strings.Builder
	for i := range MaxLayers + 1 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"id":"l` + string(rune('a'+i%26)) + string(rune('a'+i/26)) + `"}`)
	}
	doc := strings.Replace(world, `{ "id": "background", "name": "Background" },`, b.String()+",", 1)
	_, err := Decode([]byte(doc))
	if err == nil || !strings.Contains(err.Error(), "layers: 103 layers, at most 100") {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeSyntax(t *testing.T) {
	for _, doc := range []string{`{`, `{"format": 1}`, world + ` {}`} {
		if _, err := Decode([]byte(doc)); err == nil || !strings.HasPrefix(err.Error(), "worldfile: ") {
			t.Errorf("Decode(%.20q) = %v", doc, err)
		}
	}
}

func TestDepPath(t *testing.T) {
	tests := []struct{ world, key, want string }{
		{"forest.world.json", "t.tsj", "t.tsj"},
		{"w/forest.world.json", "tiles/t.tsj", "../tiles/t.tsj"},
		{"a/b/forest.world.json", "a/t.tsj", "../../a/t.tsj"},
	}
	for _, tt := range tests {
		if got := DepPath(tt.world, tt.key); got != tt.want {
			t.Errorf("DepPath(%q, %q) = %q, want %q", tt.world, tt.key, got, tt.want)
		}
	}
}
