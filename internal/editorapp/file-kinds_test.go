package editorapp

import (
	"bytes"
	"image"
	"image/jpeg"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	raudio "github.com/hajimehoshi/ebiten/v2/examples/resources/audio"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/weakpixel/engine/anim"
	"github.com/weakpixel/engine/anim/animfile"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/assetkind"
	"github.com/weakpixel/engine/editor/fxedit"
	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/prefab"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/script"
	"github.com/weakpixel/engine/sheetfile"
	"github.com/weakpixel/engine/speech"
	"github.com/weakpixel/engine/tiled"
	"github.com/weakpixel/engine/tilemap"
	"github.com/weakpixel/engine/worldmap/tiledimport"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// The tests in this file hold the table of package fileformat against the
// engine: a suffix of the table that no loader reads, or an asset kind the
// table does not know, fails here.

const (
	tilesetJSON = `{"name":"t","image":"art/box.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":2}`
	tilesetXML  = `<tileset name="t" tilewidth="8" tileheight="8" tilecount="2" columns="2"><image source="art/box.png" width="16" height="8"/></tileset>`
	exportJSON  = `{"frames":[{"filename":"a 0","frame":{"x":0,"y":0,"w":8,"h":8},"duration":100}],
		"meta":{"app":"https://www.aseprite.org/","image":"art/box.png","size":{"w":16,"h":8},"frameTags":[{"name":"run","from":0,"to":0,"direction":"forward"}]}}`
	mapJSON  = `{"orientation":"orthogonal","width":1,"height":1,"tilewidth":8,"tileheight":8,"layers":[{"type":"tilelayer","name":"a","width":1,"height":1,"data":[0]}]}`
	mapXML   = `<map version="1.10" orientation="orthogonal" width="1" height="1" tilewidth="8" tileheight="8" infinite="0"><layer id="1" name="a" width="1" height="1"><data encoding="csv">0</data></layer></map>`
	roomJSON = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},"layers":[{"id":"o","kind":"objects"}],
		"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`
	elvishJSON = `{"version": 0, "name": "elvish", "phonemes": [{"symbol": "a", "category": "vowel"}], "unknown": {"policy": "fallback", "phoneme": "a"}}`
)

// bySuffix is a file of every suffix of the table, with the part ("#sub") a
// field of its main asset kind names. They name files in the folder art/.
func bySuffix(t *testing.T) map[string]struct{ text, sub string } {
	t.Helper()
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	fx, _ := fxedit.NewEffect("x/art/box.fx.json") // its sprite is art/box.png
	return map[string]struct{ text, sub string }{
		".prefab.json":   {`{"objects":[{"id":"a","components":{"Transform":{}}}]}`, ""},
		".world.json":    {roomJSON, ""},
		".fx.json":       {string(fx), ""},
		".sheet.json":    {`{"image":"art/box.png","frameW":8,"frameH":8}`, "#0"},
		".atlas.json":    {`{"frames":{"a":{"frame":{"x":0,"y":0,"w":8,"h":8}}},"meta":{"image":"art/box.png"}}`, "#a"},
		".anim.json":     {`{"version":1,"sheet":"art/hero.aseprite.json"}`, "#run"},
		".aseprite.json": {exportJSON, "#run"},
		".ase.json":      {exportJSON, "#run"},
		".tmj":           {mapJSON, ""},
		".tmx":           {mapXML, ""},
		".tsj":           {tilesetJSON, "#0"},
		".tsx":           {tilesetXML, "#0"},
		".png":           {string(boxPNG(t)), ""},
		".jpg":           {jpg.String(), ""},
		".jpeg":          {jpg.String(), ""},
		".ttf":           {string(goregular.TTF), "#16"},
		".otf":           {string(goregular.TTF), "#16"}, // the font reader looks at the content
		".kage":          {flashKage, ""},
		".wav":           {string(beepWAV()), ""},
		".ogg":           {string(raudio.Jump_ogg), ""},
		".mp3":           {string(raudio.Ragtime_mp3), ""},
		".voice.json":    {talk["talk/kip.voice.json"], ""},
		".lang.json":     {elvishJSON, ""},
		".dialogue.json": {`{"version": 0, "speakers": [{"id": "kip", "voice": "chirpy"}], "lines": [{"speaker": "kip", "text": "Ae tha."}]}`, ""},
		".bindings.json": {`{"version": 1, "mappings": {"play": {"bindings": {"jump": [{"control": "key:Space"}]}}}}`, ""},
		".gs":            {"package behavior\n\nfunc start() {}\n", ""},
	}
}

// fileKindEngine is an engine with speech and scripts over a library that
// has one package "x" with the file name (and what it names).
func fileKindEngine(t *testing.T, name, text string) *game.Engine {
	t.Helper()
	files := fstest.MapFS{
		"global/keep.kage":         {Data: []byte(flashKage)},
		"x/" + name:                {Data: []byte(text)},
		"x/art/box.png":            {Data: boxPNG(t)},
		"x/art/hero.aseprite.json": {Data: []byte(strings.ReplaceAll(exportJSON, "art/box.png", "box.png"))},
	}
	lib, err := library.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	acts := &input.Actions{}
	acts.Button("jump", "Jump.")
	e := game.New(game.Config{
		NoAudio: true, InlineAssets: true, Library: lib,
		Input:        game.InputConfig{Actions: acts, Source: &input.ManualSource{}},
		OnAssetError: func(err error) { t.Errorf("asset error: %v", err) },
	})
	t.Cleanup(e.Close)
	speech.Install(e, speech.Config{})
	script.Install(e, script.Config{OnError: func(err error) { t.Errorf("script error: %v", err) }})
	return e
}

