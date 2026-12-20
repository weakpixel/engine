package worldedit

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRoomText(t *testing.T) {
	doc := []byte(testWorld)
	got, err := RoomText(doc, "c")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte(`{"id": "c"`)) || !bytes.HasSuffix(got, []byte(`]}`)) {
		t.Errorf("RoomText = %s, want room c's object", got)
	}
	got[0] = 'X'
	if doc[bytes.Index(doc, []byte(`{"id": "c"`))] != '{' {
		t.Error("RoomText shares memory with the document")
	}
	_, err = RoomText(doc, "nope")
	wantErr(t, err, `worldedit: no room "nope"`)
}

func TestEditRoom(t *testing.T) {
	doc := []byte(testWorld)
	rename := func(room []byte) ([]byte, error) {
		return bytes.Replace(room, []byte(`"id": "tree"`), []byte(`"id": "oak"`), 1), nil
	}
	got, err := EditRoom(doc, "c", rename)
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	r, err := f.Room("c")
	if err != nil {
		t.Fatal(err)
	}
	if r.Objects[0].ID != "oak" {
		t.Errorf("object id %q, want oak", r.Objects[0].ID)
	}
	i := bytes.Index(doc, []byte(`{"id": "c"`))
	if string(got[:i]) != string(doc[:i]) {
		t.Error("the rooms before c changed")
	}

	bad := []struct {
		name string
		room string
		f    func([]byte) ([]byte, error)
		want string
	}{
		{"unknown room", "nope", rename, `no room "nope"`},
		{"f fails", "c", func([]byte) ([]byte, error) { return nil, errors.New("boom") }, "boom"},
		{"id changed", "c", func(r []byte) ([]byte, error) {
			return bytes.Replace(r, []byte(`"id": "c"`), []byte(`"id": "d"`), 1), nil
		}, "may not change its id"},
		{"not an object", "c", func([]byte) ([]byte, error) { return []byte(`[]`), nil }, "not a JSON object"},
		{"invalid world", "c", func(r []byte) ([]byte, error) {
			return bytes.Replace(r, []byte(`"layer": "front"`), []byte(`"layer": "nope"`), 1), nil
		}, "makes the world invalid"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := EditRoom(doc, c.room, c.f)
			wantErr(t, err, c.want)
			if err != nil && c.name != "f fails" && !strings.HasPrefix(err.Error(), "worldedit: ") {
				t.Errorf("error %q does not start with worldedit: ", err)
			}
		})
	}
}
