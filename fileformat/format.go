package fileformat

import (
	"bytes"
	"strings"
)

// MaxSize is the largest file, in bytes, that callers hand to [Detect]; a
// larger file is not sniffed.
const MaxSize = 4 << 20

// Format is a recognized file format.
type Format int

// The formats [Detect] recognizes.
const (
	Unknown         Format = iota // none of the formats below
	TiledMap                      // a Tiled map in JSON
	TiledMapXML                   // a Tiled map in XML (TMX), which the engine does not read
	TiledTileset                  // a Tiled tileset, JSON or XML
	TiledWorld                    // a Tiled world, which the engine does not read
	Aseprite                      // an Aseprite JSON export
	TexturePacker                 // a TexturePacker JSON atlas
	TextureAtlasXML               // a Starling/ShoeBox TextureAtlas in XML
)

var names = [...]string{"unknown", "Tiled map", "Tiled XML map", "Tiled tileset", "Tiled world", "Aseprite export", "TexturePacker atlas", "TextureAtlas XML"}

// String returns the name of the format.
func (f Format) String() string {
	if f < 0 || int(f) >= len(names) {
		return "unknown"
	}
	return names[f]
}

// Sniffs reports whether the file name is generic enough that its content
// should be looked at: it ends in .json or .xml, in any case. Callers check
// their own suffixes first; a name with a well-defined suffix is never
// sniffed.
func Sniffs(name string) bool {
	n := strings.ToLower(name)
	return strings.HasSuffix(n, ".json") || strings.HasSuffix(n, ".xml")
}

// Detect returns the format of the document data, or [Unknown]. It never
// panics: garbage, an empty slice and truncated JSON are Unknown. A document
// over [MaxSize] is Unknown.
func Detect(data []byte) Format {
	if len(data) > MaxSize {
		return Unknown
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	data = bytes.TrimLeft(data, " \t\r\n")
	if len(data) == 0 {
		return Unknown
	}
	switch data[0] {
	case '{':
		return detectJSON(data)
	case '<':
		return detectXML(data)
	}
	return Unknown
}
