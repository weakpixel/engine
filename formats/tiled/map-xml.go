package tiled

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
)

// The *.tmx format (https://doc.mapeditor.org/en/stable/reference/tmx-map-format/)
// is decoded into the structs below and converted to a rawMap, the JSON
// model, so both formats share decodeMap and its checks and decode to the
// same Map. The parts it shares with *.tsx are in tileset-xml.go.

type xmlMap struct {
	XMLName         xml.Name         `xml:"map"`
	Version         string           `xml:"version,attr"`
	Orientation     string           `xml:"orientation,attr"`
	RenderOrder     string           `xml:"renderorder,attr"`
	Width           int              `xml:"width,attr"`
	Height          int              `xml:"height,attr"`
	TileWidth       int              `xml:"tilewidth,attr"`
	TileHeight      int              `xml:"tileheight,attr"`
	Infinite        bool             `xml:"infinite,attr"` // "0" or "1"
	ParallaxOriginX float64          `xml:"parallaxoriginx,attr"`
	ParallaxOriginY float64          `xml:"parallaxoriginy,attr"`
	BackgroundColor string           `xml:"backgroundcolor,attr"`
	Class           string           `xml:"class,attr"`
	Properties      *xmlProperties   `xml:"properties"`
	Tilesets        []xmlTilesetLink `xml:"tileset"`
	// Layers takes every other element: a layer's kind is its element's
	// name, and only one list for all kinds keeps their draw order.
	Layers []xmlLayer `xml:",any"`
}

// xmlTilesetLink is a tileset in a map: a reference with only FirstGID and
// Source, or the tileset itself.
type xmlTilesetLink struct {
	FirstGID uint32 `xml:"firstgid,attr"`
	Source   string `xml:"source,attr"`
	xmlTileset
}

// xmlLayer is a layer of any kind, or an element that is none (such as
// editorsettings), which raw leaves out.
type xmlLayer struct {
	XMLName    xml.Name
	ID         int            `xml:"id,attr"`
	Name       string         `xml:"name,attr"`
	Class      string         `xml:"class,attr"`
	OffsetX    float64        `xml:"offsetx,attr"`
	OffsetY    float64        `xml:"offsety,attr"`
	ParallaxX  *float64       `xml:"parallaxx,attr"`
	ParallaxY  *float64       `xml:"parallaxy,attr"`
	Opacity    *float64       `xml:"opacity,attr"`
	Visible    *bool          `xml:"visible,attr"` // "0" or "1"
	TintColor  string         `xml:"tintcolor,attr"`
	Width      int            `xml:"width,attr"`
	Height     int            `xml:"height,attr"`
	DrawOrder  string         `xml:"draworder,attr"`
	RepeatX    bool           `xml:"repeatx,attr"`
	RepeatY    bool           `xml:"repeaty,attr"`
	Properties *xmlProperties `xml:"properties"`
	Data       *xmlData       `xml:"data"`
	Objects    []xmlObject    `xml:"object"`
	Image      *xmlImage      `xml:"image"`
	// Layers are the children of a group, in draw order.
	Layers []xmlLayer `xml:",any"`
}

// xmlLayerTypes are the layer types of the JSON format by element name.
var xmlLayerTypes = map[string]string{
	"layer": "tilelayer", "objectgroup": "objectgroup", "imagelayer": "imagelayer", "group": "group",
}

type xmlData struct {
	Encoding    string     `xml:"encoding,attr"`
	Compression string     `xml:"compression,attr"`
	Chunks      []xmlChunk `xml:"chunk"` // of an infinite map
	xmlCells
}

type xmlChunk struct {
	X      int `xml:"x,attr"`
	Y      int `xml:"y,attr"`
	Width  int `xml:"width,attr"`
	Height int `xml:"height,attr"`
	xmlCells
}

// xmlCells are the cells of a layer or chunk: text in the encoding of the
// data element, or without an encoding one tile element per cell.
type xmlCells struct {
	Text  string `xml:",chardata"`
	Tiles []struct {
		GID uint32 `xml:"gid,attr"`
	} `xml:"tile"`
}

