package worldchange

import (
	"strings"
	"testing"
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
		{name: "effect", edit: func(s string) string { return strings.Replace(s, `"#000000"`, `"#ffffff"`, 1) }, kind: LayerPresentation, room: "start", roomKind: LayerPresentation},
		{name: "y sort", edit: func(s string) string {
			return strings.Replace(s, `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","ySort":true}`, 1)
		}, kind: LayerBand, room: "start", roomKind: LayerBand},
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

func TestCompareTextRejectsInvalidRoom(t *testing.T) {
	_, err := CompareText([]byte(changeWorld), []byte(strings.Replace(changeWorld, `"objects":[]`, `"objects":{}`, 1)))
	if err == nil {
		t.Fatal("CompareText accepted an invalid world")
	}
}
