package tilemap

import (
	"strings"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// mapLoader loads every [Map]. The key decides the input format: a room of
// a native world ("forest.world.json#start") goes through the room adapter,
// anything else is a Tiled map and goes through the Tiled adapter. Both fill
// a mapSpec for buildMap.
type mapLoader struct {
	tilesets TilesetStore
	sprites  render.SpriteStore
	// docs keeps decoded world documents for room keys (world-docs.go).
	docs *worldDocs
}

// mapFile is Decode's result: exactly one of tiled and room is set.
type mapFile struct {
	tiled *tiledMapFile
	room  *roomMapFile
}

// IsRoomKey reports whether key names a room of a native world: a
// "*.world.json" path with a room id after '#'.
func IsRoomKey(key string) bool {
	p, sub, ok := strings.Cut(key, "#")
	return ok && sub != "" && fileformat.HasSuffix(p, worldfile.Suffix)
}

func (l mapLoader) Decode(ctx *asset.DecodeContext, data []byte) (mapFile, error) {
	if fileformat.HasSuffix(ctx.Key.Path, worldfile.Suffix) {
		r, err := decodeRoom(ctx, l.docs, data)
		if err != nil {
			return mapFile{}, err
		}
		return mapFile{room: &r}, nil
	}
	t, err := decodeTiled(ctx, data)
	if err != nil {
		return mapFile{}, err
	}
	return mapFile{tiled: &t}, nil
}

func (l mapLoader) Finish(ctx *asset.FinishContext, dec mapFile) (Map, error) {
	if dec.room != nil {
		return l.finishRoom(ctx, *dec.room)
	}
	return l.finishTiled(ctx, *dec.tiled)
}

func (mapLoader) Unload(*Map) {}
