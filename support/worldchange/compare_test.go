package worldchange

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

const changeWorld = `{
  "format":"weakpixel.world", "version":0, "name":"World", "defaultRoom":"start",
  "tileSize":{"x":16,"y":16},
  "layers":[
    {"id":"back","kind":"image","effect":{"clear":"#000000"}},
    {"id":"floor","kind":"tiles","tilesets":["terrain"]},
    {"id":"actors","kind":"objects"}
  ],
  "tilesets":[{"id":"terrain","source":"terrain.tsj"}],
  "rooms":[
    {"id":"start","position":{"x":0,"y":0},"size":{"x":64,"y":64},"layers":{"floor":{"cellOrigin":{"x":0,"y":0},"width":1,"height":1,"tiles":[0]}},"objects":[{"id":"hero","layer":"actors","components":{"Transform":{"Pos":{"X":1}}}}]},
    {"id":"loft","position":{"x":64,"y":0},"size":{"x":64,"y":64},"objects":[]}
  ]
}`

func change(t *testing.T, next string) Set {
	t.Helper()
	got, err := CompareText([]byte(changeWorld), []byte(next))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCompareText(t *testing.T) {
	for _, tt := range []struct {
		name     string
		edit     func(string) string
		kind     Kind
		room     string
		roomKind Kind
	}{
		{name: "formatting only", edit: func(s string) string { return strings.ReplaceAll(s, " ", "  ") }},
		{name: "script", edit: func(s string) string {
			return strings.Replace(s, `"name":"World"`, `"name":"World","script":"caves/lib/setup"`, 1)
		}, kind: Metadata},
		{name: "effect", edit: func(s string) string { return strings.Replace(s, `"#000000"`, `"#ffffff"`, 1) }, kind: LayerPresentation, room: "start", roomKind: LayerPresentation},
		{name: "y sort", edit: func(s string) string {
			return strings.Replace(s, `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","ySort":true}`, 1)
		}, kind: LayerBand, room: "start", roomKind: LayerBand},
		{name: "on the screen", edit: func(s string) string {
			return strings.Replace(s, `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","screen":true}`, 1)
		}, room: "start", roomKind: RoomObjects},
		{name: "layer order", edit: func(s string) string {
			old := `{"id":"back","kind":"image","effect":{"clear":"#000000"}},
    {"id":"floor","kind":"tiles","tilesets":["terrain"]}`
			next := `{"id":"floor","kind":"tiles","tilesets":["terrain"]},
    {"id":"back","kind":"image","effect":{"clear":"#000000"}}`
			return strings.Replace(s, old, next, 1)
		}, kind: LayerTopology},
		{name: "room position", edit: func(s string) string { return strings.Replace(s, `"x":64,"y":0`, `"x":80,"y":0`, 1) }, room: "loft", roomKind: RoomPlacement},
		{name: "room size", edit: func(s string) string {
			return strings.Replace(s, `"size":{"x":64,"y":64}`, `"size":{"x":80,"y":64}`, 1)
		}, room: "start", roomKind: Metadata},
		{name: "tiles", edit: func(s string) string { return strings.Replace(s, `"tiles":[0]`, `"tiles":[1]`, 1) }, room: "start", roomKind: RoomTiles},
		{name: "tile flip", edit: func(s string) string {
			return strings.Replace(s, `"tiles":[0]`, `"tiles":[{"id":0,"flip":["horizontal"]}]`, 1)
		}, room: "start", roomKind: RoomTiles},
		{name: "tile erased", edit: func(s string) string { return strings.Replace(s, `"tiles":[0]`, `"tiles":[null]`, 1) }, room: "start", roomKind: RoomTiles},
		{name: "same tile written another way", edit: func(s string) string {
			return strings.Replace(s, `"tiles":[0]`, `"tiles":[{"id":0}]`, 1)
		}},
		{name: "tile rectangle", edit: func(s string) string {
			return strings.Replace(s, `"cellOrigin":{"x":0,"y":0}`, `"cellOrigin":{"x":1,"y":0}`, 1)
		}, room: "start", roomKind: RoomGeometry},
		{name: "objects", edit: func(s string) string { return strings.Replace(s, `"X":1`, `"X":2`, 1) }, room: "start", roomKind: RoomObjects},
		{name: "new room", edit: func(s string) string {
			old := `    {"id":"loft","position":{"x":64,"y":0},"size":{"x":64,"y":64},"objects":[]}
  ]`
			next := `    {"id":"loft","position":{"x":64,"y":0},"size":{"x":64,"y":64},"objects":[]},
    {"id":"new","position":{"x":0,"y":64},"size":{"x":64,"y":64},"objects":[]}
  ]`
			return strings.Replace(s, old, next, 1)
		}, kind: RoomTopology},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := change(t, tt.edit(changeWorld))
			if got.Kind != tt.kind {
				t.Errorf("world kind = %v, want %v", got.Kind, tt.kind)
			}
			if tt.room == "" {
				return
			}
			rc, ok := got.Rooms[tt.room]
			if !ok || rc.Kind != tt.roomKind {
				t.Errorf("room %q = %+v, want %v", tt.room, rc, tt.roomKind)
			}
		})
	}
}