// decodeTMX converts a *.tmx document to the JSON model. It returns a nil
// map only for a document that is not a map; otherwise the error collects
// the conversion problems, and the map is still checked.
func decodeTMX(data []byte) (*rawMap, error) {
	var x xmlMap
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("map: invalid XML: %w", err)
	}
	var errs []error
	r := &rawMap{
		Version: rawVersion(x.Version), Orientation: x.Orientation, RenderOrder: x.RenderOrder,
		Width: x.Width, Height: x.Height, TileWidth: x.TileWidth, TileHeight: x.TileHeight,
		Infinite: x.Infinite, ParallaxOriginX: x.ParallaxOriginX, ParallaxOriginY: x.ParallaxOriginY,
		BackgroundColor: x.BackgroundColor, Class: x.Class, Properties: x.Properties.raw(),
	}
	for i := range x.Tilesets {
		link := &x.Tilesets[i]
		ts, err := link.raw()
		ts.FirstGID, ts.Source = link.FirstGID, link.Source
		r.Tilesets = append(r.Tilesets, *ts)
		errs = append(errs, withContext(fmt.Sprintf("tileset %d (firstgid %d)", i, link.FirstGID), err))
	}
	layers, err := rawLayers(x.Layers, "")
	r.Layers = layers
	return r, errors.Join(append(errs, err)...)
}

// rawLayers converts the layers among elems. path is the group path of the
// list ("" at the top), used to give errors context.
func rawLayers(elems []xmlLayer, path string) ([]rawLayer, error) {
	var out []rawLayer
	var errs []error
	for i := range elems {
		x := &elems[i]
		typ, ok := xmlLayerTypes[x.XMLName.Local]
		if !ok {
			continue
		}
		p := path + x.Name
		l, err := x.raw(typ)
		errs = append(errs, withContext(fmt.Sprintf("layer %q", p), err))
		l.Layers, err = rawLayers(x.Layers, p+"/")
		errs = append(errs, err) // children report with their own paths
		out = append(out, l)
	}
	return out, errors.Join(errs...)
}

// raw converts a layer of the JSON type typ without its children.
func (x *xmlLayer) raw(typ string) (rawLayer, error) {
	l := rawLayer{
		Type: typ, ID: x.ID, Name: x.Name, Class: x.Class,
		OffsetX: x.OffsetX, OffsetY: x.OffsetY, ParallaxX: x.ParallaxX, ParallaxY: x.ParallaxY,
		Opacity: x.Opacity, Visible: x.Visible, TintColor: x.TintColor, Properties: x.Properties.raw(),
		Width: x.Width, Height: x.Height, DrawOrder: x.DrawOrder, RepeatX: x.RepeatX, RepeatY: x.RepeatY,
	}
	var errs []error
	if x.Data != nil {
		x.Data.fill(&l)
	}
	for i := range x.Objects {
		o, err := x.Objects[i].raw()
		l.Objects = append(l.Objects, o)
		errs = append(errs, withContext(fmt.Sprintf("object %d", o.ID), err))
	}
	if im := x.Image; im != nil {
		l.Image, l.ImageWidth, l.ImageHeight, l.TransparentKey = im.Source, im.Width, im.Height, im.Trans
		errs = append(errs, im.check())
	}
	return l, errors.Join(errs...)
}

// fill sets the tile data of l.
func (d *xmlData) fill(l *rawLayer) {
	l.Encoding, l.Compression = d.Encoding, d.Compression
	if len(d.Chunks) == 0 {
		l.Data = d.json(d.Encoding)
		return
	}
	// The JSON format gives the bounds of the chunks; TMX has the map's size
	// there, so they are computed.
	minX, minY := d.Chunks[0].X, d.Chunks[0].Y
	maxX, maxY := minX, minY
	for i := range d.Chunks {
		c := &d.Chunks[i]
		l.Chunks = append(l.Chunks, rawChunk{X: c.X, Y: c.Y, Width: c.Width, Height: c.Height, Data: c.json(d.Encoding)})
		minX, minY = min(minX, c.X), min(minY, c.Y)
		maxX, maxY = max(maxX, c.X+c.Width), max(maxY, c.Y+c.Height)
	}
	l.StartX, l.StartY, l.Width, l.Height = minX, minY, maxX-minX, maxY-minY
}

// json returns the cells as the JSON format writes them: an array of GIDs,
// or a string for base64. It is nil for a data element without any. Bad CSV
// makes bad JSON, which decodeData reports with the layer's name.
func (c *xmlCells) json(encoding string) json.RawMessage {
	text := strings.TrimSpace(c.Text)
	switch {
	case encoding == "" && len(c.Tiles) > 0:
		gids := make([]uint32, len(c.Tiles))
		for i, t := range c.Tiles {
			gids[i] = t.GID
		}
		b, _ := json.Marshal(gids) // numbers always marshal
		return b
	case text == "":
		return nil
	case encoding == "csv":
		return json.RawMessage("[" + text + "]")
	}
	b, _ := json.Marshal(text) // a string always marshals
	return b
}
