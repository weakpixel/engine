package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/prefab"
)

// prefabSpawn queues spawning the prefab p with overrides (component
// values that replace or add the root's) and returns the root entity,
// which exists at the end of the stage and belongs to the calling
// system's scene, like world.Spawn. It fails for a prefab that is not
// ready: a constant key is loaded before the script starts, a key built at
// run time loads on first use (check prefab.Ready).
//
// +script:export:ns=prefab,name=Spawn
func prefabSpawn(ctx *game.Context, p gfx.PrefabHandle, overrides ...any) (ecs.Entity, error) {
	return prefabSpawnAtLayer(ctx, p, nil, overrides...)
}

func prefabSpawnAtLayer(ctx *game.Context, p gfx.PrefabHandle, base *int16, overrides ...any) (ecs.Entity, error) {
	store := prefab.StoreOf(ctx.Engine.Assets())
	switch _, state := store.Lookup(p); {
	case p.IsZero():
		return ecs.Entity{}, errors.New("nil prefab")
	case state == asset.Failed:
		return ecs.Entity{}, fmt.Errorf("%s failed to load: %w", store.Key(p), store.Err(p))
	case state != asset.Ready:
		return ecs.Entity{}, fmt.Errorf("%s is not ready (%s)", store.Key(p), state)
	}
	root := ctx.World.ReserveEntity()
	scene := ctx.Scene
	ctx.Commands.Do(func(w *ecs.World) {
		switch {
		case !w.IsReserved(root): // despawned in the same stage
		case store.Ready(p):
			if base == nil {
				store.SpawnReserved(p, root, overrides...)
			} else {
				store.Get(p).SpawnReservedOnLayer(root, *base, overrides...)
			}
			scene.Own(root)
		default: // reloading since: release the handle
			w.DeleteEntity(root)
		}
	})
	return root, nil
}

// prefabSpawnOnLayer queues spawning p with its drawn components in the
// screen-layer band beginning at base. The remaining arguments are ordinary
// prefab overrides. The prefab's serialized component values are preserved.
//
// +script:export:ns=prefab,name=SpawnOnLayer
func prefabSpawnOnLayer(ctx *game.Context, p gfx.PrefabHandle, base int, overrides ...any) (ecs.Entity, error) {
	b := int16(base)
	return prefabSpawnAtLayer(ctx, p, &b, overrides...)
}

// prefabLoad returns the prefab p, which a key loads: prefab.Load(key)
// starts loading a prefab whose key is built at run time.
//
// +script:export:ns=prefab,name=Load
func prefabLoad(p gfx.PrefabHandle) gfx.PrefabHandle { return p }

// prefabReady reports whether the prefab p is loaded and can spawn.
//
// +script:export:ns=prefab,name=Ready
func prefabReady(ctx *game.Context, p gfx.PrefabHandle) bool {
	return prefab.StoreOf(ctx.Engine.Assets()).Ready(p)
}
