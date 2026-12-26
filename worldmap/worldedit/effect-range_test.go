package worldedit

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// rangeWorld has the layers a b c d e; the effect of d covers b and c.
// Room r has an effect of its own on e.
const rangeWorld = `{
  "format": "weakpixel.world", "version": 0, "defaultRoom": "r", "tileSize": { "x": 8, "y": 8 },
  "layers": [
    { "id": "a", "kind": "objects", "name": "A" },
    { "id": "b", "kind": "objects", "name": "B" },
    { "id": "c", "kind": "objects", "name": "C" },
    { "id": "d", "kind": "objects", "name": "D", "effectFrom": "b", "effect": { "clear": "#000000" } },
    { "id": "e", "kind": "objects", "name": "E" }
  ],
  "tilesets": [],
  "rooms": [
    { "id": "r", "position": { "x": 0, "y": 0 }, "size": { "x": 8, "y": 8 }, "effects": { "e": { "clear": "#ffffff" } } }
  ]
}`

// layerRanges writes the layers of doc in order, with those an effect covers
// together in brackets, such as "a [b c d] e".
func layerRanges(t *testing.T, doc []byte) string {
	t.Helper()
	f := mustWorld(t, doc)
	var out []string
	for i, l := range f.Layers {
		id := l.ID
		if by, ok := f.CoveredBy(i); ok && f.EffectRange(by) == i {
			id = "[" + id
		}
		if f.EffectRange(i) != i {
			id += "]"
		}
		out = append(out, id)
	}
	return strings.Join(out, " ")
}

func TestMoveLayerEffectRange(t *testing.T) {
	doc := []byte(rangeWorld)
	if got := layerRanges(t, doc); got != "a [b c d] e" {
		t.Fatalf("start: %s", got)
	}
	for _, tt := range []struct {
		name  string
		id    string
		index int
		want  string // or the error
	}{
		{"the effect's layer forward", "d", 4, "a e [b c d]"},
		{"the effect's layer back", "d", 2, "[b c d] a e"},
		{"the effect's layer to the very back", "d", 0, "[b c d] a e"},
		{"between", "a", 1, "[b a c d] e"},
		{"right behind the effect's layer", "a", 2, "[b c a d] e"},
		{"over all of them", "a", 3, "[b c d] a e"},
		{"the lowest leaves to the back", "b", 0, "b a [c d] e"},
		{"the lowest leaves to the front", "b", 3, "a [c d] b e"},
		{"the lowest changes place inside", "b", 2, "a [c b d] e"},
		{"the middle becomes the lowest", "c", 1, "a [c b d] e"},
		{"the middle leaves", "c", 4, "a [b d] e c"},
		{"with an effect between", "e", 2, `layer "e" has an effect of its own, so it cannot go between the layers that the effect of "d" covers`},
		{"with an effect behind", "e", 1, "a e [b c d]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MoveLayer(doc, tt.id, tt.index)
			if err != nil {
				wantErr(t, err, tt.want)
				return
			}
			if r := layerRanges(t, got); r != tt.want {
				t.Errorf("got %s, want %s", r, tt.want)
			}
		})
	}
}

// TestMoveLayerIntoRange: an effect over several layers cannot go into
// another one, and the last covered layer takes "effectFrom" with it.
func TestMoveLayerIntoRange(t *testing.T) {
	doc := []byte(strings.Replace(rangeWorld, `"rooms": [
    { "id": "r", "position": { "x": 0, "y": 0 }, "size": { "x": 8, "y": 8 }, "effects": { "e": { "clear": "#ffffff" } } }`,
		`"rooms": [
    { "id": "r", "position": { "x": 0, "y": 0 }, "size": { "x": 8, "y": 8 } }`, 1))
	doc, err := CreateLayer(doc, worldfile.Layer{ID: "f", Kind: worldfile.KindObjects, EffectFrom: "e"}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := layerRanges(t, doc); got != "a [b c d] [e f]" {
		t.Fatalf("start: %s", got)
	}
	_, err = MoveLayer(doc, "f", 3)
	wantErr(t, err, `layer "f" has an effect of its own`)
	got, err := MoveLayer(doc, "e", 0)
	if err != nil {
		t.Fatal(err)
	}
	if r := layerRanges(t, got); r != "e a [b c d] f" || strings.Count(string(got), "effectFrom") != 1 {
		t.Errorf("got %s:\n%s", r, got)
	}
}

func TestEffectRangeEdits(t *testing.T) {
	doc := []byte(rangeWorld)
	edit := func(next []byte, err error) func(*testing.T, string) {
		return func(t *testing.T, want string) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			if got := layerRanges(t, next); got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		}
	}
	del := func(doc []byte, ids ...string) ([]byte, error) {
		for _, id := range ids {
			next, _, err := DeleteLayer(doc, id)
			if err != nil {
				return nil, err
			}
			doc = next
		}
		return doc, nil
	}
	edit(RenameLayer(doc, "b", "x"))(t, "a [x c d] e")
	edit(RenameLayer(doc, "d", "x"))(t, "a [b c x] e")
	edit(DuplicateLayer(doc, "d", "x", true))(t, "a [b c d] x e")
	edit(DuplicateLayer(doc, "c", "x", true))(t, "a [b c x d] e")
	edit(DuplicateLayer(doc, "a", "x", true))(t, "a x [b c d] e")
	edit(del(doc, "b"))(t, "a [c d] e")
	edit(del(doc, "c"))(t, "a [b d] e")
	edit(del(doc, "b", "c"))(t, "a d e")
	edit(del(doc, "d"))(t, "a b c e")
	d, _ := mustWorld(t, doc).Layer("d")
	l := *d
	l.EffectFrom = "a"
	edit(SetLayer(doc, l))(t, "[a b c d] e")
	l.EffectFrom = ""
	edit(SetLayer(doc, l))(t, "a b c d e")

	_, err := SetRoomEffect(doc, "r", "c", &worldfile.RoomEffect{Clear: "#ffffff"})
	wantErr(t, err, `the effect of layer "d" covers this layer, but room "r" has an effect on it`)
}

// TestRemoveLayerEffectRange: without its effect a layer covers no other,
// unless a room keeps an effect of its own on it.
func TestRemoveLayerEffectRange(t *testing.T) {
	inRoom := strings.Replace(rangeWorld, `"e": { "clear": "#ffffff" }`, `"d": { "clear": "#ffffff" }`, 1)
	for _, tt := range []struct {
		name, doc string
		keepRooms bool
		want      string
	}{
		{"no room has one", rangeWorld, true, "a b c d e"},
		{"a room keeps its own", inRoom, true, "a [b c d] e"},
		{"the rooms' go too", inRoom, false, "a b c d e"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := RemoveLayerEffect([]byte(tt.doc), "d", tt.keepRooms)
			if err != nil {
				t.Fatal(err)
			}
			if got := layerRanges(t, out); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
