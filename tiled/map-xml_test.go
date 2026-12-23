package tiled

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestDecodeTMXMatchesTMJ checks that a map saved by Tiled in both formats
// decodes to the same Map.
func TestDecodeTMXMatchesTMJ(t *testing.T) {
	fromJSON, err := DecodeMap(readTestdata(t, "level-2.tmj"))
	if err != nil {
		t.Fatal(err)
	}
	fromXML, err := DecodeMap(readTestdata(t, "level-2.tmx"))
	if err != nil {
		t.Fatal(err)
	}
	roundObjects(fromJSON.Layers)
	if !reflect.DeepEqual(fromJSON, fromXML) {
		t.Errorf("tmx decodes to\n%+v\nwant (tmj)\n%+v", fromXML, fromJSON)
	}
}

// roundObjects rounds the positions of all objects to the six digits Tiled
// writes in XML; its JSON has more.
func roundObjects(ls []Layer) {
	round := func(f float64) float64 {
		r, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'g', 6, 64), 64)
		return r
	}
	for i := range ls {
		for j := range ls[i].Objects {
			o := &ls[i].Objects[j]
			o.X, o.Y = round(o.X), round(o.Y)
		}
		roundObjects(ls[i].Layers)
	}
}

// TestDecodeTMXFeatures covers what the real level lacks: every layer
// attribute, layers of all kinds in a mixed order, properties, chunks and an
// embedded image collection, against the same map in JSON.
func TestDecodeTMXFeatures(t *testing.T) {
	tmx := "\ufeff" + `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" tiledversion="1.11.2" class="cave" orientation="orthogonal" renderorder="left-up" width="4" height="4" tilewidth="8" tileheight="8" infinite="1" parallaxoriginx="3" parallaxoriginy="-4.5" backgroundcolor="#204060" nextlayerid="9" nextobjectid="4">
 <editorsettings>
  <chunksize width="16" height="16"/>
 </editorsettings>
 <properties>
  <property name="music" value="cave.ogg"/>
  <property name="depth" type="int" value="3"/>
 </properties>
 <tileset firstgid="1" source="t.tsx"/>
 <tileset firstgid="9" name="props" tilewidth="16" tileheight="16" tilecount="1" columns="0">
  <tile id="0"><image source="rock.png" width="16" height="16"/></tile>
 </tileset>
 <imagelayer id="1" name="sky" offsetx="1.5" offsety="2" parallaxx="0.5" repeatx="1">
  <image source="sky.png" width="64" height="32"/>
 </imagelayer>
 <group id="2" name="g" opacity="0.5" tintcolor="#80ff0000">
  <objectgroup id="3" name="things" draworder="index" visible="0">
   <object id="1" name="door" class="exit" x="8" y="8" width="16" height="8"/>
   <object id="2" gid="9" x="0" y="16" width="16" height="16"/>
  </objectgroup>
  <layer id="4" name="ground" width="4" height="4" locked="1">
   <properties><property name="solid" type="bool" value="true"/></properties>
   <data encoding="csv">
   <chunk x="-2" y="-1" width="2" height="2">
1,2,
3,4
</chunk>
   <chunk x="0" y="0" width="2" height="2">
5,0,
0,2147483654
</chunk>
  </data>
  </layer>
 </group>
 <layer id="5" name="empty" width="4" height="4"><data encoding="csv"/></layer>
</map>`
	tmj := `{"version":"1.10","class":"cave","orientation":"orthogonal","renderorder":"left-up","width":4,"height":4,"tilewidth":8,"tileheight":8,
		"infinite":true,"parallaxoriginx":3,"parallaxoriginy":-4.5,"backgroundcolor":"#204060",
		"properties":[{"name":"music","type":"string","value":"cave.ogg"},{"name":"depth","type":"int","value":3}],
		"tilesets":[{"firstgid":1,"source":"t.tsx"},
			{"firstgid":9,"name":"props","tilewidth":16,"tileheight":16,"tilecount":1,"columns":0,
			 "tiles":[{"id":0,"image":"rock.png","imagewidth":16,"imageheight":16}]}],
		"layers":[
			{"type":"imagelayer","id":1,"name":"sky","offsetx":1.5,"offsety":2,"parallaxx":0.5,"repeatx":true,"image":"sky.png","imagewidth":64,"imageheight":32},
			{"type":"group","id":2,"name":"g","opacity":0.5,"tintcolor":"#80ff0000","layers":[
				{"type":"objectgroup","id":3,"name":"things","draworder":"index","visible":false,"objects":[
					{"id":1,"name":"door","class":"exit","x":8,"y":8,"width":16,"height":8},
					{"id":2,"gid":9,"x":0,"y":16,"width":16,"height":16}]},
				{"type":"tilelayer","id":4,"name":"ground","startx":-2,"starty":-1,"width":4,"height":3,
				 "properties":[{"name":"solid","type":"bool","value":true}],
				 "chunks":[{"x":-2,"y":-1,"width":2,"height":2,"data":[1,2,3,4]},
				           {"x":0,"y":0,"width":2,"height":2,"data":[5,0,0,2147483654]}]}]},
			{"type":"tilelayer","id":5,"name":"empty","width":4,"height":4}]}`
	fromXML, err := DecodeMap([]byte(tmx))
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := DecodeMap([]byte(tmj))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromXML, fromJSON) {
		t.Errorf("tmx decodes to\n%+v\nwant (tmj)\n%+v", fromXML, fromJSON)
	}
	// Spot checks, so that a bug shared by both decoders still shows.
	want := []string{"sky:imagelayer", "g:group", "g/things:objectgroup", "g/ground:tilelayer", "empty:tilelayer"}
	if got := layerNames(fromXML.Layers, ""); !slices.Equal(got, want) {
		t.Errorf("layers = %v, want %v", got, want)
	}
	if empty := fromXML.Layers[2]; empty.Width != 0 || empty.Height != 0 {
		t.Errorf("the empty layer is %dx%d, want no bounds", empty.Width, empty.Height)
	}
	if ground := fromXML.Layers[1].Layers[1]; len(ground.Chunks) != 2 || !slices.Equal(ground.Chunks[1].Data, []uint32{5, 0, 0, 0x80000006}) {
		t.Errorf("ground = %+v", ground)
	}
}

