package tilemap

import (
	"strings"
	"testing"
)

func TestWorldDocs(t *testing.T) {
	doc := func(room string) []byte {
		return []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"` + room + `","tileSize":{"x":8,"y":8},
		"layers":[],"tilesets":[],"rooms":[{"id":"` + room + `","position":{"x":0,"y":0},"size":{"x":8,"y":8},"mapLayers":[],"objects":[]}]}`)
	}
	var c worldDocs
	a, err := c.decode("a.world.json", doc("one"))
	if err != nil {
		t.Fatal(err)
	}
	// The same bytes, read again into a new slice, reuse the decoded document.
	if again, _ := c.decode("a.world.json", doc("one")); again != a {
		t.Error("the same document was decoded again")
	}
	// Changed bytes (a hot reload) are decoded again and replace the entry.
	changed, err := c.decode("a.world.json", doc("two"))
	if err != nil || changed == a || changed.DefaultRoom != "two" {
		t.Fatalf("changed document = %v, %v", changed, err)
	}
	if len(c.entries) != 1 {
		t.Errorf("%d entries for one path", len(c.entries))
	}
	// The same bytes at another path are another document.
	b, _ := c.decode("b.world.json", doc("two"))
	if b == changed {
		t.Error("two paths share a document")
	}
	// At most worldDocCap documents; the least recently used goes first.
	if got, _ := c.decode("a.world.json", doc("two")); got != changed {
		t.Error("a was not kept")
	}
	c.decode("c.world.json", doc("one"))
	if len(c.entries) != worldDocCap || c.entries[1].path != "a.world.json" {
		t.Errorf("entries after eviction = %v, want c then a", paths(c.entries))
	}
	// A document that fails to decode is reported and not kept.
	if _, err := c.decode("d.world.json", []byte(`{"format":"other"}`)); err == nil || !strings.Contains(err.Error(), "format") {
		t.Errorf("bad document: %v", err)
	}
	if len(c.entries) != worldDocCap || c.entries[0].path != "c.world.json" {
		t.Errorf("entries after a failed decode = %v", paths(c.entries))
	}
}

func paths(entries []worldDoc) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.path)
	}
	return out
}
