package tilesetedit

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/tiled"
)

// The tileset of the tests in both formats: tile 1 has a string and a class
// property, tile 3 an animation and tile 5 a string.
const jsonText = `{ "columns":4,
 "image":"t.png",
 "imageheight":32,
 "imagewidth":64,
 "name":"t",
 "tilecount":8,
 "tileheight":16,
 "tiles":[
        {
         "id":1,
         "properties":[
                {
                 "name":"kind",
                 "type":"string",
                 "value":"mud"
                }, 
                {
                 "name":"drop",
                 "propertytype":"Drop",
                 "type":"class",
                 "value":
                    {
                     "count":2
                    }
                }]
        }, 
        {
         "animation":[
                {
                 "duration":100,
                 "tileid":3
                }],
         "id":3
        }, 
        {
         "id":5,
         "properties":[
                {
                 "name":"kind",
                 "type":"string",
                 "value":"ice"
                }]
        }],
 "tilewidth":16,
 "type":"tileset",
 "version":"1.10"
}
`

const xmlText = `<?xml version="1.0" encoding="UTF-8"?>
<tileset version="1.10" name="t" tilewidth="16" tileheight="16" tilecount="8" columns="4">
 <image source="t.png" width="64" height="32"/>
 <tile id="1">
  <properties>
   <property name="kind" value="mud"/>
   <property name="drop" type="class" propertytype="Drop">
    <properties>
     <property name="count" type="int" value="2"/>
    </properties>
   </property>
  </properties>
 </tile>
 <tile id="3">
  <animation>
   <frame tileid="3" duration="100"/>
  </animation>
 </tile>
 <tile id="5">
  <properties>
   <property name="kind" value="ice"/>
  </properties>
 </tile>
 <wangsets/>
</tileset>
`

// propText lists a tile's properties as "name:type=value".
func propText(t *testing.T, doc []byte, id int) string {
	t.Helper()
	ts, err := tiled.DecodeTileset(doc)
	if err != nil {
		t.Fatalf("%v\n%s", err, doc)
	}
	tile, ok := ts.Tile(id)
	if !ok {
		return "no entry"
	}
	var out []string
	for _, p := range tile.Props {
		out = append(out, fmt.Sprintf("%s:%s=%v", p.Name, p.Type, p.Value))
	}
	return strings.Join(out, " ")
}

const drop = " drop:class=[{count   2}]"

// Each edit gives the same tileset in both formats and leaves the other
// tiles alone.
func TestEdits(t *testing.T) {
	set := func(id int, p tiled.Property) func([]byte) ([]byte, error) {
		return func(doc []byte) ([]byte, error) { return SetTileProp(doc, id, p) }
	}
	remove := func(id int, name string) func([]byte) ([]byte, error) {
		return func(doc []byte) ([]byte, error) { return RemoveTileProp(doc, id, name) }
	}
	rename := func(id int, name, to string) func([]byte) ([]byte, error) {
		return func(doc []byte) ([]byte, error) { return RenameTileProp(doc, id, name, to) }
	}
	for _, tt := range []struct {
		name string
		id   int
		edit func([]byte) ([]byte, error)
		want string
	}{
		{"add last", 1, set(1, tiled.Property{Name: "speed", Type: "float", Value: 0.5}), "kind:string=mud" + drop + " speed:float=0.5"},
		{"replace in place", 1, set(1, tiled.Property{Name: "kind", Type: "int", Value: 4}), "kind:int=4" + drop},
		{"default type", 5, set(5, tiled.Property{Name: "kind", Value: "x"}), "kind:string=x"},
		{"replace a class", 1, set(1, tiled.Property{Name: "drop", Type: "bool", Value: true}), "kind:string=mud drop:bool=true"},
		{"tile without properties", 3, set(3, tiled.Property{Name: "a", Type: "bool", Value: false}), "a:bool=false"},
		{"new tile first", 0, set(0, tiled.Property{Name: "a", Type: "file", Value: "../a.png"}), "a:file=../a.png"},
		{"new tile between", 4, set(4, tiled.Property{Name: "a", Type: "object", Value: 7}), "a:object=7"},
		{"new tile last", 7, set(7, tiled.Property{Name: "a", Type: "color", Value: tiled.Color(0xff880080)}), "a:color=#80ff8800"},
		{"special characters", 5, set(5, tiled.Property{Name: `<"a'&`, Type: "string", Value: "<b>\n\"c\" & 'd'"}), "kind:string=ice <\"a'&:string=<b>\n\"c\" & 'd'"},
		{"remove first", 1, remove(1, "kind"), strings.TrimSpace(drop)},
		{"remove last", 1, remove(1, "drop"), "kind:string=mud"},
		{"remove a tile's only one", 5, remove(5, "kind"), "no entry"},
		{"remove a missing one", 5, remove(5, "gone"), "kind:string=ice"},
		{"rename", 5, rename(5, "kind", "a&b"), "a&b:string=ice"},
		{"rename a class", 1, rename(1, "drop", "loot"), "kind:string=mud" + strings.Replace(drop, "drop", "loot", 1)},
		{"rename to itself", 5, rename(5, "kind", "kind"), "kind:string=ice"},
	} {
		for format, text := range map[string]string{"tsj": jsonText, "tsx": xmlText, "tsx crlf": strings.ReplaceAll(xmlText, "\n", "\r\n")} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				out, err := tt.edit([]byte(text))
				if err != nil {
					t.Fatal(err)
				}
				if got := propText(t, out, tt.id); got != tt.want {
					t.Errorf("tile %d: %q, want %q\n%s", tt.id, got, tt.want, out)
				}
				for id := range 8 {
					if before, after := propText(t, []byte(text), id), propText(t, out, id); id != tt.id && before != after {
						t.Errorf("tile %d changed from %q to %q", id, before, after)
					}
				}
				if format == "tsx crlf" && bytes.Count(out, []byte("\n")) != bytes.Count(out, []byte("\r\n")) {
					t.Errorf("mixed line endings: %q", out)
				}
			})
		}
	}
}

