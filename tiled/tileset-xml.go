package tiled

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The *.tsx format (https://doc.mapeditor.org/en/stable/reference/tmx-map-format/#tileset)
// is decoded into the structs below and converted to a rawTileset, the
// JSON model, so both formats share decodeTileset and its checks and decode
// to the same Tileset. Only what rawTileset models is read; other elements
// (grid, wangsets, terraintypes, transformations) are ignored like the
// unknown JSON fields.

type xmlTileset struct {
	XMLName         xml.Name       `xml:"tileset"`
	Version         string         `xml:"version,attr"`
	Name            string         `xml:"name,attr"`
	Class           string         `xml:"class,attr"`
	TileWidth       int            `xml:"tilewidth,attr"`
	TileHeight      int            `xml:"tileheight,attr"`
	TileCount       int            `xml:"tilecount,attr"`
	Columns         int            `xml:"columns,attr"`
	Margin          int            `xml:"margin,attr"`
	Spacing         int            `xml:"spacing,attr"`
	ObjectAlignment string         `xml:"objectalignment,attr"`
	TileRenderSize  string         `xml:"tilerendersize,attr"`
	FillMode        string         `xml:"fillmode,attr"`
	TileOffset      *xmlPoint      `xml:"tileoffset"`
	Image           *xmlImage      `xml:"image"`
	Properties      *xmlProperties `xml:"properties"`
	Tiles           []xmlTile      `xml:"tile"`
}

type xmlPoint struct {
	X float64 `xml:"x,attr"`
	Y float64 `xml:"y,attr"`
}

type xmlImage struct {
	Source string `xml:"source,attr"`
	// Trans is the transparent color key, "rrggbb" without '#'.
	Trans  string    `xml:"trans,attr"`
	Width  int       `xml:"width,attr"`
	Height int       `xml:"height,attr"`
	Data   *struct{} `xml:"data"` // image data embedded in the file
}

type xmlTile struct {
	ID          int     `xml:"id,attr"`
	Type        string  `xml:"type,attr"`
	Class       string  `xml:"class,attr"`
	Probability float64 `xml:"probability,attr"`
	// x, y, width and height select a sub-rectangle of a collection image.
	X           *int            `xml:"x,attr"`
	Y           *int            `xml:"y,attr"`
	Width       *int            `xml:"width,attr"`
	Height      *int            `xml:"height,attr"`
	Image       *xmlImage       `xml:"image"`
	Animation   *xmlAnimation   `xml:"animation"`
	ObjectGroup *xmlObjectGroup `xml:"objectgroup"`
	Properties  *xmlProperties  `xml:"properties"`
}

type xmlAnimation struct {
	Frames []rawFrame `xml:"frame"`
}

type xmlObjectGroup struct {
	Objects []xmlObject `xml:"object"`
}

type xmlObject struct {
	ID         int            `xml:"id,attr"`
	Name       string         `xml:"name,attr"`
	Type       string         `xml:"type,attr"`
	Class      string         `xml:"class,attr"`
	X          float64        `xml:"x,attr"`
	Y          float64        `xml:"y,attr"`
	Width      float64        `xml:"width,attr"`
	Height     float64        `xml:"height,attr"`
	Rotation   float64        `xml:"rotation,attr"`
	Visible    *bool          `xml:"visible,attr"` // "0" or "1"
	GID        *uint32        `xml:"gid,attr"`
	Template   string         `xml:"template,attr"`
	Point      *struct{}      `xml:"point"`
	Ellipse    *struct{}      `xml:"ellipse"`
	Polygon    *xmlPoints     `xml:"polygon"`
	Polyline   *xmlPoints     `xml:"polyline"`
	Text       *xmlText       `xml:"text"`
	Properties *xmlProperties `xml:"properties"`
}

type xmlPoints struct {
	Points string `xml:"points,attr"` // "x,y x,y ..."
}

type xmlText struct {
	Text       string `xml:",chardata"`
	FontFamily string `xml:"fontfamily,attr"`
	PixelSize  *int   `xml:"pixelsize,attr"`
	Wrap       bool   `xml:"wrap,attr"`
	Color      string `xml:"color,attr"`
	Bold       bool   `xml:"bold,attr"`
	Italic     bool   `xml:"italic,attr"`
	Underline  bool   `xml:"underline,attr"`
	Strikeout  bool   `xml:"strikeout,attr"`
	Kerning    *bool  `xml:"kerning,attr"`
	HAlign     string `xml:"halign,attr"`
	VAlign     string `xml:"valign,attr"`
}

type xmlProperties struct {
	List []xmlProperty `xml:"property"`
}

type xmlProperty struct {
	Name         string  `xml:"name,attr"`
	Type         string  `xml:"type,attr"`
	PropertyType string  `xml:"propertytype,attr"`
	Value        *string `xml:"value,attr"`
	// Text is the value of a string with line breaks, which Tiled writes as
	// the element's content instead of the value attribute.
	Text string `xml:",chardata"`
	// Members are the members of a class value.
	Members *xmlProperties `xml:"properties"`
}

// decodeTSX converts a *.tsx document to the JSON model. It returns a nil
// tileset only for a document that is not a tileset; otherwise the error
// collects the conversion problems, and the tileset is still checked.
func decodeTSX(data []byte) (*rawTileset, error) {
	var x xmlTileset
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("tileset: invalid XML: %w", err)
	}
	return x.raw()
}

