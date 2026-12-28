package worldfile

import (
	"bytes"
	"encoding/json"
)

// UnmarshalJSON decodes the layer. The cells have a reader of their own: a
// big room has tens of thousands, and the JSON decoder takes about a
// microsecond for each in a browser, so a room of 128x128 cells took a whole
// tick.
func (l *RoomLayer) UnmarshalJSON(data []byte) error {
	type plain RoomLayer
	v := struct {
		plain
		Tiles json.RawMessage `json:"tiles"`
	}{plain: plain(*l)}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*l = RoomLayer(v.plain)
	if v.Tiles == nil {
		return nil
	}
	var err error
	l.Tiles, err = readTiles(v.Tiles, l.Width*l.Height)
	return err
}

// readTiles decodes data, a valid JSON value, as a list of cells. n is the
// number of cells to expect, to allocate them once; it may be wrong.
func readTiles(data []byte, n int) ([]Tile, error) {
	data = bytes.TrimSpace(data)
	if data[0] != '[' {
		// null, or the decoder's error for a value that is not a list.
		var tiles []Tile
		err := json.Unmarshal(data, &tiles)
		return tiles, err
	}
	// Every cell takes two bytes at least, which bounds a wrong n.
	tiles := make([]Tile, 0, min(max(n, 0), len(data)/2+1))
	for i := 1; ; {
		switch data[i] {
		case ' ', '\t', '\r', '\n', ',':
			i++
			continue
		case ']':
			return tiles, nil
		}
		end := cellEnd(data, i)
		var t Tile
		if cell := data[i:end]; !t.readID(cell) {
			if err := t.UnmarshalJSON(cell); err != nil {
				return nil, err
			}
		}
		tiles = append(tiles, t)
		i = end
	}
}

// readID reads a cell that is null or a plain tile id, which nearly all are,
// and reports false for any other form.
func (t *Tile) readID(cell []byte) bool {
	if cell[0] == 'n' {
		t.Empty = true
		return true
	}
	if len(cell) > 9 {
		return false // may not fit an int of 32 bits
	}
	id := 0
	for _, c := range cell {
		if c < '0' || c > '9' {
			return false
		}
		id = id*10 + int(c-'0')
	}
	t.ID = id
	return true
}

// cellEnd returns the index after the JSON value that starts at data[i],
// inside a valid list.
func cellEnd(data []byte, i int) int {
	depth, quoted := 0, false
	for ; ; i++ {
		c := data[i]
		if quoted {
			switch c {
			case '\\':
				i++
			case '"':
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
		case ']', '}':
			if depth == 0 {
				return i
			}
			depth--
		case ',', ' ', '\t', '\r', '\n':
			if depth == 0 {
				return i
			}
		}
	}
}
