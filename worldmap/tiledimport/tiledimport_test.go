package tiledimport

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

const twoSets = `"tilesets":[{"firstgid":1,"source":"../tiles/ground.tsj"},{"firstgid":9,"source":"deco.tsj"}]`

// mapJSON is a map file of 2 x 2 cells of 16 px; extra holds more fields.
func mapJSON(extra, layers string) []byte {
	return []byte(`{"type":"map","orientation":"orthogonal","renderorder":"right-down","width":2,"height":2,"tilewidth":16,"tileheight":16,` +
		extra + `,"layers":[` + layers + `]}`)
}

// tileLayer is a tile layer of 2 x 2 cells; extra holds more fields.
func tileLayer(name, data, extra string) string {
	return fmt.Sprintf(`{"type":"tilelayer","name":%q,"width":2,"height":2,"opacity":1,"visible":true,"data":[%s]%s}`, name, data, extra)
}

// convert converts the map "maps/a.tmj" and decodes the world.
func convert(t *testing.T, data []byte) (*Result, *worldfile.File, *worldfile.Room) {
	t.Helper()
	res, err := Convert("maps/a.tmj", data)
	if err != nil {
		t.Fatal(err)
	}
	if err := worldfile.Validate(res.World); err != nil {
		t.Fatalf("not a valid world: %v", err)
	}
	f, r, err := worldfile.DecodeRoom(res.World, "")
	if err != nil {
		t.Fatal(err)
	}
	return res, f, r
}

func TestConvertCells(t *testing.T) {
	const flipH, flipV, flipD = 0x80000000, 0x40000000, 0x20000000
	data := fmt.Sprintf("%d,0,%d,%d", 3|uint32(flipH), 9|uint32(flipV|flipD), 1)
	res, f, r := convert(t, mapJSON(twoSets, tileLayer("ground", data, "")))
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %q", res.Warnings)
	}
	if f.Tilesets[0] != (worldfile.Tileset{ID: "ground", Source: "tiles/ground.tsj"}) ||
		f.Tilesets[1] != (worldfile.Tileset{ID: "deco", Source: "maps/deco.tsj"}) {
		t.Errorf("tilesets = %+v", f.Tilesets)
	}
	if r.ID != RoomID || r.Size != (worldfile.Vec{X: 32, Y: 32}) {
		t.Errorf("room = %q %v", r.ID, r.Size)
	}
	want := []worldfile.Tile{
		{ID: 2, Flip: worldfile.FlipHorizontal}, {Empty: true},
		{Set: "deco", ID: 0, Flip: worldfile.FlipVertical | worldfile.FlipDiagonal}, {ID: 0},
	}
	if got := r.Layers["ground"].Tiles; !slices.Equal(got, want) {
		t.Errorf("tiles = %+v, want %+v", got, want)
	}
	if got := f.Layers[0].Tilesets; !slices.Equal(got, []string{"ground", "deco"}) {
		t.Errorf("the layer's tilesets = %v", got)
	}
}

// Groups pass their options on, and equal names get a number.
func TestConvertLayers(t *testing.T) {
	group := `{"type":"group","name":"back","opacity":0.5,"visible":false,"offsetx":4,"offsety":2,"parallaxx":0.5,"tintcolor":"#ff8000","layers":[` +
		tileLayer("walls", "1,0,0,0", `,"offsetx":1,"parallaxx":0.5,"tintcolor":"#80ffffff"`) +
		`,{"type":"objectgroup","name":"spots","opacity":1,"visible":true,"offsetx":10,"offsety":0,"objects":[]}]}`
	sky := `{"type":"imagelayer","name":"sky","image":"../img/sky.png","repeatx":true,"opacity":1,"visible":true,
		"properties":[{"name":"shader","type":"string","value":"fog.kage"},{"name":"shaderParams","type":"string","value":"1, 2"}]}`
	res, f, _ := convert(t, mapJSON(twoSets, sky+","+group+","+tileLayer("walls", "1,0,0,0", "")))

	var ids []string
	for _, l := range f.Layers {
		ids = append(ids, l.ID)
	}
	if !slices.Equal(ids, []string{"sky", "walls", "walls-2"}) {
		t.Fatalf("world layers = %v", ids)
	}
	if l := f.Layers[0]; l.Image != "img/sky.png" || !l.RepeatX || l.Shader != "maps/fog.kage" || l.ShaderParams != [4]float32{1, 2} {
		t.Errorf("sky = %+v", l)
	}
	l := f.Layers[1]
	if l.OpacityOr1() != 0.5 || l.IsVisible() || l.Offset != (worldfile.Vec{X: 5, Y: 2}) || l.ParallaxOr1() != (worldfile.Vec{X: 0.25, Y: 1}) || l.Tint != "#ff800080" {
		t.Errorf("walls = %+v, opacity %v, parallax %v", l, l.OpacityOr1(), l.ParallaxOr1())
	}

	type row struct {
		path, world string
		parent      int
	}
	var rows []row
	for _, l := range res.Layers {
		rows = append(rows, row{l.Path, l.WorldLayer, l.Parent})
	}
	if want := []row{{"sky", "sky", -1}, {"back", "", -1}, {"back/walls", "walls", 1}, {"back/spots", "", 1}, {"walls", "walls-2", -1}}; !slices.Equal(rows, want) {
		t.Errorf("rows = %v, want %v", rows, want)
	}
	if o := res.Layers[3].Offset; o.X != 14 || o.Y != 2 {
		t.Errorf("object layer offset = %v, want the group's added", o)
	}
}

