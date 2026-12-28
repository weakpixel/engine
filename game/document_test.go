package game

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/engine/runtime/god"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
)

const visualDoc = `{"objects":[{"components":{"Transform":{"Pos":{"X":1,"Y":2},"Rot":0,"Scale":{"X":1,"Y":1}},"Sprite":{"ID":"","Layer":0,"Origin":{"X":0,"Y":0},"FlipX":false,"FlipY":false,"Tint":"#00000000","Blend":0,"Hidden":false}}}]}`

func TestLoadDocument(t *testing.T) {
	e := New(Config{NoAudio: true, InlineAssets: true}) // no FS: the document comes from memory
	defer e.Close()
	view := ecs.NewView1[gfx.Transform](e.World())

	l, err := e.LoadDocument("unsaved.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	if l.Path() != "unsaved.json" || len(l.Objects()) != 1 || count(view) != 1 {
		t.Fatalf("path=%q objects=%d entities=%d", l.Path(), len(l.Objects()), count(view))
	}

	if _, err := e.LoadDocument("bad.json", []byte(`{"objects":[{"components":{"Nope":{}}}]}`)); err == nil ||
		!strings.Contains(err.Error(), `game: LoadDocument "bad.json": objects[0]: component Nope is not registered`) {
		t.Fatalf("invalid document: %v", err)
	}
	if count(view) != 1 {
		t.Fatal("an invalid document spawned entities")
	}
	if got := e.Rooms(); len(got) != 1 || got[0] != l {
		t.Fatalf("Rooms = %v, want only the valid document", got)
	}
}

func TestRooms(t *testing.T) {
	fsys := mapFiles(t)
	fsys["lvl.json"] = &fstest.MapFile{Data: []byte(visualDoc)}
	e := New(Config{NoAudio: true, InlineAssets: true, FS: fsys})
	defer e.Close()

	god, err := loadDoc(e, "lvl.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := e.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mem, err := e.LoadDocument("mem.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Rooms(); !slices.Equal(got, []*Room{god, m, mem}) {
		t.Fatalf("Rooms = %v", got)
	}

	// The result is a copy.
	got := e.Rooms()
	got[0] = nil
	if e.Rooms()[0] != god {
		t.Fatal("Rooms returned the engine's own slice")
	}

	e.UnloadRoom(m)
	e.UnloadRoom(m)
	if got := e.Rooms(); !slices.Equal(got, []*Room{god, mem}) {
		t.Fatalf("Rooms after unloading the map = %v", got)
	}
	e.UnloadRoom(god)
	e.UnloadRoom(mem)
	if len(e.Rooms()) != 0 {
		t.Fatalf("Rooms after unloading all = %v", e.Rooms())
	}
}

func TestRoomSetObjectsAndScope(t *testing.T) {
	e := New(Config{NoAudio: true, InlineAssets: true, FS: mapFiles(t)})
	defer e.Close()
	l, err := e.LoadDocument("mem.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	if l.Scope() == nil {
		t.Fatal("no scope")
	}
	w := e.World()
	old := l.Objects()
	added := god.Object{Entity: w.NewEntity()}
	l.SetObjects(append(slices.Clone(old[1:]), added))

	e.UnloadRoom(l)
	if !w.IsAlive(old[0].Entity) {
		t.Error("an object no longer listed was deleted")
	}
	if w.IsAlive(added.Entity) {
		t.Error("a listed object survived UnloadRoom")
	}
	if l.Scope() != nil {
		t.Error("Scope after UnloadRoom is not nil")
	}
}

func TestDocumentName(t *testing.T) {
	e := New(Config{NoAudio: true, InlineAssets: true, FS: prefabFiles(t), OnAssetError: func(error) {}})
	defer e.Close()
	const inst = `{"id":"a","runtime/prefab":"prefabs/box.prefab.json"}`
	for _, tc := range []struct{ name, doc, want string }{
		{"named", `{"name":"Forest","objects":[]}`, "Forest"},
		{"unnamed", `{"objects":[]}`, ""},
		{"named with prefabs", `{"name":"Cave","objects":[` + inst + `]}`, "Cave"},
		{"unnamed with prefabs", `{"objects":[` + inst + `]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := e.LoadDocument(tc.name+".json", []byte(tc.doc))
			if err != nil {
				t.Fatal(err)
			}
			if l.Name() != tc.want {
				t.Errorf("Name() = %q before spawn, want %q", l.Name(), tc.want)
			}
			tickUntil(t, e, l.Spawned, func() {})
			if l.Name() != tc.want {
				t.Errorf("Name() = %q after spawn, want %q", l.Name(), tc.want)
			}
			e.UnloadRoom(l)
			if l.Name() != "" {
				t.Errorf("Name() = %q after UnloadRoom", l.Name())
			}
		})
	}
}

// With Config.KeepAlive a room that is unloaded and loaded again reuses its
// art: the second load fires no EventLoaded.
func TestKeepAliveReloadsNothing(t *testing.T) {
	for _, tt := range []struct {
		name      string
		keepAlive int64
		wantLoads bool
	}{{"off", 0, true}, {"on", 1 << 20, false}} {
		t.Run(tt.name, func(t *testing.T) {
			e := New(Config{NoAudio: true, FS: mapFiles(t), KeepAlive: tt.keepAlive})
			defer e.Close()
			// Update until the map and its tileset are loaded; reports whether
			// any asset finished loading meanwhile.
			update := func() (loaded bool) {
				for range 100 {
					time.Sleep(time.Millisecond) // the decode workers run in parallel
					for ev := range e.Assets().Update().All() {
						loaded = loaded || ev.Kind == asset.EventLoaded
					}
				}
				return loaded
			}
			l, err := e.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !update() {
				t.Fatal("first load loaded nothing")
			}
			e.UnloadRoom(l)
			update()
			if _, err := e.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{}); err != nil {
				t.Fatal(err)
			}
			loaded := update()
			if loaded != tt.wantLoads {
				t.Fatalf("EventLoaded on the second load = %v, want %v", loaded, tt.wantLoads)
			}
		})
	}
}
