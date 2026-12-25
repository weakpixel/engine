package worldedit

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// effectsWorld is testWorld with an effect on the layer front and a clear
// color of its own in room a.
func effectsWorld(t *testing.T) string {
	t.Helper()
	doc := strings.Replace(testWorld, `{"id": "front", "kind": "objects"}`,
		`{"id": "front", "kind": "objects", "effect": {"clear": "#ffffff"}}`, 1)
	got, err := SetRoomEffect([]byte(doc), "a", "front", &worldfile.RoomEffect{Clear: "#101030"})
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func roomEffects(t *testing.T, doc []byte, room string) map[string]worldfile.RoomEffect {
	t.Helper()
	r, err := mustWorld(t, doc).Room(room)
	if err != nil {
		t.Fatal(err)
	}
	return r.Effects
}

func TestSetRoomEffect(t *testing.T) {
	doc := []byte(effectsWorld(t))
	if fx := roomEffects(t, doc, "a"); len(fx) != 1 || fx["front"].Clear != "#101030" || fx["front"].Params != nil {
		t.Fatalf("effects %+v", fx)
	}
	// The whole entry is replaced.
	params := [4]float32{0, 0.5, 0, 0}
	got, err := SetRoomEffect(doc, "a", "front", &worldfile.RoomEffect{Params: &params})
	if err != nil {
		t.Fatal(err)
	}
	if fx := roomEffects(t, got, "a")["front"]; fx.Clear != "" || fx.Params == nil || *fx.Params != params {
		t.Errorf("entry %+v", fx)
	}
	if roomText(t, got, "b") != roomText(t, doc, "b") {
		t.Error("another room changed")
	}

	for name, fx := range map[string]*worldfile.RoomEffect{"nil": nil, "empty": {}} {
		got, err := SetRoomEffect(doc, "a", "front", fx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), `"effects"`) {
			t.Errorf("%s left the effects:\n%s", name, got)
		}
		if again, err := SetRoomEffect(got, "a", "front", fx); err != nil || string(again) != string(got) {
			t.Errorf("%s twice: %v", name, err)
		}
	}

	set := &worldfile.RoomEffect{Clear: "#000000"}
	_, err = SetRoomEffect(doc, "nope", "front", set)
	wantErr(t, err, "nope")
	_, err = SetRoomEffect(doc, "a", "nope", set)
	wantErr(t, err, `no layer "nope"`)
	if _, err = SetRoomEffect(doc, "a", "back", set); err != nil {
		t.Errorf("a layer without an effect in the world: %v", err)
	}
	_, err = SetRoomEffect(doc, "a", "front", &worldfile.RoomEffect{Off: true, Clear: "#000000"})
	wantErr(t, err, "off with other fields")
	_, err = SetRoomEffect(doc, "a", "front", &worldfile.RoomEffect{Clear: "dark"})
	wantErr(t, err, `color "dark"`)
}

// TestRoomEffectKeepsLayerEffect: a layer keeps its effect while a room has
// values for it, until ClearRoomEffects removes them everywhere.
func TestRoomEffectKeepsLayerEffect(t *testing.T) {
	doc, err := SetRoomEffect([]byte(effectsWorld(t)), "c", "front", &worldfile.RoomEffect{Clear: "#000000"})
	if err != nil {
		t.Fatal(err)
	}
	front := worldfile.Layer{ID: "front", Kind: worldfile.KindObjects}
	_, err = SetLayer(doc, front)
	wantErr(t, err, "effect of their own on it (a, c)")

	if doc, err = ClearRoomEffects(doc, "front"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), `"effects"`) {
		t.Errorf("effects are left:\n%s", doc)
	}
	if _, err := SetLayer(doc, front); err != nil {
		t.Error(err)
	}
	_, err = ClearRoomEffects(doc, "nope")
	wantErr(t, err, `no layer "nope"`)
}

// TestRemoveLayerEffect: the rooms' own effects go with the world's, or stay
// and look the same.
func TestRemoveLayerEffect(t *testing.T) {
	doc := []byte(strings.Replace(effectsWorld(t), `"effect": {"clear": "#ffffff"}`,
		`"effect": {"shader": "fog.kage", "params": [1, 0, 0, 0], "blend": "multiply", "clear": "#ffffff", "sampleBelow": true}`, 1))
	doc, err := SetRoomEffect(doc, "c", "front", &worldfile.RoomEffect{Off: true})
	if err != nil {
		t.Fatal(err)
	}
	front, _ := mustWorld(t, doc).Layer("front")
	before, _ := roomEffects(t, doc, "a")["front"].Over(front.Effect)

	for _, keep := range []bool{false, true} {
		got, err := RemoveLayerEffect(doc, "front", keep)
		if err != nil {
			t.Fatal(err)
		}
		if l, _ := mustWorld(t, got).Layer("front"); l.Effect != nil {
			t.Errorf("keep %v: the effect is still there", keep)
		}
		if after, ok := roomEffects(t, got, "a")["front"].Over(nil); ok != keep || keep && after != before {
			t.Errorf("keep %v: room a shows %+v, %v, had %+v", keep, after, ok, before)
		}
		if fx := roomEffects(t, got, "c"); len(fx) != 0 {
			t.Errorf("keep %v: room c still turns it off: %+v", keep, fx)
		}
	}
	_, err = RemoveLayerEffect(doc, "back", true)
	wantErr(t, err, `layer "back" has no effect`)
	_, err = RemoveLayerEffect(doc, "nope", true)
	wantErr(t, err, `no layer "nope"`)
}
