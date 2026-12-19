package tilemap

import (
	"bytes"
	"sync"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// worldDocCap is how many decoded world documents worldDocs keeps. A game
// moves inside one world at a time; two cover a move into the next world
// while rooms of the old one may still load.
const worldDocCap = 2

// worldDocs keeps the last decoded world documents, so that loading a room
// decodes only that room instead of the whole document again (the top level
// and every room's header, which grows with the world). The asset server
// still reads the file for every room key; an entry is used only when the
// bytes read are exactly the bytes it was decoded from, so a changed file
// (hot reload) is decoded again.
//
// Decode runs on several worker goroutines, so access is locked. A cached
// *worldfile.File is shared by the rooms decoded from it and is never
// modified: File.Room decodes into a new Room.
//
// It holds up to worldDocCap documents, each its bytes plus their decoded
// form, after their worlds are unloaded too; that bounded memory is the
// price of not tracking which world is still in use.
type worldDocs struct {
	mu      sync.Mutex
	entries []worldDoc // most recent first
}

type worldDoc struct {
	path string
	data []byte
	file *worldfile.File
}

// decode returns the decoded world document at path with contents data,
// from the cache when it holds exactly these bytes. A document that fails
// to decode is not kept.
func (c *worldDocs) decode(path string, data []byte) (*worldfile.File, error) {
	if f := c.lookup(path, data); f != nil {
		return f, nil
	}
	f, err := worldfile.Decode(data)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = c.without(path)
	c.entries = append([]worldDoc{{path: path, data: data, file: f}}, c.entries...)
	if len(c.entries) > worldDocCap {
		c.entries = c.entries[:worldDocCap]
	}
	return f, nil
}

func (c *worldDocs) lookup(path string, data []byte) *worldfile.File {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.path == path && bytes.Equal(e.data, data) {
			// Move to the front, so the world in use is the last to go.
			copy(c.entries[1:i+1], c.entries[:i])
			c.entries[0] = e
			return e.file
		}
	}
	return nil
}

// without returns the entries without the one for path. The caller holds mu.
func (c *worldDocs) without(path string) []worldDoc {
	out := c.entries[:0]
	for _, e := range c.entries {
		if e.path != path {
			out = append(out, e)
		}
	}
	return out
}
