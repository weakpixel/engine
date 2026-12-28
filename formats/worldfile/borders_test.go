package worldfile

import (
	"fmt"
	"strings"
	"testing"
)

func bordersDoc(world, room string) []byte {
	return fmt.Appendf(nil, `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8}%s,"layers":[],"tilesets":[],
		"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8}%s,"objects":[]}]}`, world, room)
}

func TestBorders(t *testing.T) {
	const open, closed = `,"borders":"open"`, `,"borders":"closed"`
	for _, tc := range []struct{ name, world, room, want string }{
		{"missing", "", "", BordersClosed},
		{"inherited", open, "", BordersOpen},
		{"room opens", closed, open, BordersOpen},
		{"room closes", open, closed, BordersClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := Decode(bordersDoc(tc.world, tc.room))
			if err != nil {
				t.Fatal(err)
			}
			if got := f.BordersOf(&f.Rooms[0]); got != tc.want {
				t.Errorf("borders %q, want %q", got, tc.want)
			}
		})
	}
	_, err := Decode(bordersDoc(`,"borders":"ajar"`, `,"borders":"wide"`))
	if err == nil {
		t.Fatal("unknown values are accepted")
	}
	for _, want := range []string{`borders: unknown value "ajar", want one of open, slide, closed`, `rooms[a].borders: unknown value "wide"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}
