package worldfile

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustProps(t *testing.T, text string) Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPropsRoundTrip(t *testing.T) {
	const text = `{"music":"a<b>&.ogg","chapter":2,"dark":true,"friction":0.8,"speed":2.0,"big":1e+30,"a":-1}`
	p := mustProps(t, text)
	got, err := p.MarshalJSON()
	if err != nil || string(got) != text {
		t.Errorf("round trip = %s, %v", got, err)
	}
	var none struct {
		P Props `json:"p,omitempty"`
	}
	if b, err := json.Marshal(none); err != nil || string(b) != "{}" {
		t.Errorf("no properties = %s, %v", b, err)
	}
	if _, err := json.Marshal(Props{{Name: "x", Value: []int{1}}}); err == nil {
		t.Error("a list was written")
	}
}

func TestPropsGetters(t *testing.T) {
	p := mustProps(t, `{"s":"x","i":2,"whole":3.0,"f":0.5,"b":true,"c":"#ff880080","empty":""}`)
	str := func(n string) (any, bool) { v, ok := p.String(n); return v, ok }
	num := func(n string) (any, bool) { v, ok := p.Int(n); return v, ok }
	flt := func(n string) (any, bool) { v, ok := p.Float(n); return v, ok }
	boo := func(n string) (any, bool) { v, ok := p.Bool(n); return v, ok }
	col := func(n string) (any, bool) { v, ok := p.Color(n); return v, ok }
	for _, tc := range []struct {
		name string
		get  func(string) (any, bool)
		prop string
		want any // nil for not ok
	}{
		{"string", str, "s", "x"},
		{"empty string", str, "empty", ""},
		{"string of a number", str, "i", nil},
		{"missing", str, "nope", nil},
		{"int", num, "i", 2},
		{"int of a whole float", num, "whole", 3},
		{"int of a fraction", num, "f", nil},
		{"float", flt, "f", 0.5},
		{"float of an int", flt, "i", 2.0},
		{"float of a string", flt, "s", nil},
		{"bool", boo, "b", true},
		{"bool of a string", boo, "s", nil},
		{"color", col, "c", Color{0xff, 0x88, 0, 0x80}},
		{"color of another string", col, "s", nil},
		{"color of an empty string", col, "empty", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.get(tc.prop)
			if ok != (tc.want != nil) || ok && got != tc.want {
				t.Errorf("got %v, %v; want %v", got, ok, tc.want)
			}
		})
	}
}

func TestPropsMerge(t *testing.T) {
	world := mustProps(t, `{"music":"w","chapter":1}`)
	room := mustProps(t, `{"dark":true,"music":7}`)
	if got, want := world.Merge(room), mustProps(t, `{"music":7,"chapter":1,"dark":true}`); !reflect.DeepEqual(got, want) {
		t.Errorf("merged = %v, want %v", got, want)
	}
	if v, _ := world.String("music"); v != "w" {
		t.Error("the merge changed the world's properties")
	}
	if got := Props(nil).Merge(room); !reflect.DeepEqual(got, room) {
		t.Errorf("merged into none = %v", got)
	}
}

func TestPropsValidate(t *testing.T) {
	for _, tc := range []struct{ name, old, props, want string }{
		{"null", `"id": "loft",`, `{"music":null}`, "rooms[loft].props.music: want a string, a number or a bool"},
		{"list", `"id": "loft",`, `{"ok":1,"music":[1]}`, "rooms[loft].props.music: want a string"},
		{"object on a layer", `"id": "ground",`, `{"a":{}}`, "layers[ground].props.a: want a string"},
		{"empty name on the world", `"name": "Forest",`, `{"":1}`, "props: a property needs a name"},
		{"duplicate", `"name": "Forest",`, `{"a":1,"a":2}`, "props.a: duplicate name"},
		{"no object", `"name": "Forest",`, `[1]`, "props: want an object"},
		{"null block", `"name": "Forest",`, `null`, "props: want an object"},
		{"out of range", `"name": "Forest",`, `{"a":1e999}`, "props.a: the number 1e999 is out of range"},
		{"valid", `"name": "Forest",`, `{"a":1,"b":"x"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate([]byte(strings.Replace(world, tc.old, tc.old+`"props":`+tc.props+`,`, 1)))
			if tc.want == "" {
				if err != nil {
					t.Error(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}
