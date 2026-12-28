package worldedit

import (
	"bytes"
	"testing"
)

func TestSetBorders(t *testing.T) {
	doc := []byte(testWorld)
	world, err := SetWorldBorders(doc, "open")
	if err != nil {
		t.Fatal(err)
	}
	room, err := SetRoomBorders(world, "b", "closed")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, room)
	for id, want := range map[string]string{"a": "open", "b": "closed"} {
		if r, _ := f.RoomRef(id); f.BordersOf(r) != want {
			t.Errorf("room %s is %s, want %s", id, f.BordersOf(r), want)
		}
	}
	if back, err := SetRoomBorders(room, "b", ""); err != nil || !bytes.Equal(back, world) {
		t.Errorf("removing the room's gave different text (err %v):\n%s", err, back)
	}
	if back, err := SetWorldBorders(world, ""); err != nil || !bytes.Equal(back, doc) {
		t.Errorf("removing the world's gave different text (err %v):\n%s", err, back)
	}
	_, err = SetWorldBorders(doc, "ajar")
	wantErr(t, err, `borders: unknown value "ajar"`)
	_, err = SetRoomBorders(doc, "b", "ajar")
	wantErr(t, err, "rooms[b].borders")
	_, err = SetRoomBorders(doc, "nope", "open")
	wantErr(t, err, "no room")
}
