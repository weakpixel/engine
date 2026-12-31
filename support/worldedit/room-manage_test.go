package worldedit

import (
	"bytes"
	"slices"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

// exitWorld has rooms "hall", "loft" and "cave"; "loft" is the default.
// Exits go to loft from hall (own and a prefab part), from cave, and to
// another world's loft.
const exitWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "loft",
  "tileSize": {"x": 8, "y": 8},
  "layers": [{"id": "main", "kind": "objects"}],
  "tilesets": [],
  "rooms": [
    {"id": "hall", "name": "Hall", "position": {"x": 0, "y": 0}, "size": {"x": 64, "y": 32},
      "objects": [
        {"id": "up", "layer": "main", "components": {"RoomExit": {"Target": "loft", "World": "", "Spawn": "s"}}},
        {"id": "door", "prefab": "door.prefab.json", "children": {"trigger": {"RoomExit": {"Target": "loft"}}}},
        {"id": "away", "components": {"RoomExit": {"Target": "loft", "World": "other.world.json"}}}
      ]},
    {"id": "loft", "position": {"x": 64, "y": 0}, "size": {"x": 64, "y": 32},
      "objects": [{"id": "stay", "components": {"RoomExit": {"Target": "loft"}}}]},
    {"id": "cave", "position": {"x": 128, "y": 0}, "size": {"x": 64, "y": 32},
      "objects": [{"components": {"RoomExit": {"Target": "loft"}}}]}
  ]
}`

func roomIDs(f *worldfile.File) []string {
	var ids []string
	for _, r := range f.Rooms {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRenameRoom(t *testing.T) {
	doc := []byte(exitWorld)
	got, err := RenameRoom(doc, "loft", "attic")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if !slices.Equal(roomIDs(f), []string{"hall", "attic", "cave"}) || f.DefaultRoom != "attic" {
		t.Errorf("rooms %v, default %q", roomIDs(f), f.DefaultRoom)
	}
	if n := bytes.Count(got, []byte(`"Target": "attic"`)); n != 4 {
		t.Errorf("%d exits go to attic, want 4 (hall's own and part, loft's, cave's):\n%s", n, got)
	}
	if !bytes.Contains(got, []byte(`{"Target": "loft", "World": "other.world.json"}`)) {
		t.Error("the exit to another world's loft was rewritten")
	}

	if same, err := RenameRoom(doc, "loft", "loft"); err != nil || !bytes.Equal(same, doc) {
		t.Errorf("a rename to the same id changed the text (err %v)", err)
	}
	bad := []struct{ name, id, newID, want string }{
		{"unknown", "x", "y", `no room "x"`},
		{"empty", "loft", "", "a room needs an id"},
		{"taken", "loft", "cave", `already has a room "cave"`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := RenameRoom(doc, c.id, c.newID)
			wantErr(t, err, c.want)
		})
	}
}

func TestDeleteRoom(t *testing.T) {
	doc := []byte(exitWorld)
	got, dangling, err := DeleteRoom(doc, "loft")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if !slices.Equal(roomIDs(f), []string{"hall", "cave"}) || f.DefaultRoom != "hall" {
		t.Errorf("rooms %v, default %q", roomIDs(f), f.DefaultRoom)
	}
	want := []ExitRef{{"hall", "up", ""}, {"hall", "door", "trigger"}, {"cave", "[0]", ""}}
	if !slices.Equal(dangling, want) {
		t.Errorf("dangling exits = %v, want %v", dangling, want)
	}

	// Deleting the first room moves the default to the second.
	first, err := SetDefaultRoom(doc, "hall")
	if err != nil {
		t.Fatal(err)
	}
	got, dangling, err = DeleteRoom(first, "hall")
	if err != nil || len(dangling) != 0 {
		t.Fatalf("err %v, dangling %v", err, dangling)
	}
	if f := mustWorld(t, got); f.DefaultRoom != "loft" {
		t.Errorf("default %q, want loft", f.DefaultRoom)
	}

	_, _, err = DeleteRoom(doc, "x")
	wantErr(t, err, `no room "x"`)
	one, _, err := DeleteRoom(got, "loft")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = DeleteRoom(one, "cave")
	wantErr(t, err, `room "cave" is the world's only room`)
}

func TestDuplicateRoom(t *testing.T) {
	doc := []byte(exitWorld)
	got, err := DuplicateRoom(doc, "hall", "hall2", worldfile.Vec{X: 0, Y: 64})
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if !slices.Equal(roomIDs(f), []string{"hall", "loft", "cave", "hall2"}) {
		t.Fatalf("rooms %v", roomIDs(f))
	}
	ref, _ := f.RoomRef("hall2")
	if ref.Name != "Hall" || ref.Position != (worldfile.Vec{X: 0, Y: 64}) || ref.Size != (worldfile.Vec{X: 64, Y: 32}) {
		t.Errorf("copy = %+v", ref)
	}
	r, err := f.Room("hall2")
	if err != nil || len(r.Objects) != 3 || r.Objects[0].ID != "up" {
		t.Errorf("copy objects = %+v (err %v)", r, err)
	}
	if !bytes.Contains(got, []byte(`{"id": "hall2", "name": "Hall", "position": {"x": 0, "y": 64}, "size"`)) {
		t.Errorf("the copy does not keep the original's layout:\n%s", got)
	}
	if !bytes.HasPrefix(got, doc[:bytes.LastIndex(doc, []byte("\n  ]"))]) {
		t.Error("the rooms before the copy changed")
	}

	bad := []struct{ name, id, newID, want string }{
		{"unknown", "x", "y", `no room "x"`},
		{"empty", "hall", "", "a room needs an id"},
		{"taken", "hall", "cave", `already has a room "cave"`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := DuplicateRoom(doc, c.id, c.newID, worldfile.Vec{})
			wantErr(t, err, c.want)
		})
	}
}

