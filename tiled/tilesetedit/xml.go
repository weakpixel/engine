package tilesetedit

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/tiled"
)

// xmlFormat edits a *.tsx text.
type xmlFormat struct{}

// element is an XML element with its place in the text. A self-closing
// element has inner == closing == end.
type element struct {
	name  string
	attrs []xml.Attr
	// start is the '<' of the start tag, inner the byte after the start tag,
	// closing the '<' of the end tag and end the byte after it.
	start, inner, closing, end int
	children                   []*element
}

// parseXML returns the root element of doc.
func parseXML(doc []byte) (*element, error) {
	d := xml.NewDecoder(bytes.NewReader(doc))
	var root *element
	var open []*element
	for {
		at := int(d.InputOffset())
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		after := int(d.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			e := &element{name: t.Name.Local, attrs: t.Copy().Attr, start: at, inner: after}
			if len(open) > 0 {
				p := open[len(open)-1]
				p.children = append(p.children, e)
			} else if root == nil {
				root = e
			}
			open = append(open, e)
		case xml.EndElement:
			// A self-closing element ends where its start tag does.
			e := open[len(open)-1]
			e.closing, e.end = at, after
			open = open[:len(open)-1]
		}
	}
	if root == nil {
		return nil, errors.New("the text has no element")
	}
	return root, nil
}

