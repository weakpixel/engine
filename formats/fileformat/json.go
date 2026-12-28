package fileformat

import (
	"encoding/json"
	"strings"
)

// jsonProbe holds the few fields that tell the JSON formats apart. Values
// whose type differs between formats stay raw, so one probe fits all.
type jsonProbe struct {
	Type        string          `json:"type"`
	Orientation json.RawMessage `json:"orientation"`
	Layers      json.RawMessage `json:"layers"`
	TileWidth   json.RawMessage `json:"tilewidth"`
	TileCount   json.RawMessage `json:"tilecount"`
	Maps        []struct {
		FileName *string `json:"fileName"`
	} `json:"maps"`
	Frames json.RawMessage `json:"frames"`
	Meta   struct {
		App   string `json:"app"`
		Image string `json:"image"`
	} `json:"meta"`
}

func detectJSON(data []byte) Format {
	var p jsonProbe
	if json.Unmarshal(data, &p) != nil {
		return Unknown
	}
	switch p.Type {
	case "map":
		return TiledMap
	case "tileset":
		return TiledTileset
	case "world":
		return TiledWorld
	}
	switch {
	case p.Orientation != nil && p.Layers != nil:
		return TiledMap
	case p.TileWidth != nil && p.TileCount != nil && p.Layers == nil:
		return TiledTileset
	case worldMaps(p):
		return TiledWorld
	case p.Frames != nil && strings.Contains(strings.ToLower(p.Meta.App), "aseprite"):
		// Checked before TexturePacker: an Aseprite export has the same shape.
		return Aseprite
	case p.Frames != nil && p.Meta.Image != "":
		return TexturePacker
	}
	return Unknown
}

// worldMaps reports whether p has a non-empty "maps" list whose entries all
// have a fileName.
func worldMaps(p jsonProbe) bool {
	if len(p.Maps) == 0 {
		return false
	}
	for _, m := range p.Maps {
		if m.FileName == nil {
			return false
		}
	}
	return true
}
