package fileformat

import (
	"bytes"
	"encoding/xml"
	"io"
)

// detectXML finds the root element, skipping the prolog and comments, and
// reads nothing past its start tag.
func detectXML(data []byte) Format {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	for {
		tok, err := d.RawToken()
		if err != nil && err != io.EOF || tok == nil {
			return Unknown
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "tileset":
				return TiledTileset
			case "map":
				return TiledMapXML
			case "TextureAtlas":
				return TextureAtlasXML
			}
			return Unknown
		}
	}
}
