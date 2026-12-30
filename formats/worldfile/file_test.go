package worldfile

import (
	"encoding/json"
	"strings"
	"testing"
)

// world is the two-room example of doc/guide/engine/worlds.md plus a prefab
// placement, a cell of a second tileset and a data-only collision layer.
const world = `{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "start",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [
    { "id": "sky", "kind": "image", "name": "Sky", "image": "bg/sky.png",
      "repeatX": true, "parallax": { "x": 0.2, "y": 1 } },
    { "id": "ground", "kind": "tiles", "name": "Ground", "tilesets": ["terrain", "cave"] },
    { "id": "walls", "kind": "tiles", "tilesets": ["terrain"], "collisionLayer": "wall", "dataOnly": true },
    { "id": "actors", "kind": "objects", "name": "Actors", "ySort": true },
    { "id": "foreground", "kind": "objects", "name": "Foreground",
      "effect": { "shader": "shaders/heat-haze.kage", "params": [1, 0, 0, 0], "sampleBelow": true } }
  ],
  "tilesets": [ { "id": "terrain", "source": "tiles/terrain.tsj" }, { "id": "cave", "source": "tiles/cave.tsj" } ],
  "editor": { "defaultLayer": "actors" },
  "rooms": [
    {
      "id": "start",
      "name": "Start",
      "position": { "x": 0, "y": 0 },
      "size": { "x": 640, "y": 360 },
      "layers": {
        "ground": { "cellOrigin": { "x": 0, "y": 21 }, "width": 4, "height": 1,
          "tiles": [0, null, { "set": "cave", "id": 2 }, { "id": 3, "flip": ["horizontal", "diagonal"] }] },
        "walls": { "cellOrigin": { "x": 0, "y": 22 }, "width": 4, "height": 1, "tiles": [5, 5, 5, 5] }
      },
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
      "layers": { "sky": { "image": "bg/loft.png" } },
      "objects": [ { "id": "from-start", "components": { "SpawnPoint": { "Name": "from-start" } } } ]
    }
  ]
}`