func settle(t *testing.T, e *game.Engine, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); {
		if time.Now().After(deadline) {
			t.Fatal("did not load in time")
		}
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestFileKindsLoad loads a file of every suffix, in lower and in upper
// case, the way each kind loads: as an entry of its package, or by its own
// call for the kinds that are no entries.
func TestFileKindsLoad(t *testing.T) {
	samples := bySuffix(t)
	for _, kind := range fileformat.Kinds() {
		for _, suffix := range kind.Suffixes() {
			s, ok := samples[suffix]
			if !ok {
				t.Errorf("no sample of %s: add one to bySuffix", suffix)
				continue
			}
			for _, name := range []string{"a" + suffix, "a" + strings.ToUpper(suffix)} {
				t.Run(name, func(t *testing.T) {
					e := fileKindEngine(t, name, s.text)
					sc := e.Assets().NewScope("test")
					key := "x/" + name
					switch kind {
					case fileformat.KindMap: // only the editor's preview reads it
						if _, err := tiledimport.Convert(key, []byte(s.text)); err != nil {
							t.Fatal(err)
						}
						return
					case fileformat.KindFont: // needs a size
						render.LoadFont(sc, key+s.sub)
					case fileformat.KindLanguage: // loads with its voice
						speech.LoadLanguage(sc, key)
					default:
						pkg, _ := e.Library().Package("x")
						if !slices.Contains(pkg.Entries, key) {
							t.Fatalf("%s is no entry of its package: %v", key, pkg.Entries)
						}
						ld := e.LoadPackage(sc, "x")
						// An entry of a kind without a loader is skipped.
						if _, total := ld.Progress(); total < len(pkg.Entries) {
							t.Fatalf("%d assets load for the entries %v: a kind has no loader", total, pkg.Entries)
						}
					}
					settle(t, e, sc.Done)
					if err := sc.Err(); err != nil {
						t.Error(err)
					}
				})
			}
		}
	}
}

// TestFieldFilesLoad loads every file an asset field takes as the runtime
// does for a component: by the asset kind of the field.
func TestFieldFilesLoad(t *testing.T) {
	samples := bySuffix(t)
	for _, field := range fileformat.Fields() {
		kind, ok := assetkind.Lookup(field)
		if !ok {
			t.Errorf("field %s: no package registers this asset kind", field)
			continue
		}
		for _, file := range fileformat.FieldFiles(field) {
			for _, suffix := range file.Suffixes() {
				t.Run(field+suffix, func(t *testing.T) {
					s := samples[suffix]
					sub := s.sub
					if field == "sprite" && file == fileformat.KindAseprite {
						sub = "#a 0" // a frame, not a clip
					}
					e := fileKindEngine(t, "a"+suffix, s.text)
					sc := e.Assets().NewScope("test")
					kind.Load(sc, "x/a"+suffix+sub)
					settle(t, e, sc.Done)
					if err := sc.Err(); err != nil {
						t.Error(err)
					}
				})
			}
		}
	}
}

// TestAssetKindsHaveFiles: every asset kind of the engine has a row in the
// field table.
func TestAssetKindsHaveFiles(t *testing.T) {
	for _, name := range assetkind.Names() {
		if fileformat.FieldFiles(name) == nil {
			t.Errorf("asset kind %s has no files in fileformat", name)
		}
	}
}

// TestSuffixConstants compares the suffix constants of the packages that own
// a format, some of which may import the standard library only, with the
// table.
func TestSuffixConstants(t *testing.T) {
	for suffix, want := range map[string]fileformat.Kind{
		animfile.Suffix:        fileformat.KindAnim,
		fxfile.Suffix:          fileformat.KindEffect,
		prefab.Suffix:          fileformat.KindPrefab,
		script.Suffix:          fileformat.KindScript,
		sheetfile.Suffix:       fileformat.KindSheet,
		speech.DialogueSuffix:  fileformat.KindDialogue,
		speech.LanguageSuffix:  fileformat.KindLanguage,
		speech.VoiceSuffix:     fileformat.KindVoice,
		tiled.MapSuffix:        fileformat.KindMap,
		tiled.MapXMLSuffix:     fileformat.KindMap,
		tiled.TilesetSuffix:    fileformat.KindTileset,
		tiled.TilesetXMLSuffix: fileformat.KindTileset,
		worldfile.Suffix:       fileformat.KindWorld,
	} {
		if !slices.Contains(want.Suffixes(), suffix) {
			t.Errorf("%s is no suffix of %s: %v", suffix, want, want.Suffixes())
		}
	}
}

// TestPlainDocumentsLoad: imported files that kept a generic name load by
// their key, as the previews recognize them.
func TestPlainDocumentsLoad(t *testing.T) {
	e := fileKindEngine(t, "tiles.json", tilesetJSON)
	sc := e.Assets().NewScope("test")
	tilemap.LoadTileset(sc, "x/tiles.json")
	render.LoadSprite(sc, "x/tiles.json#0")
	settle(t, e, sc.Done)
	if err := sc.Err(); err != nil {
		t.Error(err)
	}
	e = fileKindEngine(t, "hero.json", exportJSON)
	sc = e.Assets().NewScope("test")
	anim.LoadClip(sc, "x/hero.json#run")
	settle(t, e, sc.Done)
	if err := sc.Err(); err != nil {
		t.Error(err)
	}
}
