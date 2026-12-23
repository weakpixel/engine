package filekind

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOf(t *testing.T) {
	tests := []struct {
		name string
		want Kind
		err  string
	}{
		{"a.png", Texture, ""},
		{"dir/A.PNG", Texture, ""},
		{"a.jpeg", Texture, ""},
		{"a.sheet.json", Sheet, ""},
		{"a.Sheet.json", Sheet, ""},
		{"a.anim.json", Anim, ""},
		{"a.ANIM.JSON", Anim, ""},
		{"a.fx.json", Fx, ""},
		{"hero.prefab.json", Prefab, ""},
		{"hero.Prefab.json", Prefab, ""},
		{"a.atlas.json", Atlas, ""},
		{"a.Atlas.JSON", Atlas, ""},
		{"a.otf", Font, ""},
		{"a.kage", Shader, ""},
		{"jump.wav", Audio, ""},
		{"Jump.OGG", Audio, ""},
		{"dir/theme.Mp3", Audio, ""},
		{"a.flac", "", "not a file"},
		{"a.tmj", Map, ""},
		{"a.tsj", Tileset, ""},
		{"a.tsx", Tileset, ""},
		{"a.world", "", "not a file wpix-editor opens"},
		{"forest.world.json", World, ""},
		{"forest.World.json", World, ""},
		{"a.level.json", "", "not a file wpix-editor opens"},
		{"hero.aseprite.json", Aseprite, ""},
		{"hero.ase.json", Aseprite, ""},
		{"kip.voice.json", Voice, ""},
		{"intro.Dialogue.json", Dialogue, ""},
		{"a.json", "", "supported: .sheet.json"},
		{"view", "", "view is not a file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Of(tt.name)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("Of(%q) = %v, %v; want error %q", tt.name, got.Kind, err, tt.err)
				}
				return
			}
			if err != nil || got.Kind != tt.want {
				t.Fatalf("Of(%q) = %v, %v; want %v", tt.name, got.Kind, err, tt.want)
			}
		})
	}
}

// TestOneKindPerSuffix checks that no suffix belongs to two kinds and that
// every suffix is lower case, so a name has one kind.
func TestOneKindPerSuffix(t *testing.T) {
	seen := map[string]Kind{}
	for _, i := range All {
		for _, s := range i.Suffixes {
			if s != strings.ToLower(s) {
				t.Errorf("%s: suffix %q is not lower case", i.Kind, s)
			}
			if k, ok := seen[s]; ok {
				t.Errorf("suffix %q is in %s and %s", s, k, i.Kind)
			}
			seen[s] = i.Kind
			if got, err := Of("x" + s); err != nil || got.Kind != i.Kind {
				t.Errorf("Of(x%s) = %v, %v; want %s", s, got.Kind, err, i.Kind)
			}
		}
	}
}

func TestSoundOnlyForSoundKinds(t *testing.T) {
	for _, i := range All {
		if want := i.Kind == Voice || i.Kind == Dialogue || i.Kind == Audio; i.Sound != want {
			t.Errorf("%s: Sound = %v, want %v", i.Kind, i.Sound, want)
		}
	}
}

// noOpen is a file system that fails the test when a file is opened.
type noOpen struct{ t *testing.T }

func (n noOpen) Open(name string) (fs.File, error) {
	n.t.Errorf("opened %s", name)
	return nil, fs.ErrNotExist
}

func TestOfFile(t *testing.T) {
	fsys := fstest.MapFS{
		"map.json":      {Data: []byte(`{"type":"map"}`)},
		"tiles.json":    {Data: []byte(`{"type":"tileset"}`)},
		"tiles.xml":     {Data: []byte(`<tileset/>`)},
		"w.json":        {Data: []byte(`{"type":"world"}`)},
		"player.json":   {Data: []byte(`{"frames":[],"meta":{"app":"Aseprite"}}`)},
		"ui.JSON":       {Data: []byte(`{"frames":{},"meta":{"image":"a.png"}}`)},
		"sheet.xml":     {Data: []byte(`<TextureAtlas imagePath="a.png"><SubTexture name="a" x="0" y="0" width="1" height="1"/></TextureAtlas>`)},
		"level.xml":     {Data: []byte(`<map/>`)},
		"data.json":     {Data: []byte(`{"a":1}`)},
		"big.json":      {Data: append([]byte(`{"type":"map","x":"`), make([]byte, 5<<20)...)},
		"x.sheet.json":  {Data: []byte(`{"type":"map"}`)},
		"notes.dat":     {Data: []byte(`{"type":"map"}`)},
		"data.tmx":      {Data: []byte(`<map/>`)},
		"sub/map2.json": {Data: []byte(`{"type":"map"}`)},
	}
	tests := []struct {
		name string
		want Kind
		err  string
	}{
		{name: "map.json", want: Map},
		{name: "sub/map2.json", want: Map},
		{name: "tiles.json", want: Tileset},
		{name: "tiles.xml", want: Tileset},
		{name: "w.json", err: "a Tiled world"},
		{name: "forest.world", err: "a Tiled world"},
		{name: "forest.level.json", err: "a level is a room of a world"},
		{name: "player.json", want: Aseprite},
		{name: "ui.JSON", want: Atlas},
		{name: "sheet.xml", want: Atlas},
		{name: "level.xml", err: "Tiled XML map (TMX)"},
		{name: "data.json", err: "no supported format was found in its content"},
		{name: "big.json", err: "no supported format"},
		{name: "x.sheet.json", want: Sheet}, // the suffix wins over the content
		{name: "notes.dat", err: "is not a file wpix-editor opens"},
		{name: "data.tmx", err: "is not a file wpix-editor opens"},
		{name: "missing.json", err: "file does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := OfFile(fsys, tt.name)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("OfFile(%q) = %v, %v; want error %q", tt.name, got.Kind, err, tt.err)
				}
				return
			}
			if err != nil || got.Kind != tt.want {
				t.Fatalf("OfFile(%q) = %v, %v; want %v", tt.name, got.Kind, err, tt.want)
			}
		})
	}
}

func TestOfFileDoesNotOpenKnownOrOtherSuffixes(t *testing.T) {
	for _, name := range []string{"a.tmj", "a.png", "a.sheet.json", "a.dat", "noext", "a.tmx", "a.level.json", "a.lang.json"} {
		OfFile(noOpen{t}, name)
	}
}
