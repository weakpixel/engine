package worldedit

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

func TestMoveRoom(t *testing.T) {
	doc := []byte(testWorld)
	got, err := MoveRoom(doc, "b", worldfile.Vec{X: -16, Y: 8})
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := mustWorld(t, got).RoomRef("b")
	if ref.Position != (worldfile.Vec{X: -16, Y: 8}) || ref.Size != (worldfile.Vec{X: 64, Y: 32}) {
		t.Errorf("room %+v", ref)
	}
	if roomText(t, got, "c") != roomText(t, doc, "c") {
		t.Error("room c changed")
	}
	_, err = MoveRoom(doc, "nope", worldfile.Vec{})
	wantErr(t, err, "no room")
}

func TestCreateRoom(t *testing.T) {
	doc := []byte(testWorld)
	got, err := CreateRoom(doc, "d", worldfile.Vec{X: 192}, worldfile.Vec{X: 32, Y: 16})
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if len(f.Rooms) != 4 {
		t.Fatalf("%d rooms", len(f.Rooms))
	}
	r, err := f.Room("d")
	if err != nil || r.Position.X != 192 || r.Size != (worldfile.Vec{X: 32, Y: 16}) || len(r.Layers) != 0 || len(r.Objects) != 0 {
		t.Errorf("room %+v, %v", r, err)
	}
	if !strings.HasPrefix(string(got), strings.TrimSuffix(testWorld, "\n  ]\n}")) {
		t.Error("the text before the new room changed")
	}
	// Undo: deleting the appended room restores the text? The new text is
	// the old one plus the record.
	_, err = CreateRoom(doc, "b", worldfile.Vec{}, worldfile.Vec{X: 1, Y: 1})
	wantErr(t, err, "already has a room")
	_, err = CreateRoom(doc, "", worldfile.Vec{}, worldfile.Vec{X: 1, Y: 1})
	wantErr(t, err, "needs an id")
	_, err = CreateRoom(doc, "d", worldfile.Vec{}, worldfile.Vec{X: 0, Y: 1})
	wantErr(t, err, "positive")
	_, err = CreateRoom(doc, "d", worldfile.Vec{}, worldfile.Vec{X: 1, Y: -1})
	wantErr(t, err, "positive")
}

func TestResizeRoom(t *testing.T) {
	doc := []byte(testWorld)
	shifts := []LayerShift{{Layer: "ground", CellOrigin: worldfile.Point{X: -2}}, {Layer: "data", CellOrigin: worldfile.Point{X: -2}}}
	edits := []ObjectEdit{
		{ID: "rock", Component: "Transform", JSON: []byte(`{"Pos":{"X":20,"Y":4}}`)},
		{ID: "sign", Component: "Transform", JSON: []byte(`{"Pos":{"X":16}}`)},
	}
	got, err := ResizeRoom(doc, "b", worldfile.Vec{X: 48}, worldfile.Vec{X: 80, Y: 32}, shifts, edits)
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	r, err := f.Room("b")
	if err != nil {
		t.Fatal(err)
	}
	if r.Position.X != 48 || r.Size.X != 80 {
		t.Errorf("room %v %v", r.Position, r.Size)
	}
	if l := r.Layers["ground"]; l.CellOrigin.X != -2 {
		t.Errorf("layer %+v", l)
	}
	if l := r.Layers["data"]; l.CellOrigin.X != -2 {
		t.Errorf("data %+v", l)
	}
	// A room without cells in a layer skips its shift.
	if got, err := ResizeRoom(doc, "a", worldfile.Vec{X: -8}, worldfile.Vec{X: 72, Y: 32}, shifts, nil); err != nil {
		t.Error(err)
	} else if r, _ := mustWorld(t, got).Room("a"); len(r.Layers) != 0 {
		t.Errorf("room a got %+v", r.Layers)
	}
	if !strings.Contains(string(r.Objects[0].Record), `"X":20`) && !strings.Contains(string(r.Objects[0].Record), `"X": 20`) {
		t.Errorf("rock %s", r.Objects[0].Record)
	}
	if roomText(t, got, "c") != roomText(t, doc, "c") {
		t.Error("room c changed")
	}

	t.Run("instance override is created where it had none", func(t *testing.T) {
		withInstance := strings.Replace(testWorld, `{"id": "sign",`, `{"id": "inst", "layer": "actors", "prefab": "p.prefab.json"}, {"id": "sign",`, 1)
		got, err := ResizeRoom([]byte(withInstance), "b", worldfile.Vec{X: 48}, worldfile.Vec{X: 80, Y: 32}, nil,
			[]ObjectEdit{{ID: "inst", Component: "Transform", JSON: []byte(`{"Pos":{"X":9}}`), Override: true}})
		if err != nil {
			t.Fatal(err)
		}
		r, _ := mustWorld(t, got).Room("b")
		var rec struct {
			Components map[string]map[string]map[string]float64
		}
		for _, o := range r.Objects {
			if o.ID == "inst" {
				if err := jsonUnmarshal(o.Record, &rec); err != nil || rec.Components["Transform"]["Pos"]["X"] != 9 {
					t.Errorf("inst %s: %v", o.Record, err)
				}
			}
		}
	})

	_, err = ResizeRoom(doc, "b", worldfile.Vec{}, worldfile.Vec{X: 0, Y: 8}, nil, nil)
	wantErr(t, err, "positive")
	_, err = ResizeRoom(doc, "b", worldfile.Vec{}, worldfile.Vec{X: 8, Y: 8}, []LayerShift{{Layer: "nope"}}, nil)
	wantErr(t, err, "no layer")
	_, err = ResizeRoom(doc, "b", worldfile.Vec{}, worldfile.Vec{X: 8, Y: 8}, []LayerShift{{Layer: "sky"}}, nil)
	wantErr(t, err, "not a tiles layer")
	_, err = ResizeRoom(doc, "b", worldfile.Vec{}, worldfile.Vec{X: 8, Y: 8}, nil, []ObjectEdit{{ID: "nope", Component: "Transform", JSON: []byte(`{}`)}})
	wantErr(t, err, "no object")
	_, err = ResizeRoom(doc, "nope", worldfile.Vec{}, worldfile.Vec{X: 8, Y: 8}, nil, nil)
	wantErr(t, err, "no room")
}

func TestMoveRooms(t *testing.T) {
	doc := []byte(testWorld)
	got, err := MoveRooms(doc, []RoomPosition{{"c", worldfile.Vec{X: 160, Y: 32}}, {"b", worldfile.Vec{X: -16, Y: 8}}})
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	for id, want := range map[string]worldfile.Vec{"b": {X: -16, Y: 8}, "c": {X: 160, Y: 32}} {
		if ref, _ := f.RoomRef(id); ref.Position != want {
			t.Errorf("room %s at %v, want %v", id, ref.Position, want)
		}
	}
	one, _ := MoveRoom(doc, "c", worldfile.Vec{X: 160, Y: 32})
	if both, _ := MoveRoom(one, "b", worldfile.Vec{X: -16, Y: 8}); string(both) != string(got) {
		t.Error("the text differs from one move after the other")
	}
	for _, tc := range []struct {
		name  string
		moves []RoomPosition
		want  string
	}{
		{"none", nil, "no room to move"},
		{"unknown", []RoomPosition{{Room: "b"}, {Room: "nope"}}, `no room "nope"`},
		{"twice", []RoomPosition{{Room: "b"}, {Room: "b"}}, `room "b" is moved twice`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := MoveRooms(doc, tc.moves)
			wantErr(t, err, tc.want)
		})
	}
}
