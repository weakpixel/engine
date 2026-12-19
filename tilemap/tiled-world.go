package tilemap

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tiled"
)

// TiledWorld is a loaded Tiled world (*.world): maps placed side by side. Load it
// with [LoadTiledWorld]; it is Ready when every map is, and fails if any map
// fails. Spawn it with [SpawnTiledWorld].
type TiledWorld struct {
	Maps []TiledWorldMap
}

// TiledWorldMap is one map of a [TiledWorld].
type TiledWorldMap struct {
	Map MapHandle
	// Pos is the map's top-left corner relative to the world's origin, in
	// pixels.
	Pos gfx.Vec2
}

type tiledWorldFile struct {
	file *tiled.World
	maps []asset.DepRef[Map]
}

type tiledWorldLoader struct{}

func (tiledWorldLoader) Decode(ctx *asset.DecodeContext, data []byte) (tiledWorldFile, error) {
	file, err := tiled.DecodeWorld(data)
	if err != nil {
		return tiledWorldFile{}, err
	}
	spec := tiledWorldFile{file: file, maps: make([]asset.DepRef[Map], len(file.Maps))}
	for i, m := range file.Maps {
		spec.maps[i] = asset.Dep[Map](ctx, m.FileName)
	}
	return spec, nil
}

func (tiledWorldLoader) Finish(ctx *asset.FinishContext, spec tiledWorldFile) (TiledWorld, error) {
	w := TiledWorld{Maps: make([]TiledWorldMap, len(spec.maps))}
	for i, ref := range spec.maps {
		m := spec.file.Maps[i]
		w.Maps[i] = TiledWorldMap{
			Map: MapHandle{Ref: asset.Resolve(ctx, ref).Ref()},
			Pos: gfx.Vec2{X: float32(m.X), Y: float32(m.Y)},
		}
	}
	return w, nil
}

func (tiledWorldLoader) Unload(*TiledWorld) {}