// The XML text is laid out as Tiled writes it, and adding and removing a
// property gives the same bytes back.
func TestXMLLayout(t *testing.T) {
	speed := tiled.Property{Name: "speed", Type: "float", Value: 0.5}
	for _, tt := range []struct {
		id   int
		want string
	}{
		{4, "\n <tile id=\"4\">\n  <properties>\n   <property name=\"speed\" type=\"float\" value=\"0.5\"/>\n  </properties>\n </tile>\n <tile id=\"5\">"},
		{7, " </tile>\n <tile id=\"7\">\n  <properties>\n   <property name=\"speed\" type=\"float\" value=\"0.5\"/>\n  </properties>\n </tile>\n <wangsets/>"},
		{3, "<tile id=\"3\">\n  <properties>\n   <property name=\"speed\" type=\"float\" value=\"0.5\"/>\n  </properties>\n  <animation>"},
		{5, "value=\"ice\"/>\n   <property name=\"speed\" type=\"float\" value=\"0.5\"/>\n  </properties>"},
	} {
		t.Run(fmt.Sprint(tt.id), func(t *testing.T) {
			out, err := SetTileProp([]byte(xmlText), tt.id, speed)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), tt.want) {
				t.Errorf("got\n%s\nwant in it\n%s", out, tt.want)
			}
			back, err := RemoveTileProp(out, tt.id, "speed")
			if err != nil || string(back) != xmlText {
				t.Errorf("removed again (%v):\n%s", err, back)
			}
		})
	}
}

// Adding and removing in the files of the package tiled leaves the bytes as
// Tiled wrote them.
func TestTiledFiles(t *testing.T) {
	for _, name := range []string{"temple.tsj", "temple.tsx", "colliders.tsj", "colliders.tsx"} {
		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join("..", "tiled", "testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			ts, err := tiled.DecodeTileset(text)
			if err != nil {
				t.Fatal(err)
			}
			for id := range ts.TileCount {
				out, err := SetTileProp(text, id, tiled.Property{Name: "zz", Value: "1"})
				if err != nil {
					t.Fatalf("tile %d: %v", id, err)
				}
				if !strings.Contains(propText(t, out, id), "zz:string=1") {
					t.Fatalf("tile %d: %s", id, propText(t, out, id))
				}
				back, err := RemoveTileProp(out, id, "zz")
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(name, ".tsx") && propText(t, back, id) != propText(t, text, id) {
					t.Fatalf("tile %d is %q after a removal", id, propText(t, back, id))
				}
			}
		})
	}
}

