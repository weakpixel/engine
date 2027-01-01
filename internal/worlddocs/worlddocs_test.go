package worlddocs

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

// doc is a world with one room; a fresh slice in every call.
func doc(room string) []byte {
	return fmt.Appendf(nil, `{"format":"weakpixel.world","version":0,"defaultRoom":%[1]q,"tileSize":{"x":8,"y":8},
	"layers":[],"tilesets":[],"rooms":[{"id":%[1]q,"position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`, room)
}

func mustDecode(t *testing.T, c *cache, data []byte) *worldfile.File {
	t.Helper()
	f, err := c.decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestDecodeShares(t *testing.T) {
	var c cache
	text := doc("one")
	a := mustDecode(t, &c, text)
	clear(text) // the cache has its own copy
	if mustDecode(t, &c, doc("one")) != a {
		t.Error("the same text was decoded again")
	}
	b := mustDecode(t, &c, doc("two"))
	if b == a || b.DefaultRoom != "two" {
		t.Errorf("another text returned the document %q", b.DefaultRoom)
	}
	// The least recently used goes first.
	mustDecode(t, &c, doc("one"))
	mustDecode(t, &c, doc("three"))
	if len(c.files) != fileCap {
		t.Errorf("%d documents kept, want %d", len(c.files), fileCap)
	}
	if mustDecode(t, &c, doc("one")) != a {
		t.Error("a document used a short time ago was dropped")
	}
	if mustDecode(t, &c, doc("two")) == b {
		t.Error("the document used longest ago was kept")
	}
}

func TestErrorsAreNotKept(t *testing.T) {
	var c cache
	for range 2 {
		if _, err := c.decode([]byte(`{"format":"other"}`)); err == nil || !strings.Contains(err.Error(), "format") {
			t.Errorf("bad document: %v", err)
		}
	}
	if len(c.files) != 0 {
		t.Errorf("%d documents kept after an error", len(c.files))
	}
	f := mustDecode(t, &c, doc("one"))
	if _, err := c.room(f, "none"); err == nil || !strings.Contains(err.Error(), `unknown room "none"`) {
		t.Errorf("unknown room: %v", err)
	}
	bad := mustDecode(t, &c, []byte(strings.Replace(string(doc("one")), `"objects":[]`, `"objects":3`, 1)))
	for range 2 {
		if _, err := c.room(bad, "one"); err == nil {
			t.Error("a room that does not decode has no error")
		}
	}
}

func TestRoomShares(t *testing.T) {
	var c cache
	f := mustDecode(t, &c, doc("one"))
	r, err := c.room(f, "one")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := c.room(f, ""); again != r {
		t.Error("the default room was decoded again")
	}
	// The same room of another File is another Room: the File checks it.
	other, err := worldfile.Decode(doc("one"))
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := c.room(other, "one"); o == r {
		t.Error("two Files share a room")
	}
	runtime.KeepAlive(r)
}

// TestRoomsAreNotKeptAlive: a room nobody uses is freed, and so are the
// entries of a File that is gone.
func TestRoomsAreNotKeptAlive(t *testing.T) {
	var c cache
	func() {
		f, err := worldfile.Decode(doc("gone"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.room(f, "gone"); err != nil {
			t.Fatal(err)
		}
	}()
	runtime.GC()
	for k, e := range c.rooms {
		if k.file.Value() != nil || e.room.Value() != nil {
			t.Error("the cache keeps a File or a Room alive")
		}
	}
	if _, err := c.room(mustDecode(t, &c, doc("one")), "one"); err != nil {
		t.Fatal(err)
	}
	if len(c.rooms) != 1 {
		t.Errorf("%d room entries, want only the one of the File in use", len(c.rooms))
	}
}

func TestConcurrentCallersShare(t *testing.T) {
	var c cache
	const n = 8
	rooms := make([]*worldfile.Room, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			f, err := c.decode(doc("one"))
			if err != nil {
				t.Error(err)
				return
			}
			rooms[i], _ = c.room(f, "one")
		})
	}
	wg.Wait()
	for i, r := range rooms {
		if r == nil || r != rooms[0] {
			t.Errorf("caller %d got its own room", i)
		}
	}
}