func TestDecodeExample(t *testing.T) {
	f, err := Decode([]byte(world))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Forest" || f.TileSize != (Point{16, 16}) || len(f.Layers) != 5 || len(f.Rooms) != 2 {
		t.Fatalf("header = %+v", f)
	}
	if !f.Layers[3].YSort || f.Layers[4].Effect == nil || !f.Layers[4].Effect.SampleBelow {
		t.Fatalf("layers = %+v", f.Layers)
	}
	if i, ok := f.LayerIndex("foreground"); !ok || i != 4 {
		t.Fatalf("LayerIndex = %d, %v", i, ok)
	}
	if ml := f.MapLayers(); len(ml) != 3 || ml[0].ID != "sky" || ml[2].ID != "walls" {
		t.Fatalf("MapLayers = %+v", ml)
	}
	if f.Rooms[1].Position != (Vec{640, -360}) || f.Rooms[1].Size != (Vec{320, 360}) {
		t.Fatalf("room header = %+v", f.Rooms[1])
	}
	sky, groundL, walls := &f.Layers[0], &f.Layers[1], &f.Layers[2]
	if sky.Kind != KindImage || !sky.RepeatX || sky.ParallaxOr1() != (Vec{0.2, 1}) || sky.OpacityOr1() != 1 || !sky.IsVisible() {
		t.Fatalf("sky = %+v", sky)
	}
	if !walls.DataOnly || walls.CollisionLayer != "wall" || walls.InMap() != true || f.Layers[3].InMap() {
		t.Fatalf("walls = %+v", walls)
	}

	r, err := f.Room("")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "start" || len(r.Layers) != 2 || len(r.Objects) != 3 {
		t.Fatalf("room = %+v", r)
	}
	ground := r.Layers["ground"]
	want := []Tile{{ID: 0}, {Empty: true}, {Set: "cave", ID: 2}, {ID: 3, Flip: FlipHorizontal | FlipDiagonal}}
	for i, w := range want {
		if ground.Tiles[i] != w {
			t.Errorf("tiles[%d] = %+v, want %+v", i, ground.Tiles[i], w)
		}
	}
	if ground.CellOrigin != (Point{0, 21}) {
		t.Fatalf("ground = %+v", ground)
	}
	if groundL.TilesetOf(ground.Tiles[0]) != "terrain" || groundL.TilesetOf(ground.Tiles[2]) != "cave" {
		t.Fatal("TilesetOf")
	}
	if r.ImageOf(sky) != "bg/sky.png" {
		t.Fatalf("ImageOf(start) = %q", r.ImageOf(sky))
	}
	if _, loft, _ := DecodeRoom([]byte(world), "loft"); loft.ImageOf(sky) != "bg/loft.png" {
		t.Fatalf("ImageOf(loft) = %q", loft.ImageOf(sky))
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
	tiles := []Tile{{Empty: true}, {ID: 7}, {ID: 1, Flip: FlipVertical}, {ID: 2, Flip: FlipHorizontal | FlipVertical | FlipDiagonal},
		{Set: "cave", ID: 4}, {Set: "cave", ID: 5, Flip: FlipHorizontal}}
	data, err := json.Marshal(tiles)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[null,7,{"id":1,"flip":["vertical"]},{"id":2,"flip":["horizontal","vertical","diagonal"]},{"set":"cave","id":4},{"set":"cave","id":5,"flip":["horizontal"]}]`; string(data) != want {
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
		{"duplicate layer", `{ "id": "actors", "kind": "objects"`, `{ "id": "sky", "kind": "objects"`, []string{"layers[sky]: duplicate id"}},
		{"missing layer id", `{ "id": "actors", "kind": "objects", "name": "Actors"`, `{ "kind": "objects", "name": "Actors"`, []string{"layers[3].id: missing"}},
		{"missing kind", `{ "id": "actors", "kind": "objects",`, `{ "id": "actors",`, []string{"layers[actors].kind: missing", "old world format"}},
		{"unknown kind", `"id": "actors", "kind": "objects"`, `"id": "actors", "kind": "sprites"`, []string{`layers[actors].kind: unknown kind "sprites"`}},
		{"bad blend", `"sampleBelow": true }`, `"sampleBelow": true, "blend": "overlay", "clear": "red" }`, []string{
			`layers[foreground].effect.blend: unknown blend "overlay"`, `layers[foreground].effect.clear: color "red"`}},
		{"ySort on tiles", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "cave"], "ySort": true }`, []string{"layers[ground].ySort: only objects layers have it"}},
		{"screen on tiles", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "cave"], "screen": true }`, []string{"layers[ground].screen: only objects layers have it"}},
		{"image on tiles", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "cave"], "image": "a.png" }`, []string{"layers[ground].image: only image layers have it"}},
		{"chunked on image", `"repeatX": true,`, `"repeatX": true, "chunked": false,`, []string{"layers[sky].chunked: only tiles layers have it"}},
		{"collision on image", `"repeatX": true,`, `"repeatX": true, "collisionLayer": "wall",`, []string{"layers[sky].collisionLayer: only tiles layers have it"}},
		{"one-way on image", `"repeatX": true,`, `"repeatX": true, "oneWay": "up",`, []string{"layers[sky].oneWay: only tiles layers have it"}},
		{"unknown one-way", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "cave"], "collisionLayer": "wall", "oneWay": "top" }`, []string{`layers[ground].oneWay: unknown side "top", want up, down, left, right`}},
		{"one-way without collision", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "cave"], "oneWay": "up" }`, []string{"layers[ground].oneWay: needs a collisionLayer"}},
		{"effect from nowhere", `"name": "Foreground",`, `"effectFrom": "nope",`, []string{`layers[foreground].effectFrom: unknown layer "nope"`}},
		{"effect from itself", `"name": "Foreground",`, `"effectFrom": "foreground",`, []string{`layers[foreground].effectFrom: layer "foreground" is not behind this one`}},
		{"effect from a layer in front", `"name": "Actors", "ySort": true`, `"effectFrom": "foreground"`, []string{`layers[actors].effectFrom: layer "foreground" is not behind this one`}},
		{"covered layer with an effect", `"name": "Foreground",
      "effect"`, `"effect": {} }, { "id": "top", "kind": "objects", "effectFrom": "actors", "effect"`, []string{`layers[foreground].effect: the effect of layer "top" covers this layer`}},
		{"covered layer that covers", `"name": "Foreground",
      "effect"`, `"effectFrom": "actors" }, { "id": "top", "kind": "objects", "effectFrom": "foreground", "effect"`, []string{`layers[foreground].effectFrom: the effect of layer "top" covers this layer`}},
		{"draw options on objects", `"name": "Actors", "ySort": true`, `"name": "Actors", "ySort": true, "opacity": 0.5`, []string{"layers[actors]: objects layers have no offset"}},
		{"no tilesets", `"tilesets": ["terrain", "cave"] }`, `"tilesets": [] }`, []string{"layers[ground].tilesets: missing"}},
		{"unknown layer tileset", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "rock"] }`, []string{`layers[ground].tilesets: unknown tileset "rock"`}},
		{"tileset twice", `"tilesets": ["terrain", "cave"] }`, `"tilesets": ["terrain", "terrain"] }`, []string{`layers[ground].tilesets: tileset "terrain" listed twice`}},
		{"scroll on objects", `"kind": "objects"`, `"kind": "objects", "scroll": {"x": 1}`, []string{"scroll: only image layers have it"}},
		{"opacity", `"repeatX": true,`, `"repeatX": true, "opacity": 2,`, []string{"layers[sky].opacity: 2 outside 0..1"}},
		{"tint", `"repeatX": true,`, `"repeatX": true, "tint": "#12",`, []string{"layers[sky].tint: color"}},
		{"duplicate tileset", `{ "id": "cave", "source": "tiles/cave.tsj" }`, `{ "id": "terrain", "source": "a.tsj" }`, []string{"tilesets[terrain]: duplicate id"}},
		{"no default room", `"defaultRoom": "start",`, ``, []string{"defaultRoom: missing"}},
		{"unknown default room", `"defaultRoom": "start"`, `"defaultRoom": "attic"`, []string{`defaultRoom: unknown room "attic"`}},
		{"duplicate room", `"id": "loft"`, `"id": "start"`, []string{"rooms[start]: duplicate id"}},
		{"old format", `"layers": { "sky": { "image": "bg/loft.png" } },`, `"mapLayers": [],`, []string{"rooms[loft].mapLayers: the old world format"}},
		{"unknown object layer", `{ "id": "player", "layer": "actors"`, `{ "id": "player", "layer": "actor"`, []string{
			`rooms[start].objects[player].layer: unknown layer "actor"`}},
		{"object on a tile layer", `{ "id": "player", "layer": "actors"`, `{ "id": "player", "layer": "ground"`, []string{
			`rooms[start].objects[player].layer: layer "ground" is a tiles layer; objects go on objects layers`}},
		{"duplicate object", `{ "id": "chest"`, `{ "id": "player"`, []string{"rooms[start].objects[player]: duplicate id"}},
		{"object layer not a string", `{ "id": "player", "layer": "actors"`, `{ "id": "player", "layer": 3`, []string{
			"rooms[start].objects[player]: layer: not a string"}},
		{"content of an unknown layer", `"layers": { "sky": {`, `"layers": { "clouds": {`, []string{`rooms[loft].layers[clouds]: unknown layer "clouds"`}},
		{"content of an objects layer", `"layers": { "sky": {`, `"layers": { "actors": {`, []string{`rooms[loft].layers[actors]: layer "actors" is an objects layer`}},
		{"cells on an image layer", `"sky": { "image": "bg/loft.png" }`, `"sky": { "width": 1, "height": 1, "tiles": [0] }`, []string{`rooms[loft].layers[sky]: image layer "sky" has no cells`}},
		{"image on a tile layer", `"walls": { "cellOrigin"`, `"walls": { "image": "a.png", "cellOrigin"`, []string{`rooms[start].layers[walls].image: tile layer "walls" has no image`}},
		{"tiles length", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, 5, 5]`, []string{
			"rooms[start].layers[walls].tiles: 3 entries, want width*height = 4"}},
		{"bad flip", `"flip": ["horizontal", "diagonal"]`, `"flip": ["sideways"]`, []string{
			`rooms[start].layers[ground].tiles[3]: unknown flip "sideways"`}},
		{"tile of another tileset", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, { "set": "cave", "id": 1 }, 5, 5]`, []string{
			`rooms[start].layers[walls].tiles[1].set: tileset "cave" is not one of layer "walls"'s tilesets`}},
		{"negative tile", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, -1, 5, 5]`, []string{
			"rooms[start].layers[walls].tiles[1]: negative tile id -1"}},
		{"tile not a number", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, "a", 5, 5]`, []string{
			`rooms[start].layers[walls].tiles[1]: not a tile id: "a"`}},
		{"room effects", `"layers": { "sky": { "image": "bg/loft.png" } },`,
			`"effects": { "foreground": { "clear": "dark" }, "actors": { "blend": "dark" }, "ground": { "off": true, "params": [1, 0, 0, 0] }, "lights": {} },`, []string{
				`rooms[loft].effects[foreground].clear: color "dark"`,
				`rooms[loft].effects[actors].blend: unknown blend "dark"`,
				`rooms[loft].effects[ground]: off with other fields`,
				`rooms[loft].effects[lights]: unknown layer "lights"`}},
		{"room size", `"size": { "x": 320, "y": 360 }`, `"size": { "x": 0, "y": 360 }`, []string{"rooms[loft].size: must be positive"}},
		{"several at once", `"tiles": [5, 5, 5, 5]`, `"tiles": [5, -1, 5]`, []string{
			"rooms[start].layers[walls].tiles: 3 entries", "rooms[start].layers[walls].tiles[1]: negative tile id -1"}},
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
		b.WriteString(`{"id":"l` + string(rune('a'+i%26)) + string(rune('a'+i/26)) + `","kind":"objects"}`)
	}
	doc := strings.Replace(world, `{ "id": "actors", "kind": "objects", "name": "Actors", "ySort": true },`, b.String()+",", 1)
	_, err := Decode([]byte(doc))
	if err == nil || !strings.Contains(err.Error(), "layers: 105 layers, at most 100") {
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

// TestIsChunked: a tile layer draws in chunks unless it says no.
func TestIsChunked(t *testing.T) {
	const ground = `"name": "Ground"`
	for text, want := range map[string]bool{ground: true, ground + `, "chunked": true`: true, ground + `, "chunked": false`: false} {
		f, err := Decode([]byte(strings.Replace(world, ground, text, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Layers[1].IsChunked(); got != want {
			t.Errorf("%s: chunked %v, want %v", text, got, want)
		}
		if f.Layers[0].IsChunked() || f.Layers[3].IsChunked() {
			t.Errorf("%s: an image or objects layer is chunked", text)
		}
	}
}

// TestVisibleOnEveryKind: "visible" is allowed on objects layers too.
func TestVisibleOnEveryKind(t *testing.T) {
	doc := strings.Replace(world, `"name": "Actors", "ySort": true`, `"name": "Actors", "ySort": true, "visible": false`, 1)
	f, err := Decode([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate([]byte(doc)); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.Layer("actors"); l.IsVisible() {
		t.Error("actors is visible")
	}
}