// attr returns the value of an attribute, "" when the element has none.
func (e *element) attr(name string) string {
	for _, a := range e.attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// child returns the first child element with the name, nil for none.
func (e *element) child(name string) *element {
	for _, c := range e.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// tile returns the tile element with the local id, nil for none.
func (e *element) tile(id int) *element {
	for _, c := range e.children {
		if c.name == "tile" && c.attr("id") == strconv.Itoa(id) {
			return c
		}
	}
	return nil
}

// property returns the element of a property in a <properties> list, nil
// for none or a nil list.
func (e *element) property(name string) *element {
	if e == nil {
		return nil
	}
	for _, c := range e.children {
		if c.name == "property" && c.attr("name") == name {
			return c
		}
	}
	return nil
}

// xmlLayout is how the text is laid out: its line ending, "" for a text
// without lines, and the indentation of one level.
type xmlLayout struct{ eol, unit string }

func layoutOf(doc []byte, root *element) xmlLayout {
	l := xmlLayout{eol: "\n", unit: " "} // as Tiled writes it
	if len(root.children) == 0 {
		return l
	}
	first := root.children[0]
	if !bytes.Contains(doc[root.inner:first.start], []byte("\n")) {
		return xmlLayout{}
	}
	if bytes.Contains(doc[root.inner:first.start], []byte("\r\n")) {
		l.eol = "\r\n"
	}
	if unit := strings.TrimPrefix(indentOf(doc, first), indentOf(doc, root)); unit != "" {
		l.unit = unit
	}
	return l
}

// indentOf returns the white space in front of e on its line.
func indentOf(doc []byte, e *element) string {
	line := doc[bytes.LastIndexByte(doc[:e.start], '\n')+1 : e.start]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

// wrap puts the element inside between an open and a close tag, which
// stand at indent.
func (l xmlLayout) wrap(indent, open, inside, closing string) string {
	if l.eol == "" {
		return open + inside + closing
	}
	return open + l.eol + indent + l.unit + inside + l.eol + indent + closing
}

// insert adds text as a child of parent, in front of the child next, or last
// when next is nil.
func (l xmlLayout) insert(doc []byte, parent, next *element, text string) []byte {
	indent := ""
	if l.eol != "" {
		indent = l.eol + indentOf(doc, parent) + l.unit
	}
	if next != nil {
		at := next.start
		return splice(doc, at, at, text+indent)
	}
	if parent.inner == parent.end { // <tile id="1"/>: it gets an end tag
		tag := bytes.TrimRight(bytes.TrimSuffix(doc[parent.start:parent.end], []byte("/>")), " \t\r\n")
		last := ""
		if l.eol != "" {
			last = l.eol + indentOf(doc, parent)
		}
		return splice(doc, parent.start, parent.end, string(tag)+">"+indent+text+last+"</"+parent.name+">")
	}
	at := parent.inner
	if n := len(parent.children); n > 0 {
		at = parent.children[n-1].end
	}
	return splice(doc, at, at, indent+text)
}

// cut removes an element with the white space in front of it.
func cut(doc []byte, e *element) []byte {
	start := e.start
	for start > 0 && strings.IndexByte(" \t\r\n", doc[start-1]) >= 0 {
		start--
	}
	return splice(doc, start, e.end, "")
}

func (xmlFormat) set(doc []byte, id int, p tiled.Property) ([]byte, error) {
	root, err := parseXML(doc)
	if err != nil {
		return nil, err
	}
	l, text := layoutOf(doc, root), propertyXML(p)
	tile := root.tile(id)
	if tile == nil {
		indent := indentOf(doc, root) + l.unit
		list := l.wrap(indent+l.unit, "<properties>", text, "</properties>")
		entry := l.wrap(indent, fmt.Sprintf(`<tile id="%d">`, id), list, "</tile>")
		return l.insert(doc, root, tileAfter(root, id), entry), nil
	}
	list := tile.child("properties")
	if list == nil {
		text = l.wrap(indentOf(doc, tile)+l.unit, "<properties>", text, "</properties>")
		// Tiled writes a tile's properties before its image and shapes.
		if len(tile.children) > 0 {
			return l.insert(doc, tile, tile.children[0], text), nil
		}
		return l.insert(doc, tile, nil, text), nil
	}
	if old := list.property(p.Name); old != nil {
		return splice(doc, old.start, old.end, text), nil
	}
	return l.insert(doc, list, nil, text), nil
}

// tileAfter returns the element a new tile goes in front of: the next tile
// by id, or what Tiled writes after the tiles; nil for the end.
func tileAfter(root *element, id int) *element {
	for _, c := range root.children {
		if n, err := strconv.Atoi(c.attr("id")); c.name == "tile" && err == nil && n > id || c.name == "wangsets" {
			return c
		}
	}
	return nil
}

func (xmlFormat) remove(doc []byte, id int, name string) ([]byte, error) {
	root, err := parseXML(doc)
	if err != nil {
		return nil, err
	}
	tile := root.tile(id)
	list := tile.child("properties")
	switch {
	case len(list.children) > 1:
		return cut(doc, list.property(name)), nil
	case len(tile.children) > 1 || len(tile.attrs) > 1:
		return cut(doc, list), nil
	}
	return cut(doc, tile), nil
}

func (xmlFormat) rename(doc []byte, id int, name, to string) ([]byte, error) {
	root, err := parseXML(doc)
	if err != nil {
		return nil, err
	}
	p := root.tile(id).child("properties").property(name)
	start, end, ok := attrSpan(doc[p.start:p.inner], "name")
	if !ok {
		return nil, fmt.Errorf("property %q: no name attribute", name)
	}
	return splice(doc, p.start+start, p.start+end, quoted(to)), nil
}

// attrSpan finds the value of an attribute, with its quotes, in a well
// formed start tag.
func attrSpan(tag []byte, name string) (start, end int, ok bool) {
	i := bytes.IndexAny(tag, " \t\r\n")
	for i >= 0 && i < len(tag) {
		eq := bytes.IndexByte(tag[i:], '=')
		if eq < 0 {
			break
		}
		key := string(bytes.TrimSpace(tag[i : i+eq]))
		start = i + eq + bytes.IndexAny(tag[i+eq:], `"'`)
		end = start + 1 + bytes.IndexByte(tag[start+1:], tag[start]) + 1
		if key == name {
			return start, end, true
		}
		i = end
	}
	return 0, 0, false
}

// propertyXML is a property as Tiled writes it: without a type for a string.
func propertyXML(p tiled.Property) string {
	var b strings.Builder
	b.WriteString("<property name=" + quoted(p.Name))
	if p.Type != "string" {
		b.WriteString(" type=" + quoted(p.Type))
	}
	if p.PropertyType != "" {
		b.WriteString(" propertytype=" + quoted(p.PropertyType))
	}
	b.WriteString(" value=" + quoted(fmt.Sprint(p.Value)) + "/>")
	return b.String()
}

// quoted is s as an attribute value. A line break becomes a character
// reference, so it survives.
func quoted(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a strings.Builder does not fail
	return `"` + b.String() + `"`
}

func splice(doc []byte, start, end int, text string) []byte {
	out := make([]byte, 0, len(doc)-(end-start)+len(text))
	out = append(out, doc[:start]...)
	out = append(out, text...)
	return append(out, doc[end:]...)
}
