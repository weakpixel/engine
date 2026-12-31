package worldmap

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/tilemap"
)

const kage = `//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src) * Params.x
}
`

// world has three layers: plain tiles, Y-sorted objects, and objects with an
// effect.
const world = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
	"layers":[{"id":"back","kind":"tiles","tilesets":["t"]},{"id":"actors","kind":"objects","ySort":true},
		{"id":"fog","kind":"objects","effect":{"shader":"fx/fog.kage","params":[0.5,0,0,0],"blend":"multiply","clear":"#ff000080"}}],
	"tilesets":[{"id":"t","source":"tiles/t.tsj"}],
	"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`

func pngFile(t testing.TB, w, h int) *fstest.MapFile {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: buf.Bytes()}
}

func newServer(t testing.TB, doc string) *asset.Server {
	t.Helper()
	files := fstest.MapFS{
		"w/forest.world.json": {Data: []byte(doc)},
		"tiles/t.tsj":         {Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4}`)},
		"tiles/t.png":         pngFile(t, 16, 16),
		"fx/fog.kage":         {Data: []byte(kage)},
	}
	srv := asset.NewServer(asset.Options{FS: files, OnError: func(error) {}})
	t.Cleanup(srv.Close)
	render.RegisterLoaders(srv, render.LoaderOptions{})
	tilemap.RegisterLoaders(srv)
	RegisterLoaders(srv)
	return srv
}

func loadWorld(t *testing.T, doc string) *World {
	t.Helper()
	srv := newServer(t, doc)
	h, err := LoadWorldSync(srv.Global(), "w/forest.world.json")
	if err != nil {
		t.Fatal(err)
	}
	return WorldStoreOf(srv).Get(h)
}

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if msg, _ := r.(string); r == nil || !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want one containing %q", r, want)
		}
	}()
	f()
}

func TestLayerTable(t *testing.T) {
	tab := NewLayerTable("background", "actors", "foreground")
	if tab.Len() != 3 || tab.ID(1) != "actors" {
		t.Fatalf("table = %+v", tab)
	}
	if tab.Base("background") != 0 || tab.Base("actors") != 100 || tab.Layer("foreground", 99) != 299 {
		t.Fatal("bands are not 100 wide")
	}
	if i, ok := tab.Index("foreground"); !ok || i != 2 {
		t.Fatalf("Index = %d, %v", i, ok)
	}
	if _, ok := tab.Index("hud"); ok {
		t.Fatal("Index of unknown id")
	}

	// Reordering the layers moves the bands by multiples of Stride.
	fixed := TableOf(&worldfile.File{Layers: []worldfile.Layer{{ID: "world"}, {ID: "menus", Screen: true}}})
	if !fixed.Screen("menus") || fixed.Screen("world") || fixed.Screen("nope") || tab.Screen("actors") {
		t.Error("Screen is wrong")
	}
	for layer, want := range map[int16]bool{-1: false, 99: false, 100: true, 199: true, 200: false} {
		if got := fixed.ScreenBand(layer); got != want {
			t.Errorf("ScreenBand(%d) = %v", layer, got)
		}
	}
	re := NewLayerTable("actors", "background", "foreground")
	if re.Base("actors") != 0 || re.Layer("background", 5) != 105 {
		t.Fatal("reordered bands")
	}

	mustPanic(t, `worldmap: unknown layer "hud"`, func() { tab.Base("hud") })
	mustPanic(t, `worldmap: unknown layer "hud"`, func() { tab.Layer("hud", 0) })
	mustPanic(t, "worldmap: sublayer offset 100 outside 0..99", func() { tab.Layer("actors", 100) })
	mustPanic(t, "worldmap: sublayer offset -1 outside 0..99", func() { tab.Layer("actors", -1) })
	mustPanic(t, `worldmap: NewLayerTable: duplicate layer "a"`, func() { NewLayerTable("a", "b", "a") })
	mustPanic(t, "worldmap: NewLayerTable: 101 layers", func() { NewLayerTable(make([]string, 101)...) })

	var zero LayerTable
	if zero.Len() != 0 {
		t.Fatal("zero table has layers")
	}
	mustPanic(t, "worldmap: unknown layer", func() { zero.Base("x") })
}

func TestWorldAsset(t *testing.T) {
	w := loadWorld(t, world)
	if w.File.DefaultRoom != "a" || w.Layers.Base("fog") != 200 {
		t.Fatalf("world = %+v", w)
	}
	if len(w.Tilesets) != 1 || w.Tilesets[0].IsZero() {
		t.Fatalf("tilesets = %v", w.Tilesets)
	}
	if len(w.Effects) != 3 || !w.Effects[0].IsZero() || w.Effects[2].IsZero() {
		t.Fatalf("effects = %v", w.Effects)
	}
}

func TestWorldAssetErrors(t *testing.T) {
	tests := []struct{ name, doc, want string }{
		{"bad document", strings.Replace(world, `"defaultRoom":"a"`, `"defaultRoom":"b"`, 1), `defaultRoom: unknown room "b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t, tt.doc)
			_, err := LoadWorldSync(srv.Global(), "w/forest.world.json")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestInstall(t *testing.T) {
	w := loadWorld(t, world)
	var layers render.LayerConfig
	var groups render.GroupConfig
	hud := groups.Add(render.GroupOptions{From: 10000, To: 10000})

	in, err := Install(w, &layers, &groups)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []int16{100, 150, 199} {
		if !layers.Options(l).YSort {
			t.Errorf("layer %d not Y-sorted", l)
		}
	}
	for _, l := range []int16{0, 99, 200} {
		if layers.Options(l).YSort {
			t.Errorf("layer %d Y-sorted", l)
		}
	}
	if groups.Len() != 2 || groups.Free(200, 299) || !groups.Free(0, 199) {
		t.Fatalf("groups: Len %d", groups.Len())
	}
	if in.Table().Base("fog") != 200 {
		t.Fatal("Table")
	}
	fog := groups.Options(hud + 1) // the only group Install added
	if fog.To != 299 || fog.Blend != render.BlendMultiply || fog.Params[0] != 0.5 || fog.Shader != w.Effects[2] ||
		fog.Clear != (color.RGBA{R: 128, A: 128}) {
		t.Fatalf("fog group = %+v", fog)
	}

	in.Uninstall()
	in.Uninstall() // a second call does nothing
	if layers.Options(150).YSort || groups.Len() != 1 || !groups.Free(200, 299) || groups.Options(hud).From != 10000 {
		t.Fatal("Uninstall left the world installed or touched the game's group")
	}
}

func TestInstallOverlap(t *testing.T) {
	w := loadWorld(t, world)
	var layers render.LayerConfig
	var groups render.GroupConfig
	groups.Add(render.GroupOptions{From: 250, To: 250})
	_, err := Install(w, &layers, &groups)
	if err == nil || !strings.Contains(err.Error(), "layers[fog].effect: band 200..299 overlaps a layer group of the game") {
		t.Fatalf("err = %v", err)
	}
	if groups.Len() != 1 || layers.Options(100).YSort {
		t.Fatal("a failed Install installed something")
	}
}

// TestInstallVisibility: a layer with "visible": false starts hidden for
// the game, SetVisible changes the game's flag only (an editor's stays),
// and Uninstall shows every band again.
func TestInstallVisibility(t *testing.T) {
	w := loadWorld(t, strings.Replace(world, `{"id":"actors","kind":"objects","ySort":true}`, `{"id":"actors","kind":"objects","ySort":true,"visible":false}`, 1))
	var layers render.LayerConfig
	in, err := Install(w, &layers, nil)
	if err != nil {
		t.Fatal(err)
	}
	hidden := func(l int16) bool { return layers.Hidden(l) }
	if !hidden(100) || !hidden(199) || hidden(0) || hidden(200) || in.Visible("actors") || !in.Visible("back") {
		t.Fatal("the invisible layer's band is not hidden, or another is")
	}
	tests := []struct {
		name         string
		do           func() bool
		back, actors bool // hidden afterwards
		ok           bool
	}{
		{"show actors", func() bool { return in.SetVisible("actors", true) }, false, false, true},
		{"hide back", func() bool { return in.SetVisible("back", false) }, true, false, true},
		{"unknown layer", func() bool { return in.SetVisible("nope", false) }, true, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if ok := tc.do(); ok != tc.ok || hidden(50) != tc.back || hidden(150) != tc.actors {
				t.Errorf("ok %v, back hidden %v, actors hidden %v", ok, hidden(50), hidden(150))
			}
		})
	}
	layers.SetHidden(250, render.HideEditor, true)
	in.SetVisible("fog", true)
	if !hidden(250) {
		t.Error("the game's show undid the editor's hide")
	}
	layers.SetHidden(250, render.HideEditor, false)
	in.Uninstall()
	for l := range int16(300) {
		if hidden(l) {
			t.Fatalf("layer %d still hidden after Uninstall", l)
		}
	}
}

// TestInstalledGroupAndReset: Group finds the group of a layer's effect,
// and Reset gives the effect and the visibility of every layer back to the
// file, without touching an editor's flag or the game's own group.
func TestInstalledGroupAndReset(t *testing.T) {
	w := loadWorld(t, strings.Replace(world, `{"id":"actors","kind":"objects","ySort":true}`, `{"id":"actors","kind":"objects","ySort":true,"visible":false}`, 1))
	var layers render.LayerConfig
	var groups render.GroupConfig
	hud := groups.Add(render.GroupOptions{From: 10000, To: 10000})
	in, err := Install(w, &layers, &groups)
	if err != nil {
		t.Fatal(err)
	}
	fog, ok := in.Group("fog")
	if !ok || fog == hud || groups.Options(fog).From != 200 {
		t.Fatalf("Group(fog) = %v, %v", fog, ok)
	}
	for _, id := range []string{"back", "nope"} {
		if _, ok := in.Group(id); ok {
			t.Errorf("Group(%s) found a group", id)
		}
	}

	start := groups.Options(fog)
	changed := start
	changed.Params[0], changed.Clear, changed.Blend = 9, color.RGBA{A: 255}, render.BlendNormal
	groups.Set(fog, changed)
	groups.Set(hud, render.GroupOptions{From: 10000, To: 10000, Params: [4]float32{1}})
	in.SetVisible("actors", true)
	in.SetVisible("back", false)
	layers.SetHidden(0, render.HideEditor, true)
	in.Reset()
	if groups.Options(fog) != start || in.Visible("actors") || !in.Visible("back") {
		t.Errorf("after Reset: fog %+v, actors %v, back %v", groups.Options(fog), in.Visible("actors"), in.Visible("back"))
	}
	if groups.Options(hud).Params[0] != 1 || !layers.HiddenBy(0, render.HideEditor) {
		t.Error("Reset changed what the world does not own")
	}

	in.Uninstall()
	in.Reset() // nothing left to reset
	if _, ok := in.Group("fog"); ok || groups.Len() != 1 || layers.Hidden(150) {
		t.Error("Reset after Uninstall brought something back")
	}
}

// TestInstalledUpdate: a new version of the world changes what differs from
// the version before, in place, and leaves the game's other changes alone.
func TestInstalledUpdate(t *testing.T) {
	actors := `{"id":"actors","kind":"objects","ySort":true}`
	edit := func(from, to string) string {
		t.Helper()
		if !strings.Contains(world, from) {
			t.Fatalf("the world has no %s", from)
		}
		return strings.Replace(world, from, to, 1)
	}
	// Before every case the game set fog's Params[0] to 9 and hid back.
	tests := []struct {
		name    string
		doc     string
		game    render.GroupOptions // a group of the game, when To is set
		ok      bool
		err     string
		param   float32 // fog's Params[0] afterwards
		clear   color.RGBA
		groups  int
		ySort   bool // of actors
		visible bool // actors
		screen  bool // fog
	}{
		{name: "a room alone", doc: edit(`"size":{"x":8,"y":8}`, `"size":{"x":16,"y":8}`), ok: true, param: 9, clear: color.RGBA{R: 128, A: 128}, groups: 1, ySort: true, visible: true},
		{name: "clear", doc: edit(`"clear":"#ff000080"`, `"clear":"#0000ff"`), ok: true, param: 0.5, clear: color.RGBA{B: 255, A: 255}, groups: 1, ySort: true, visible: true},
		{name: "hidden, no ySort, new effect", doc: edit(actors, `{"id":"actors","kind":"objects","visible":false,"effect":{}}`), ok: true, param: 9, clear: color.RGBA{R: 128, A: 128}, groups: 2},
		{name: "on the screen", doc: edit(`{"id":"fog",`, `{"id":"fog","screen":true,`), ok: true, screen: true, param: 0.5, clear: color.RGBA{R: 128, A: 128}, groups: 1, ySort: true, visible: true},
		{name: "other order", doc: edit(`{"id":"back","kind":"tiles","tilesets":["t"]},`+actors, actors+`,{"id":"back","kind":"tiles","tilesets":["t"]}`), param: 9, clear: color.RGBA{R: 128, A: 128}, groups: 1, ySort: true, visible: true},
		{name: "other kind", doc: edit(`{"id":"actors","kind":"objects","ySort":true}`, `{"id":"actors","kind":"image"}`), param: 9, clear: color.RGBA{R: 128, A: 128}, groups: 1, ySort: true, visible: true},
		{name: "overlap", doc: edit(actors, `{"id":"actors","kind":"objects","visible":false,"effect":{}}`), game: render.GroupOptions{From: 150, To: 150}, err: "layers[actors].effect: band 100..199 overlaps a layer group of the game", param: 9, clear: color.RGBA{R: 128, A: 128}, groups: 2, ySort: true, visible: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var layers render.LayerConfig
			var groups render.GroupConfig
			in, err := Install(loadWorld(t, world), &layers, &groups)
			if err != nil {
				t.Fatal(err)
			}
			if tt.game.To != 0 {
				groups.Add(tt.game)
			}
			fog, _ := in.Group("fog")
			o := groups.Options(fog)
			o.Params[0] = 9
			groups.Set(fog, o)
			in.SetVisible("back", false)

			w := loadWorld(t, tt.doc)
			w.Effects[2] = o.Shader // the handle a reload keeps
			ok, err := in.Update(w)
			if ok != tt.ok || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("Update = %v, %v", ok, err)
			}
			if id, _ := in.Group("fog"); id != fog {
				t.Errorf("fog has group %v, had %v", id, fog)
			}
			o = groups.Options(fog)
			if o.Params[0] != tt.param || o.Clear != tt.clear || groups.Len() != tt.groups {
				t.Errorf("fog %+v, %d groups", o, groups.Len())
			}
			if in.Table().Screen("fog") != tt.screen || o.ShadeEmpty == tt.screen {
				t.Errorf("fog on the screen: %v, want %v; its empty layer shades: %v", in.Table().Screen("fog"), tt.screen, o.ShadeEmpty)
			}
			if layers.Options(150).YSort != tt.ySort || in.Visible("actors") != tt.visible || in.Visible("back") {
				t.Errorf("actors ySort %v visible %v, back visible %v", layers.Options(150).YSort, in.Visible("actors"), in.Visible("back"))
			}
			in.Reset()
			if o := groups.Options(fog); o.Params[0] != 0.5 || !in.Visible("back") {
				t.Error("Reset does not give the file's values back")
			}
			in.Uninstall()
			if layers.Options(150).YSort || layers.Hidden(150) || !groups.Free(200, 299) {
				t.Error("Uninstall left something")
			}
		})
	}

	t.Run("effect removed", func(t *testing.T) {
		var layers render.LayerConfig
		var groups render.GroupConfig
		in, err := Install(loadWorld(t, world), &layers, &groups)
		if err != nil {
			t.Fatal(err)
		}
		doc := edit(`,"effect":{"shader":"fx/fog.kage","params":[0.5,0,0,0],"blend":"multiply","clear":"#ff000080"}`, "")
		if ok, err := in.Update(loadWorld(t, doc)); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if _, ok := in.Group("fog"); ok || groups.Len() != 0 {
			t.Error("the removed effect still has a group")
		}
	})
}