// The chunks of an infinite map become one rectangle at its place.
func TestConvertInfinite(t *testing.T) {
	chunk := func(x, y int, data string) string {
		return fmt.Sprintf(`{"x":%d,"y":%d,"width":2,"height":1,"data":[%s]}`, x, y, data)
	}
	layers := `{"type":"tilelayer","name":"a","opacity":1,"visible":true,"chunks":[` + chunk(-2, -1, "1,2") + "," + chunk(0, 0, "3,0") + `]},` +
		`{"type":"tilelayer","name":"b","opacity":1,"visible":true,"parallaxx":0.5,"chunks":[` + chunk(0, 0, "1,1") + `]},` +
		`{"type":"imagelayer","name":"sky","image":"sky.png","opacity":1,"visible":true}`
	res, f, r := convert(t, mapJSON(`"infinite":true,"parallaxoriginx":8,`+twoSets, layers))
	if res.Position != (worldfile.Vec{X: -32, Y: -16}) || r.Position != res.Position || r.Size != (worldfile.Vec{X: 64, Y: 32}) {
		t.Errorf("room at %v, size %v", r.Position, r.Size)
	}
	a, b := r.Layers["a"], r.Layers["b"]
	if a.CellOrigin != (worldfile.Point{}) || a.Width != 4 || a.Height != 2 || a.Tiles[0].ID != 0 || a.Tiles[6].ID != 2 || !a.Tiles[2].Empty {
		t.Errorf("a = %+v", a)
	}
	if b.CellOrigin != (worldfile.Point{X: 2, Y: 1}) || b.Width != 2 || b.Height != 1 {
		t.Errorf("b = %+v", b)
	}
	// (room - parallax origin) x (1 - factor) = (-32 - 8) x 0.5
	if got := f.Layers[1].Offset; got != (worldfile.Vec{X: -20}) {
		t.Errorf("parallax layer offset = %v", got)
	}
	if got := f.Layers[2].Offset; got != (worldfile.Vec{X: 32, Y: 16}) {
		t.Errorf("image offset = %v, want it back at the map's origin", got)
	}
}

func TestConvertProps(t *testing.T) {
	props := `"properties":[{"name":"music","type":"file","value":"../audio/forest.ogg"},{"name":"chapter","type":"int","value":2},
		{"name":"dark","type":"bool","value":true},{"name":"sky","type":"color","value":"#80ff0010"},{"name":"wind","type":"float","value":0.5}]`
	layer := tileLayer("g", "1,0,0,0", `,"properties":[{"name":"shader","type":"string","value":"fog.kage"},{"name":"friction","type":"string","value":"low"}]`)
	res, f, _ := convert(t, mapJSON(props+","+twoSets, layer))
	if len(res.Warnings) != 0 {
		t.Errorf("warnings = %q", res.Warnings)
	}
	want := worldfile.Props{{Name: "music", Value: "audio/forest.ogg"}, {Name: "chapter", Value: 2}, {Name: "dark", Value: true}, {Name: "sky", Value: "#ff001080"}, {Name: "wind", Value: 0.5}}
	if !slices.Equal(f.Props, want) {
		t.Errorf("map properties = %v, want %v", f.Props, want)
	}
	if want := (worldfile.Props{{Name: "friction", Value: "low"}}); !slices.Equal(f.Layers[0].Props, want) {
		t.Errorf("layer properties = %v, want %v", f.Layers[0].Props, want)
	}
}

