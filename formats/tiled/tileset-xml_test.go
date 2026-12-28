package tiled

import (
	"reflect"
	"testing"
)

// TestDecodeTSXMatchesTSJ checks that a tileset saved in both formats
// decodes to the same Tileset.
func TestDecodeTSXMatchesTSJ(t *testing.T) {
	for _, name := range []string{"temple", "colliders"} {
		t.Run(name, func(t *testing.T) {
			fromJSON, err := DecodeTileset(readTestdata(t, name+".tsj"))
			if err != nil {
				t.Fatal(err)
			}
			fromXML, err := DecodeTileset(readTestdata(t, name+".tsx"))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(fromJSON, fromXML) {
				t.Errorf("tsx decodes to\n%+v\nwant (tsj)\n%+v", fromXML, fromJSON)
			}
		})
	}
}

// TestDecodeTSXCollection covers what the real tilesets lack: a collection,
// every collision shape, animations, a tile offset and every property kind,
// against the same tileset in JSON.
func TestDecodeTSXCollection(t *testing.T) {
	tsx := "\ufeff" + `<?xml version="1.0" encoding="UTF-8"?>
<tileset version="1.10" tiledversion="1.11.2" name="props" class="decor" tilewidth="32" tileheight="48" tilecount="3" columns="0" tilerendersize="grid" objectalignment="bottom">
 <tileoffset x="2" y="-4"/>
 <grid orientation="orthogonal" width="1" height="1"/>
 <properties>
  <property name="note">line one
line two</property>
  <property name="empty" value=""/>
  <property name="mass" type="float" value="1.5"/>
  <property name="count" type="int" value="3"/>
  <property name="glow" type="color" value="#ff102030"/>
  <property name="icon" type="file" value="icon.png"/>
  <property name="target" type="object" value="7"/>
  <property name="solid" type="bool" value="false"/>
  <property name="stats" type="class" propertytype="Stats">
   <properties>
    <property name="hp" type="int" value="10"/>
    <property name="speed" type="float" value="2"/>
    <property name="tint" type="color" value="#ffffffff"/>
    <property name="inner" type="class" propertytype="Inner">
     <properties>
      <property name="on" type="bool" value="true"/>
     </properties>
    </property>
   </properties>
  </property>
 </properties>
 <tile id="5" x="0" y="0" width="32" height="48">
  <image source="tree.png" width="32" height="48"/>
  <objectgroup draworder="index" id="2">
   <object id="1" name="trunk" type="solid" x="12" y="30" width="8" height="18" rotation="15"/>
   <object id="2" x="16" y="8" width="20" height="20" visible="0"><ellipse/></object>
   <object id="3" x="16" y="2"><point/></object>
   <object id="4" x="0" y="0"><polygon points="0,0 8,0 4,6.5"/></object>
   <object id="5" x="1" y="1"><polyline points="0,0 3,3"/></object>
   <object id="6" x="0" y="0" width="30" height="10"><text fontfamily="mono" pixelsize="8" wrap="1" color="#80ff0000" bold="1" kerning="0" halign="center" valign="bottom">Hi</text></object>
  </objectgroup>
 </tile>
 <tile id="1" class="rock">
  <image source="rock.png" width="16" height="16"/>
  <animation>
   <frame tileid="1" duration="100"/>
   <frame tileid="5" duration="250"/>
  </animation>
 </tile>
 <tile id="2" type="bush" probability="0.5">
  <properties>
   <property name="leafy" type="bool" value="true"/>
  </properties>
  <image source="bush.png" width="16" height="16"/>
 </tile>
</tileset>`
	tsj := `{
		"version":"1.10","name":"props","class":"decor","tilewidth":32,"tileheight":48,"tilecount":3,"columns":0,
		"tilerendersize":"grid","objectalignment":"bottom","tileoffset":{"x":2,"y":-4},
		"properties":[
			{"name":"note","type":"string","value":"line one\nline two"},
			{"name":"empty","type":"string","value":""},
			{"name":"mass","type":"float","value":1.5},
			{"name":"count","type":"int","value":3},
			{"name":"glow","type":"color","value":"#ff102030"},
			{"name":"icon","type":"file","value":"icon.png"},
			{"name":"target","type":"object","value":7},
			{"name":"solid","type":"bool","value":false},
			{"name":"stats","type":"class","propertytype":"Stats","value":{"hp":10,"speed":2,"tint":"#ffffffff","inner":{"on":true}}}
		],
		"tiles":[
			{"id":5,"image":"tree.png","imagewidth":32,"imageheight":48,"x":0,"y":0,"width":32,"height":48,
			 "objectgroup":{"objects":[
				{"id":1,"name":"trunk","type":"solid","x":12,"y":30,"width":8,"height":18,"rotation":15},
				{"id":2,"x":16,"y":8,"width":20,"height":20,"visible":false,"ellipse":true},
				{"id":3,"x":16,"y":2,"point":true},
				{"id":4,"x":0,"y":0,"polygon":[{"x":0,"y":0},{"x":8,"y":0},{"x":4,"y":6.5}]},
				{"id":5,"x":1,"y":1,"polyline":[{"x":0,"y":0},{"x":3,"y":3}]},
				{"id":6,"x":0,"y":0,"width":30,"height":10,"text":{"text":"Hi","fontfamily":"mono","pixelsize":8,"wrap":true,
				 "color":"#80ff0000","bold":true,"kerning":false,"halign":"center","valign":"bottom"}}
			 ]}},
			{"id":1,"image":"rock.png","imagewidth":16,"imageheight":16,"class":"rock",
			 "animation":[{"tileid":1,"duration":100},{"tileid":5,"duration":250}]},
			{"id":2,"type":"bush","probability":0.5,"image":"bush.png","imagewidth":16,"imageheight":16,
			 "properties":[{"name":"leafy","type":"bool","value":true}]}
		]}`
	fromXML, err := DecodeTileset([]byte(tsx))
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := DecodeTileset([]byte(tsj))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromXML, fromJSON) {
		t.Errorf("tsx decodes to\n%+v\nwant (tsj)\n%+v", fromXML, fromJSON)
	}
	// Spot checks, so that a bug shared by both decoders still shows.
	tree, _ := fromXML.Tile(5)
	if len(tree.Collision) != 6 || tree.Collision[1].Shape != ShapeEllipse || tree.Collision[1].Visible ||
		tree.Collision[3].Shape != ShapePolygon || tree.Collision[5].Text.Text != "Hi" {
		t.Errorf("tree collision = %+v", tree.Collision)
	}
	if note, _ := fromXML.Props.String("note"); note != "line one\nline two" {
		t.Errorf("note = %q", note)
	}
	if stats, _ := fromXML.Props.Class("stats"); len(stats) != 4 {
		t.Errorf("stats = %+v", stats)
	} else if hp, ok := stats.Int("hp"); !ok || hp != 10 {
		t.Errorf("stats.hp = %v, %v", hp, ok)
	}
}

