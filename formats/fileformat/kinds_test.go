package fileformat

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestKindOf(t *testing.T) {
	tests := map[string]Kind{
		"a/hero.sheet.json":      KindUnknown,
		"a/hero.ANIM.json":       KindAnim,
		"a/forest.world.json":    KindWorld,
		"a/forest.world":         KindUnknown,
		"a/one.level.json":       KindUnknown,
		"a/t.TSJ":                KindTileset,
		"a/x.JPEG":               KindTexture,
		"music/a.ogg":            KindAudio,
		"a/plain.json":           KindUnknown,
		"a/plain.xml":            KindUnknown,
		"a/hero.aseprite":        KindUnknown,
		"a/map.tmx":              KindMap,
		"json":                   KindUnknown,
		"":                       KindUnknown,
		"a/hero.atlas.json#idle": KindUnknown,
	}
	for name, want := range tests {
		if got := KindOf(name); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestKindTable checks that a name has one kind: suffixes are lower case and
// unique, and none ends in another one.
func TestKindTable(t *testing.T) {
	seen := map[string]Kind{}
	for _, k := range Kinds() {
		if len(k.Suffixes()) == 0 {
			t.Errorf("%s has no suffix", k)
		}
		for _, s := range k.Suffixes() {
			if s != strings.ToLower(s) || !strings.HasPrefix(s, ".") {
				t.Errorf("%s: suffix %q is not lower case or has no dot", k, s)
			}
			for other, ok := range seen {
				if strings.HasSuffix(s, other) || strings.HasSuffix(other, s) {
					t.Errorf("suffix %q of %s and %q of %s overlap", s, k, other, ok)
				}
			}
			seen[s] = k
		}
	}
	if KindUnknown.Suffixes() != nil {
		t.Error("KindUnknown has suffixes")
	}
}

func TestFieldTable(t *testing.T) {
	if !slices.IsSorted(Fields()) {
		t.Errorf("Fields() = %v, want sorted", Fields())
	}
	for _, f := range Fields() {
		for _, k := range FieldFiles(f) {
			if !slices.Contains(Kinds(), k) {
				t.Errorf("field %s takes %q, which is no kind", f, k)
			}
		}
	}
	for _, k := range Kinds() {
		if f := MainField(k); f != "" && !slices.Contains(FieldFiles(f), k) {
			t.Errorf("MainField(%s) = %s, which does not take it", k, f)
		}
	}
	if FieldFiles("own") != nil {
		t.Error("an unknown field takes files")
	}
}

func TestKindOfFile(t *testing.T) {
	fsys := fstest.MapFS{
		"map.json":          {Data: []byte(`{"type":"map"}`)},
		"tiles.XML":         {Data: []byte(`<tileset/>`)},
		"w.json":            {Data: []byte(`{"type":"world"}`)},
		"hero.json":         {Data: []byte(`{"frames":[],"meta":{"app":"Aseprite"}}`)},
		"ui.json":           {Data: []byte(`{"frames":{},"meta":{"image":"a.png"}}`)},
		"sheet.xml":         {Data: []byte(`<TextureAtlas imagePath="a.png"/>`)},
		"level.xml":         {Data: []byte(`<map/>`)},
		"data.json":         {Data: []byte(`{"a":1}`)},
		"plain-prefab.json": {Data: []byte(`{"objects":[{"components":{}}]}`)},
		"plain-effect.json": {Data: []byte(`{"emitters":[{}]}`)},
		"plain-anim.json":   {Data: []byte(`{"version":1,"sheet":"hero.aseprite.json","clips":{}}`)},
		"plain-world.json":  {Data: []byte(`{"format":"weakpixel.world","rooms":[]}`)},
		"x.anim.json":       {Data: []byte(`{"type":"map"}`)},
		"notes.dat":         {Data: []byte(`{"type":"map"}`)},
	}
	tests := []struct {
		name string
		want Kind
		err  error
	}{
		{"map.json", KindMap, nil},
		{"tiles.XML", KindTileset, nil},
		{"w.json", KindUnknown, ErrTiledWorld},
		{"forest.world", KindUnknown, ErrTiledWorld},
		{"one.level.json", KindUnknown, ErrLevelDocument},
		{"tiles.sheet.json", KindUnknown, ErrGridSheet},
		{"hero.json", KindAseprite, nil},
		{"ui.json", KindAtlas, nil},
		{"sheet.xml", KindAtlas, nil},
		{"level.xml", KindMap, nil},
		{"data.json", KindUnknown, nil},
		{"plain-prefab.json", KindPrefab, nil},
		{"plain-effect.json", KindEffect, nil},
		{"plain-anim.json", KindAnim, nil},
		{"plain-world.json", KindWorld, nil},
		{"x.anim.json", KindAnim, nil}, // the name wins over the content
		{"notes.dat", KindUnknown, nil},
		{"missing.json", KindUnknown, fs.ErrNotExist},
		{"missing.png", KindTexture, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := KindOfFile(fsys, tt.name)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("KindOfFile = %q, %v; want %q, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestTrimSuffix(t *testing.T) {
	for name, want := range map[string]string{"a.tmj": "a", "a.TMJ": "a", "a.tsj": "a.tsj", "j": "j"} {
		if got := TrimSuffix(name, ".tmj"); got != want {
			t.Errorf("TrimSuffix(%q) = %q, want %q", name, got, want)
		}
	}
}