// raw converts the tileset; the error collects the conversion problems.
func (x *xmlTileset) raw() (*rawTileset, error) {
	var errs []error
	r := &rawTileset{
		Version: rawVersion(x.Version), Name: x.Name, Class: x.Class,
		TileWidth: x.TileWidth, TileHeight: x.TileHeight, TileCount: x.TileCount,
		Columns: x.Columns, Margin: x.Margin, Spacing: x.Spacing,
		TileRenderSize: x.TileRenderSize, FillMode: x.FillMode, ObjectAlignment: x.ObjectAlignment,
		Properties: x.Properties.raw(),
	}
	if x.TileOffset != nil {
		r.TileOffset = &Point{x.TileOffset.X, x.TileOffset.Y}
	}
	if x.Image != nil {
		r.Image, r.ImageWidth, r.ImageHeight, r.TransparentKey = x.Image.Source, x.Image.Width, x.Image.Height, x.Image.Trans
		errs = append(errs, x.Image.check())
	}
	for i := range x.Tiles {
		t, err := x.Tiles[i].raw()
		r.Tiles = append(r.Tiles, t)
		errs = append(errs, withContext(fmt.Sprintf("tile %d", t.ID), err))
	}
	return r, errors.Join(errs...)
}

// check rejects image data embedded in the file: the engine loads images
// from files only.
func (im *xmlImage) check() error {
	if im.Data != nil && im.Source == "" {
		return unsupported("embedded image data", "save the image as a file next to the tileset")
	}
	return nil
}

func (x *xmlTile) raw() (rawTile, error) {
	t := rawTile{
		ID: x.ID, Type: x.Type, Class: x.Class, Probability: x.Probability,
		X: x.X, Y: x.Y, Width: x.Width, Height: x.Height,
		Properties: x.Properties.raw(),
	}
	var errs []error
	if x.Image != nil {
		t.Image, t.ImageWidth, t.ImageHeight = x.Image.Source, x.Image.Width, x.Image.Height
		errs = append(errs, x.Image.check())
		if x.Image.Trans != "" {
			errs = append(errs, unsupported("transparentcolor", "use an image with an alpha channel"))
		}
	}
	if x.Animation != nil {
		t.Animation = x.Animation.Frames
	}
	if x.ObjectGroup != nil {
		t.ObjectGroup = &rawObjectGroup{}
		for i := range x.ObjectGroup.Objects {
			o, err := x.ObjectGroup.Objects[i].raw()
			t.ObjectGroup.Objects = append(t.ObjectGroup.Objects, o)
			errs = append(errs, withContext(fmt.Sprintf("collision: object %d", o.ID), err))
		}
	}
	return t, errors.Join(errs...)
}