func TestDecodeTSXErrors(t *testing.T) {
	const head = `<tileset tilewidth="16" tileheight="16" tilecount="1" columns="1">`
	for _, tc := range []struct {
		name string
		xml  string
		want []string
	}{
		{"xml", `<tileset`, []string{"tileset: invalid XML"}},
		{"not a tileset", `<map/>`, []string{"tileset: invalid XML"}},
		{"bad attribute", `<tileset tilewidth="x"/>`, []string{"tileset: invalid XML"}},
		{"version", `<tileset version="2.0" tilewidth="16" tileheight="16" tilecount="1" columns="1"><image source="a.png"/></tileset>`,
			[]string{"unsupported Tiled feature: format version", `"2.0"`}},
		{"trans", head + `<image source="a.png" trans="ff00ff"/></tileset>`,
			[]string{"unsupported Tiled feature: transparentcolor"}},
		{"embedded image", head + `<image format="png"><data encoding="base64">AAAA</data></image></tileset>`,
			[]string{"unsupported Tiled feature: embedded image data"}},
		{"all at once", `<tileset tilewidth="16" tileheight="16"><image source="a.png"/>
			<properties><property name="n" type="int" value="many"/><property name="b" type="bool" value="maybe"/></properties>
			<tile id="0"><objectgroup><object id="3"><polygon points="0,0 1"/></object><object id="4" template="t.tx"/></objectgroup>
			<animation><frame tileid="0" duration="0"/></animation></tile></tileset>`,
			[]string{"columns and tilecount must be positive", `property "n"`, `property "b"`,
				`tile 0: collision: object 3: polygon: points "0,0 1"`, "tile 0: collision: object 4: unsupported Tiled feature: object templates",
				"tile 0: animation frame 0: duration must be positive"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeTileset([]byte(tc.xml))
			mustContain(t, err, tc.want...)
		})
	}
}

func TestIsTilesetFile(t *testing.T) {
	for name, want := range map[string]bool{"a/t.tsj": true, "t.tsx": true, "t.tmj": false, "t.tsx.png": false} {
		if got := IsTilesetFile(name); got != want {
			t.Errorf("IsTilesetFile(%q) = %v, want %v", name, got, want)
		}
	}
}