// A tileset without tiles, on one line, and an image collection.
func TestSmallTilesets(t *testing.T) {
	for name, tt := range map[string]struct {
		text string
		id   int
	}{
		"tsj":                {`{"image":"t.png","imagewidth":16,"imageheight":16,"tilecount":1,"columns":1,"tilewidth":16,"tileheight":16}`, 0},
		"tsj empty tiles":    {`{"image":"t.png","imagewidth":16,"imageheight":16,"tilecount":1,"columns":1,"tilewidth":16,"tileheight":16,"tiles":[]}`, 0},
		"tsj empty list":     {`{"image":"t.png","imagewidth":16,"imageheight":16,"tilecount":1,"columns":1,"tilewidth":16,"tileheight":16,"tiles":[{"id":0,"properties":[]}]}`, 0},
		"tsx":                {`<tileset tilewidth="16" tileheight="16" tilecount="1" columns="1"><image source="t.png" width="16" height="16"/></tileset>`, 0},
		"tsx empty tile":     {`<tileset tilewidth="16" tileheight="16" tilecount="1" columns="1"><image source="t.png" width="16" height="16"/><tile id="0"/></tileset>`, 0},
		"tsx empty list":     {`<tileset tilewidth="16" tileheight="16" tilecount="1" columns="1"><image source="t.png" width="16" height="16"/><tile id="0"><properties/></tile></tileset>`, 0},
		"tsj collection":     {`{"tilecount":1,"columns":0,"tilewidth":16,"tileheight":16,"tiles":[{"id":2,"image":"a.png","imagewidth":16,"imageheight":16}]}`, 2},
		"tsx collection":     {`<tileset tilewidth="16" tileheight="16" tilecount="1" columns="0"><tile id="2"><image source="a.png" width="16" height="16"/></tile></tileset>`, 2},
		"tsx self closing 2": {"<tileset tilewidth=\"16\" tileheight=\"16\" tilecount=\"1\" columns=\"1\">\n <image source=\"t.png\" width=\"16\" height=\"16\"/>\n <tile id=\"0\" probability=\"2\" />\n</tileset>", 0},
	} {
		t.Run(name, func(t *testing.T) {
			text := []byte(tt.text)
			for i, p := range []tiled.Property{{Name: "a", Value: "1"}, {Name: "b", Type: "int", Value: 2}} {
				var err error
				if text, err = SetTileProp(text, tt.id, p); err != nil {
					t.Fatalf("add %d: %v", i, err)
				}
			}
			if got := propText(t, text, tt.id); got != "a:string=1 b:int=2" {
				t.Errorf("%q\n%s", got, text)
			}
			for _, name := range []string{"a", "b"} {
				var err error
				if text, err = RemoveTileProp(text, tt.id, name); err != nil {
					t.Fatalf("remove %s: %v", name, err)
				}
			}
			if got := propText(t, text, tt.id); got != "" && got != "no entry" {
				t.Errorf("after removing all: %q\n%s", got, text)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	set := func(id int, p tiled.Property) error {
		for _, text := range []string{jsonText, xmlText} {
			if _, err := SetTileProp([]byte(text), id, p); err != nil {
				return err
			}
		}
		return nil
	}
	rename := func(name, to string) error {
		_, err := RenameTileProp([]byte(xmlText), 1, name, to)
		return err
	}
	_, broken := SetTileProp([]byte(`{`), 0, tiled.Property{Name: "a", Value: ""})
	for name, tt := range map[string]struct {
		err  error
		want string
	}{
		"no such tile":  {set(8, tiled.Property{Name: "a", Value: ""}), "the tileset has no tile 8"},
		"negative tile": {set(-1, tiled.Property{Name: "a", Value: ""}), "the tileset has no tile -1"},
		"no name":       {set(1, tiled.Property{Value: ""}), "a property needs a name"},
		"wrong value":   {set(1, tiled.Property{Name: "a", Type: "int", Value: "1"}), `not of type "int"`},
		"not a number":  {set(1, tiled.Property{Name: "a", Type: "float", Value: math.NaN()}), "NaN is not a value"},
		"class":         {set(1, tiled.Property{Name: "a", Type: "class", Value: tiled.Properties{}}), `a value of type "class" cannot be set`},
		"rename none":   {rename("gone", "a"), `tile 1 has no property "gone"`},
		"rename taken":  {rename("kind", "drop"), `tile 1 already has a property "drop"`},
		"rename empty":  {rename("kind", ""), "a property needs a name"},
		"not a tileset": {broken, "tileset: invalid JSON"},
	} {
		if tt.err == nil || !strings.HasPrefix(tt.err.Error(), "tilesetedit: ") || !strings.Contains(tt.err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q in it", name, tt.err, tt.want)
		}
	}
}