func TestRoomNameAndDefault(t *testing.T) {
	doc := []byte(exitWorld)
	got, err := SetRoomName(doc, "loft", "The Loft")
	if err != nil {
		t.Fatal(err)
	}
	if ref, _ := mustWorld(t, got).RoomRef("loft"); ref.Name != "The Loft" {
		t.Errorf("name %q", ref.Name)
	}
	got, err = SetRoomName(doc, "hall", "")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte(`"name"`)) {
		t.Error("an empty name is still written")
	}
	got, err = SetDefaultRoom(doc, "cave")
	if err != nil || mustWorld(t, got).DefaultRoom != "cave" {
		t.Errorf("default room not set (err %v)", err)
	}
	_, err = SetRoomName(doc, "x", "X")
	wantErr(t, err, `no room "x"`)
	_, err = SetDefaultRoom(doc, "x")
	wantErr(t, err, `no room "x"`)
}

func TestDeleteRooms(t *testing.T) {
	doc := []byte(exitWorld)
	for _, tc := range []struct {
		name     string
		ids      []string
		left     []string
		dangling []ExitRef
	}{
		{"exits between deleted rooms are gone", []string{"cave", "loft"}, []string{"hall"}, []ExitRef{{"hall", "up", ""}, {"hall", "door", "trigger"}}},
		{"named twice", []string{"loft", "loft"}, []string{"hall", "cave"}, []ExitRef{{"hall", "up", ""}, {"hall", "door", "trigger"}, {"cave", "[0]", ""}}},
		{"the default room goes", []string{"hall", "loft"}, []string{"cave"}, []ExitRef{{"cave", "[0]", ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, dangling, err := DeleteRooms(doc, tc.ids)
			if err != nil {
				t.Fatal(err)
			}
			f := mustWorld(t, got)
			if !slices.Equal(roomIDs(f), tc.left) || !slices.Contains(tc.left, f.DefaultRoom) {
				t.Errorf("rooms %v with default %q, want %v", roomIDs(f), f.DefaultRoom, tc.left)
			}
			if !slices.Equal(dangling, tc.dangling) {
				t.Errorf("dangling exits %v, want %v", dangling, tc.dangling)
			}
		})
	}
	for _, tc := range []struct {
		name string
		ids  []string
		want string
	}{
		{"none", nil, "no room to delete"},
		{"unknown", []string{"loft", "x"}, `no room "x"`},
		{"every room", []string{"hall", "loft", "cave"}, "a world keeps at least one room"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := DeleteRooms(doc, tc.ids)
			wantErr(t, err, tc.want)
		})
	}
}

// Exits among the copied rooms lead to the copies, the others stay.
func TestDuplicateRooms(t *testing.T) {
	doc := []byte(exitWorld)
	got, err := DuplicateRooms(doc, []RoomCopy{
		{Room: "hall", ID: "hall-1", Position: worldfile.Vec{X: 0, Y: 64}},
		{Room: "loft", ID: "loft-1", Position: worldfile.Vec{X: 64, Y: 64}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if want := []string{"hall", "loft", "cave", "hall-1", "loft-1"}; !slices.Equal(roomIDs(f), want) {
		t.Fatalf("rooms %v, want %v", roomIDs(f), want)
	}
	w, err := open(got)
	if err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string][]ExitRef{
		"loft":   {{"hall", "up", ""}, {"hall", "door", "trigger"}, {"loft", "stay", ""}, {"cave", "[0]", ""}},
		"loft-1": {{"hall-1", "up", ""}, {"hall-1", "door", "trigger"}, {"loft-1", "stay", ""}},
	} {
		exits, err := w.exitsTo(target)
		if err != nil {
			t.Fatal(err)
		}
		var refs []ExitRef
		for _, e := range exits {
			refs = append(refs, e.ref)
		}
		if !slices.Equal(refs, want) {
			t.Errorf("exits to %s: %v, want %v", target, refs, want)
		}
	}
	if !bytes.HasPrefix(got, doc[:bytes.LastIndex(doc, []byte("\n  ]"))]) {
		t.Error("the rooms before the copies changed")
	}

	// A room copied without the target of its exits still leads to it.
	got, err = DuplicateRooms(doc, []RoomCopy{{Room: "cave", ID: "cave-1", Position: worldfile.Vec{Y: 64}}})
	if err != nil {
		t.Fatal(err)
	}
	if w, err = open(got); err != nil {
		t.Fatal(err)
	}
	if exits, _ := w.exitsTo("loft"); len(exits) != 5 {
		t.Errorf("%d exits to loft, want 5", len(exits))
	}

	_, err = DuplicateRooms(doc, nil)
	wantErr(t, err, "no room to copy")
	_, err = DuplicateRooms(doc, []RoomCopy{{Room: "hall", ID: "a"}, {Room: "hall", ID: "b"}})
	wantErr(t, err, `room "hall" is copied twice`)
	_, err = DuplicateRooms(doc, []RoomCopy{{Room: "hall", ID: "a"}, {Room: "loft", ID: "a"}})
	wantErr(t, err, `already has a room "a"`)
}