// A world whose tileset or effect shader is missing still loads: it is Ready,
// its handle for the tileset is Failed with the tileset's own error, and
// that error is the only one reported.
func TestWorldMissingParts(t *testing.T) {
	var errs []error
	files := fstest.MapFS{"w/forest.world.json": {Data: []byte(world)}}
	srv := asset.NewServer(asset.Options{FS: files, OnError: func(err error) { errs = append(errs, err) }})
	t.Cleanup(srv.Close)
	render.RegisterLoaders(srv, render.LoaderOptions{})
	tilemap.RegisterLoaders(srv)
	RegisterLoaders(srv)

	h, err := LoadWorldSync(srv.Global(), "w/forest.world.json")
	if err != nil {
		t.Fatalf("a missing tileset fails the world: %v", err)
	}
	w := WorldStoreOf(srv).Get(h)
	ts := tilemap.TilesetStoreOf(srv)
	if len(w.Tilesets) != 1 || ts.Ready(w.Tilesets[0]) || ts.Err(w.Tilesets[0]) == nil {
		t.Fatalf("tileset handle: ready=%v err=%v", ts.Ready(w.Tilesets[0]), ts.Err(w.Tilesets[0]))
	}
	if !strings.Contains(ts.Err(w.Tilesets[0]).Error(), "tiles/t.tsj") {
		t.Errorf("tileset error %q", ts.Err(w.Tilesets[0]))
	}
	if !w.Effects[2].IsZero() {
		t.Error("the missing effect shader is set")
	}
	if len(errs) != 2 {
		t.Errorf("reported %d errors, want the tileset's and the shader's: %v", len(errs), errs)
	}
	for _, err := range errs {
		if strings.Contains(err.Error(), "forest.world.json") {
			t.Errorf("the world reported: %v", err)
		}
	}
}