func (x *xmlObject) raw() (rawObject, error) {
	o := rawObject{
		ID: x.ID, Name: x.Name, Type: x.Type, Class: x.Class,
		X: x.X, Y: x.Y, Width: x.Width, Height: x.Height, Rotation: x.Rotation,
		Visible: x.Visible, GID: x.GID, Template: x.Template,
		Point: x.Point != nil, Ellipse: x.Ellipse != nil,
		Properties: x.Properties.raw(),
	}
	var errs []error
	if x.Polygon != nil {
		pts, err := parsePoints(x.Polygon.Points)
		o.Polygon = pts
		errs = append(errs, withContext("polygon", err))
	}
	if x.Polyline != nil {
		pts, err := parsePoints(x.Polyline.Points)
		o.Polyline = pts
		errs = append(errs, withContext("polyline", err))
	}
	if t := x.Text; t != nil {
		o.Text = &rawText{
			Text: t.Text, FontFamily: t.FontFamily, PixelSize: t.PixelSize, Wrap: t.Wrap, Color: t.Color,
			Bold: t.Bold, Italic: t.Italic, Underline: t.Underline, Strikeout: t.Strikeout,
			Kerning: t.Kerning, HAlign: t.HAlign, VAlign: t.VAlign,
		}
	}
	return o, errors.Join(errs...)
}

// parsePoints reads a TSX point list, "x,y x,y ...". The result is never nil,
// so an empty list still makes a polygon or polyline, as in JSON.
func parsePoints(s string) ([]Point, error) {
	fields := strings.Fields(s)
	out := make([]Point, 0, len(fields))
	for _, f := range fields {
		xs, ys, ok := strings.Cut(f, ",")
		x, errX := strconv.ParseFloat(xs, 64)
		y, errY := strconv.ParseFloat(ys, 64)
		if !ok || errX != nil || errY != nil {
			return out, fmt.Errorf("points %q: want \"x,y x,y ...\"", s)
		}
		out = append(out, Point{x, y})
	}
	return out, nil
}

// raw converts TSX properties to the JSON model, so decodeProperties checks
// and converts them as it does JSON ones. A nil list has no properties.
func (ps *xmlProperties) raw() []rawProperty {
	if ps == nil || len(ps.List) == 0 {
		return nil
	}
	out := make([]rawProperty, 0, len(ps.List))
	for i := range ps.List {
		p := &ps.List[i]
		out = append(out, rawProperty{Name: p.Name, Type: p.Type, PropertyType: p.PropertyType, Value: p.jsonValue()})
	}
	return out
}

// jsonValue returns the property's value as the JSON format writes it. A
// number or bool that does not parse becomes a JSON string, so that
// decodeProperties reports it with the property's name, as for JSON.
func (p *xmlProperty) jsonValue() json.RawMessage {
	switch p.Type {
	case "class":
		return p.Members.jsonObject()
	case "int", "float", "object":
		if p.Value == nil || *p.Value == "" {
			return json.RawMessage("null")
		}
		// Re-encoded rather than copied: ParseFloat accepts spellings
		// JSON does not ("+1", ".5", "0x10"); NaN and Inf fail to encode.
		if f, err := strconv.ParseFloat(*p.Value, 64); err == nil {
			if b, err := json.Marshal(f); err == nil {
				return b
			}
		}
	case "bool":
		if p.Value == nil || *p.Value == "" {
			return json.RawMessage("null")
		}
		if b, err := strconv.ParseBool(*p.Value); err == nil {
			return json.RawMessage(strconv.FormatBool(b))
		}
	}
	s := p.Text
	if p.Value != nil {
		s = *p.Value
	}
	b, _ := json.Marshal(s) // a string always marshals
	return b
}

// jsonObject returns the members of a class value as a JSON object, member
// name to value, as the JSON format writes it: the members' types are
// dropped there, so they are here too, and both formats decode to the same
// untyped members (see [Property]).
func (ps *xmlProperties) jsonObject() json.RawMessage {
	m := map[string]json.RawMessage{}
	if ps != nil {
		for i := range ps.List {
			m[ps.List[i].Name] = ps.List[i].jsonValue()
		}
	}
	b, _ := json.Marshal(m) // RawMessages built above are valid JSON
	return b
}
