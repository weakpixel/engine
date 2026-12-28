package worldedit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

func TestSetProp(t *testing.T) {
	doc := []byte(testWorld)
	for _, tc := range []struct {
		name string
		at   PropTarget
		get  func(*worldfile.File) worldfile.Props
	}{
		{"world", PropTarget{}, func(f *worldfile.File) worldfile.Props { return f.Props }},
		{"layer", PropTarget{Layer: "ground"}, func(f *worldfile.File) worldfile.Props { return f.Layers[1].Props }},
		{"runtime/room", PropTarget{Room: "b"}, func(f *worldfile.File) worldfile.Props {
			r, err := f.Room("b")
			if err != nil {
				t.Fatal(err)
			}
			return r.Props
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := doc
			var err error
			for _, p := range []worldfile.Prop{{Name: "a.b", Value: "R&B"}, {Name: "n", Value: 2}, {Name: "f", Value: 2.0}, {Name: "a.b", Value: true}} {
				if got, err = SetProp(got, tc.at, p.Name, p.Value); err != nil {
					t.Fatal(err)
				}
			}
			want := `{"a.b":true,"n":2,"f":2.0}`
			if text, _ := tc.get(mustWorld(t, got)).MarshalJSON(); string(text) != want {
				t.Errorf("props = %s, want %s", text, want)
			}
			if got, err = RenameProp(got, tc.at, "n", "count"); err != nil {
				t.Fatal(err)
			}
			want = `{"a.b":true,"count":2,"f":2.0}`
			if text, _ := tc.get(mustWorld(t, got)).MarshalJSON(); string(text) != want {
				t.Errorf("after the rename = %s, want %s", text, want)
			}
			_, err = RenameProp(got, tc.at, "f", "count")
			wantErr(t, err, `already a property "count"`)
			_, err = RenameProp(got, tc.at, "nope", "x")
			wantErr(t, err, `no property "nope"`)
			_, err = RenameProp(got, tc.at, "f", "")
			wantErr(t, err, "needs a name")

			// Removing the last one removes "props": the old text is back.
			for _, name := range []string{"a.b", "nope", "f", "count"} {
				if got, err = SetProp(got, tc.at, name, nil); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(got, doc) {
				t.Errorf("removing every property gave different text:\n%s", got)
			}
		})
	}
	_, err := SetProp(doc, PropTarget{Room: "nope"}, "a", 1)
	wantErr(t, err, "no room")
	_, err = SetProp(doc, PropTarget{Layer: "nope"}, "a", 1)
	wantErr(t, err, `no layer "nope"`)
	_, err = SetProp(doc, PropTarget{Room: "a", Layer: "ground"}, "a", 1)
	wantErr(t, err, "not both")
	_, err = SetProp(doc, PropTarget{}, "", 1)
	wantErr(t, err, "needs a name")
	_, err = SetProp(doc, PropTarget{}, "a", []int{1})
	wantErr(t, err, "got []int")
}

// TestSetLayerKeepsProps: the layer's settings and its properties are edited
// apart.
func TestSetLayerKeepsProps(t *testing.T) {
	doc, err := SetProp([]byte(testWorld), PropTarget{Layer: "back"}, "wind", 0.5)
	if err != nil {
		t.Fatal(err)
	}
	got, err := SetLayer(doc, worldfile.Layer{ID: "back", Kind: worldfile.KindObjects, Name: "Far"})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := mustWorld(t, got).Layers[3].Props.Float("wind"); v != 0.5 {
		t.Errorf("SetLayer changed the properties: %s", got)
	}
	if strings.Replace(string(got), `"Far"`, `"Back"`, 1) != string(doc) {
		t.Errorf("SetLayer changed more than the name:\n%s", got)
	}
}