func TestConvertWarnings(t *testing.T) {
	embedded := `"tilesets":[{"firstgid":1,"name":"inside","tilewidth":16,"tileheight":16,"tilecount":2,"columns":0,"tiles":[{"id":0,"image":"a.png","imagewidth":16,"imageheight":16},{"id":1,"image":"b.png","imagewidth":16,"imageheight":16}]},{"firstgid":3,"source":"a.tsj"}]`
	for _, c := range []struct {
		name  string
		extra string
		layer string
		want  string
	}{
		{"embedded tileset", embedded, tileLayer("g", "1,3,0,0", ""), `tileset "inside" is stored in the map`},
		{"background", `"backgroundcolor":"#102030",` + twoSets, "", "background color"},
		{"map properties", `"properties":[{"name":"music","type":"string","value":"x"},{"name":"door","type":"object","value":4}],` + twoSets, "", `the map: custom properties without a plain value are left out: "door"`},
		{"layer properties", twoSets, tileLayer("g", "1,0,0,0", `,"properties":[{"name":"rule","type":"class","propertytype":"Rule","value":{"a":1}}]`), `layer "g": custom properties without a plain value are left out: "rule"`},
		{"group properties", twoSets, `{"type":"group","name":"back","opacity":1,"visible":true,"layers":[],"properties":[{"name":"a","type":"int","value":1}]}`, `layer "back": custom properties are left out`},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, _, _ := convert(t, mapJSON(c.extra, c.layer))
			if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], c.want) {
				t.Errorf("warnings = %q, want %q", res.Warnings, c.want)
			}
		})
	}
	t.Run("render order", func(t *testing.T) {
		data := strings.Replace(string(mapJSON(twoSets, "")), "right-down", "left-up", 1)
		if res, _, _ := convert(t, []byte(data)); len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "left-up") {
			t.Errorf("warnings = %q", res.Warnings)
		}
	})
	t.Run("only embedded tilesets", func(t *testing.T) {
		only := strings.Replace(embedded, `,{"firstgid":3,"source":"a.tsj"}`, "", 1)
		res, f, _ := convert(t, mapJSON(only, tileLayer("g", "1,0,0,0", "")))
		if len(f.Layers) != 0 || res.Layers[0].WorldLayer != "" {
			t.Errorf("layers = %+v", f.Layers)
		}
	})
}

func TestConvertErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"no map", []byte("{"), "JSON"},
		{"GID below every tileset", mapJSON(`"tilesets":[{"firstgid":5,"source":"a.tsj"}]`, tileLayer("g", "1,0,0,0", "")), `layer "g": cell (0,0): GID 1`},
		{"shader parameters", mapJSON(twoSets, tileLayer("g", "1,0,0,0", `,"properties":[{"name":"shaderParams","type":"string","value":"1,x"}]`)), "value 2 is not a number"},
		{"too many shader parameters", mapJSON(twoSets, tileLayer("g", "1,0,0,0", `,"properties":[{"name":"shaderParams","type":"string","value":"1,2,3,4,5"}]`)), "at most 4"},
		{"no size", []byte(strings.Replace(string(mapJSON(twoSets, "")), `"width":2`, `"width":0`, 1)), "width and height"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Convert("a.tmj", c.data); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

// TestConvertXML converts the same map in both formats of Tiled to the same
// world.
func TestConvertXML(t *testing.T) {
	tmx := []byte(`<map version="1.10" orientation="orthogonal" renderorder="right-down" width="2" height="2" tilewidth="16" tileheight="16">
 <tileset firstgid="1" source="../tiles/ground.tsx"/>
 <layer name="floor" width="2" height="2" opacity="0.5"><data encoding="csv">1,0,2,3</data></layer>
</map>`)
	tmj := mapJSON(`"tilesets":[{"firstgid":1,"source":"../tiles/ground.tsx"}]`, `{"type":"tilelayer","name":"floor","width":2,"height":2,"opacity":0.5,"data":[1,0,2,3]}`)
	fromXML, err := Convert("maps/a.tmx", tmx)
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := Convert("maps/a.tmj", tmj)
	if err != nil {
		t.Fatal(err)
	}
	if string(fromXML.World) != string(fromJSON.World) || len(fromXML.Warnings) != 0 {
		t.Errorf("tmx converts to\n%s\n%v\nwant (tmj)\n%s", fromXML.World, fromXML.Warnings, fromJSON.World)
	}
}

// TestConvertInfiniteXML: Tiled writes the map's size on every layer of an
// infinite *.tmx, also on one without a cell.
func TestConvertInfiniteXML(t *testing.T) {
	res, err := Convert("a.tmx", []byte(`<map orientation="orthogonal" width="4" height="4" tilewidth="16" tileheight="16" infinite="1">
 <tileset firstgid="1" source="ground.tsx"/>
 <layer name="floor" width="4" height="4"><data encoding="csv"><chunk x="-2" y="0" width="2" height="1">1,2</chunk></data></layer>
 <layer name="empty" width="4" height="4"><data encoding="csv"></data></layer>
</map>`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Position != (worldfile.Vec{X: -32}) || res.Size != (worldfile.Vec{X: 32, Y: 16}) || len(res.Layers) != 2 {
		t.Errorf("room at %v, size %v, %d layers", res.Position, res.Size, len(res.Layers))
	}
}
