package tilemap

import (
	"fmt"
	"strings"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/render"
)

// mapLoader loads every [Map], a room of a native world, with the room
// adapter (room-adapter.go).
type mapLoader struct {
	tilesets TilesetStore
	sprites  render.SpriteStore
	// docs keeps decoded world documents for room keys (world-docs.go).
	docs *worldDocs
}

// IsRoomKey reports whether key names a room of a native world: a
// "*.world.json" path with a room id after '#'.
func IsRoomKey(key string) bool {
	p, sub, ok := strings.Cut(key, "#")
	return ok && sub != "" && fileformat.HasSuffix(p, worldfile.Suffix)
}

func (l mapLoader) Decode(ctx *asset.DecodeContext, data []byte) (roomMapFile, error) {
	if !fileformat.HasSuffix(ctx.Key.Path, worldfile.Suffix) {
		return roomMapFile{}, fmt.Errorf("not a room of a world: want <name>%s#<room>", worldfile.Suffix)
	}
	return decodeRoom(ctx, l.docs, data)
}

func (l mapLoader) Finish(ctx *asset.FinishContext, dec roomMapFile) (Map, error) {
	return l.finishRoom(ctx, dec)
}

func (mapLoader) Unload(*Map) {}
