package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// screenWorld is roomWorld whose layer fx (200) is fixed to the screen, with a
// hint on it in both rooms.
var screenWorld = strings.NewReplacer(`"id":"fx",`, `"id":"fx","screen":true,`,
	`{"id":"lamp",`, `{"id":"hint","layer":"fx","components":{`+roomAt(3, 4)+`,`+roomSprite(7)+`}},{"id":"lamp",`).
	Replace(roomWorld(`[{"id":"hint","layer":"fx","components":{` + roomAt(10, 20) + `,` + roomSprite(5) + `}},
		{"id":"icon","layer":"fx","components":{` + roomAt(0, 0) + `,` + roomSprite(0) + `,` + roomParent("hint", 0, 1) + `}},
		{"id":"hero","layer":"actors","components":{` + roomAt(1, 1) + `,` + roomSprite(0) + `}}]`))

// spawnOnLayer spawns the prefab key on the installed world's layer id.
func spawnOnLayer(t *testing.T, e *Engine, key, id string) ecs.Entity {
	t.Helper()
	h, err := prefab.LoadSync(e.Assets().Global(), key)
	if err != nil {
		t.Fatal(err)
	}
	root := e.World().ReserveEntity()
	prefab.StoreOf(e.Assets()).Get(h).SpawnReservedOnLayer(root, e.WorldLayers().Base(id))
	return root
}

// screenItems returns the layers of the sprites drawn in screen space.
func screenItems(e *Engine) (layers []int16) {
	for i := range e.queue.Len() {
		if it := e.queue.At(i); it.Space == render.ScreenSpace {
			layers = append(layers, it.Layer)
		}
	}
	return layers
}

// TestScreenLayerPlacement: what a room or a spawn puts on a screen layer is
// fixed to the screen at the position it was written with, children included.
func TestScreenLayerPlacement(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, screenWorld), nil)
	update(t, e, 1)
	// Not 0 with a real window, whose input Ebiten allocates for.
	base := testing.AllocsPerRun(50, func() { e.Update() })
	rm := loadRoom(t, e, "start")
	w := e.World()
	hint, icon, hero := rm.Objects()[0].Entity, rm.Objects()[1].Entity, rm.Objects()[2].Entity
	for _, en := range []ecs.Entity{hint, icon} {
		if !ecs.HasComp[gfx.ScreenSpace](w, en) {
			t.Errorf("%v has no ScreenSpace", en)
		}
	}
	if ecs.HasComp[gfx.ScreenSpace](w, hero) {
		t.Error("an object on another layer has ScreenSpace")
	}
	if got := ecs.GetComp[gfx.Transform](w, hint).Pos; got != (gfx.Vec2{X: 10, Y: 20}) {
		t.Errorf("hint at %v, want its position in the file", got)
	}

	menu := spawnOnLayer(t, e, "prefabs/knight.prefab.json", "fx")
	knight := spawnOnLayer(t, e, "prefabs/knight.prefab.json", "actors")
	e.Camera().Pos = gfx.Vec2{X: 500, Y: 500}
	update(t, e, 1)
	if !ecs.HasComp[gfx.ScreenSpace](w, menu) || ecs.HasComp[gfx.ScreenSpace](w, knight) {
		t.Error("ScreenSpace does not follow the layer of the spawn")
	}
	// Hint, icon, and the menu's body, sword and shadow; nothing is culled.
	if got := screenItems(e); !slices.Equal(got, []int16{200, 201, 202, 205, 206}) {
		t.Errorf("screen items on layers %v", got)
	}
	if n := testing.AllocsPerRun(50, func() { e.Update() }); n > base {
		t.Errorf("Update: %v allocs, want %v as without the room", n, base)
	}
}

// TestScreenLayerActiveRoom: of the rooms loaded side by side only the active
// one shows what it placed on the screen.
func TestScreenLayerActiveRoom(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, screenWorld), nil)
	want := func(when string, layers ...int16) {
		t.Helper()
		update(t, e, 1)
		if got := screenItems(e); !slices.Equal(got, layers) {
			t.Errorf("%s: screen items on layers %v, want %v", when, got, layers)
		}
	}
	start := loadRoom(t, e, "start")
	loft, err := e.LoadRoom("w.world.json", "loft", tilemap.SpawnOptions{KeepEffects: true})
	if err != nil {
		t.Fatal(err)
	}
	update(t, e, 5)
	if !loft.Spawned() {
		t.Fatal("loft did not spawn")
	}
	want("loft beside start", 205, 206)
	menu := spawnOnLayer(t, e, "prefabs/knight.prefab.json", "fx")
	e.ApplyRoomEffects(loft)
	want("loft is the active room, the menu belongs to none", 200, 201, 202, 207)
	e.World().DeleteEntity(menu)

	// An object taken out of its room belongs to no room.
	hint := start.Objects()[0].Entity
	start.TakeObjects(hint, hint, start.Objects()[1].Entity)
	want("the hint was taken out of start", 205, 206, 207)
	e.UnloadRoom(loft)
	want("loft is gone", 205, 206)
}
