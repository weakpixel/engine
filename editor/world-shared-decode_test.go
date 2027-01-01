package editor

import (
	"testing"

	"github.com/weakpixel/engine/internal/worlddocs"
)

// TestWorldEditDecodesOnce: after an edit the session and the game use the
// very same decoded world, and the session holds the room for the next edit.
// Decoding a big room again is most of what an edit costs.
func TestWorldEditDecodesOnce(t *testing.T) {
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", worldObject("hero", "actors", 1, 0, 2)))
	before := f.s.world.decoded
	if err := f.s.Apply([]byte(worldText(startAt, "[0]", worldObject("hero", "actors", 9, 0, 2)))); err != nil {
		t.Fatal(err)
	}
	w := f.s.world
	if w.decoded == nil || w.decoded == before {
		t.Fatal("the session did not take the room of the new text")
	}
	if r, err := worlddocs.Room(w.file, "start"); err != nil || r != w.decoded {
		t.Errorf("the session's room is not the shared one (%v)", err)
	}
	for range 60 {
		f.update()
		if w.maps["start"].room.WorldFile() == w.file {
			return
		}
	}
	t.Error("the game decoded the text of the edit again")
}