// smallTMX is the map of smallMap in XML, with the given data element.
func smallTMX(data string) string {
	return `<map version="1.10" orientation="orthogonal" width="3" height="2" tilewidth="8" tileheight="8" infinite="0">
 <tileset firstgid="1" source="t.tsx"/>
 <layer id="1" name="l" width="3" height="2">` + data + `</layer>
</map>`
}

func TestDecodeTMXEncodings(t *testing.T) {
	gids := []uint32{1, 0, 3, 0x80000002, 5, 0}
	base64 := func(compression string) string {
		return fmt.Sprintf("<data encoding=\"base64\" compression=%q>\n   %s\n  </data>", compression, strings.Trim(encodeGIDs(t, gids, compression), `"`))
	}
	for name, data := range map[string]string{
		"csv":         "<data encoding=\"csv\">\n1,0,3,\n2147483650,5,0\n</data>",
		"base64":      base64(""),
		"base64-zlib": base64("zlib"),
		"base64-gzip": base64("gzip"),
		"tiles":       `<data><tile gid="1"/><tile/><tile gid="3"/><tile gid="2147483650"/><tile gid="5"/><tile gid="0"/></data>`,
	} {
		t.Run(name, func(t *testing.T) {
			m, err := DecodeMap([]byte(smallTMX(data)))
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Layers[0].Data; !slices.Equal(got, gids) {
				t.Errorf("data = %v, want %v", got, gids)
			}
		})
	}
}

func TestDecodeTMXErrors(t *testing.T) {
	const head = `<map version="1.10" orientation="orthogonal" width="1" height="1" tilewidth="8" tileheight="8">`
	for _, tc := range []struct {
		name string
		xml  string
		want []string
	}{
		{"xml", `<map`, []string{"map: invalid XML"}},
		{"not a map", `<tileset/>`, []string{"map: invalid XML"}},
		{"bad attribute", `<map width="x"/>`, []string{"map: invalid XML"}},
		{"version", `<map version="2.0" orientation="orthogonal" width="1" height="1" tilewidth="8" tileheight="8"/>`,
			[]string{"unsupported Tiled feature: format version", `"2.0"`}},
		{"orientation", `<map orientation="isometric" width="1" height="1" tilewidth="8" tileheight="8"/>`,
			[]string{"unsupported Tiled feature: orientation", `"isometric"`}},
		{"embedded single image", head + `<tileset firstgid="1" name="t" tilewidth="8" tileheight="8" tilecount="1" columns="1"><image source="t.png"/></tileset></map>`,
			[]string{"unsupported Tiled feature: embedded single-image tilesets", "export the tileset to a .tsj or .tsx file"}},
		{"csv", smallTMX(`<data encoding="csv">1,x,3,4,5,6</data>`), []string{`layer "l": data:`}},
		{"count", smallTMX(`<data encoding="csv">1,2</data>`), []string{`layer "l": data has 2 cells, want 6`}},
		{"zstd", smallTMX(`<data encoding="base64" compression="zstd">AAAA</data>`), []string{`layer "l": unsupported Tiled feature: compression`, "zstd"}},
		{"no data", smallTMX(""), []string{`layer "l": data`}},
		{"all at once", head + `<group name="g">
			<objectgroup name="o"><object id="3"><polygon points="0,0 1"/></object><object id="4" template="t.tx"/></objectgroup>
			<imagelayer name="i"><image format="png"><data encoding="base64">AAAA</data></image></imagelayer>
			<imagelayer name="k"><image source="a.png" trans="ff00ff"/></imagelayer></group></map>`,
			[]string{`layer "g/o": object 3: polygon: points "0,0 1"`, "object 4: unsupported Tiled feature: object templates",
				`layer "g/i": unsupported Tiled feature: embedded image data`, `layer "g/k": unsupported Tiled feature: transparentcolor`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeMap([]byte(tc.xml))
			mustContain(t, err, tc.want...)
		})
	}
}