// TestCombinedChange: a room's own change does not hide what the layers
// changed for it.
func TestCombinedChange(t *testing.T) {
	next := strings.Replace(changeWorld, `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects"},{"id":"top","kind":"objects"}`, 1)
	next = strings.Replace(next, `"tiles":[0]`, `"tiles":[1]`, 1)
	got := change(t, next)
	if k := got.Rooms["start"].Kind; k != LayerTopology|RoomTiles {
		t.Errorf("start = %v, want the layers and the tiles", k)
	}
	if k := got.Rooms["loft"].Kind; k != LayerTopology {
		t.Errorf("loft = %v, want the layers", k)
	}
}

// TestCompareInvalidRoom: Compare follows a room that breaks and one that is
// repaired, and an invalid room that stays the same is no change.
func TestCompareInvalidRoom(t *testing.T) {
	file := func(text string) *worldfile.File {
		f, err := worldfile.Decode([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	broken := strings.Replace(changeWorld, `"tiles":[0]`, `"tiles":[0,0]`, 1)
	for _, tt := range []struct {
		name, old, next string
		want            bool
	}{
		{"breaks", changeWorld, broken, true},
		{"repaired", broken, changeWorld, true},
		{"stays broken", broken, strings.Replace(broken, `"World"`, `"Other"`, 1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Compare(file(tt.old), file(tt.next))
			if err != nil {
				t.Fatal(err)
			}
			if k := got.Rooms["start"].Kind; k.Has(RoomGeometry|RoomTiles|RoomObjects) != tt.want || !tt.want && k != 0 {
				t.Errorf("start = %v, changed in every part: want %v", k, tt.want)
			}
			if k := got.Rooms["loft"].Kind; k != 0 {
				t.Errorf("loft = %v, want no change", k)
			}
		})
	}
}

func TestCompareTextRejectsInvalidRoom(t *testing.T) {
	_, err := CompareText([]byte(changeWorld), []byte(strings.Replace(changeWorld, `"objects":[]`, `"objects":{}`, 1)))
	if err == nil {
		t.Fatal("CompareText accepted an invalid world")
	}
}

// BenchmarkCompareObjectMove is what an editor pays for a dragged object in a
// room with many cells, besides decoding the document.
func BenchmarkCompareObjectMove(b *testing.B) {
	const w, h = 700, 60
	tiles := strings.TrimSuffix(strings.Repeat("0,null,null,", w*h/3), ",")
	text := strings.Replace(changeWorld, `"width":1,"height":1,"tiles":[0]`, fmt.Sprintf(`"width":%d,"height":%d,"tiles":[%s]`, w, h, tiles), 1)
	decode := func(text string) *worldfile.File {
		f, err := worldfile.Decode([]byte(text))
		if err != nil {
			b.Fatal(err)
		}
		return f
	}
	old, next := decode(text), decode(strings.Replace(text, `"X":1`, `"X":2`, 1))
	b.ReportAllocs()
	for b.Loop() {
		set, err := Compare(old, next)
		if err != nil || set.Rooms["start"].Kind != RoomObjects {
			b.Fatalf("%+v, %v", set, err)
		}
	}
}
