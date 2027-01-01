// Package worlddocs shares decoded world documents and rooms inside the
// engine. One edit of a world in the level editor is read by the editor, the
// world and map loaders and the game, and decoding a big room takes longer
// than everything else the edit does, so all of them read through here and the
// text is decoded once.
//
// What it returns is shared between goroutines: callers never modify it. A
// caller that needs its own copy uses [worldfile.Decode] and
// [worldfile.File.Room].
package worlddocs

import (
	"bytes"
	"sync"
	"weak"

	"github.com/weakpixel/engine/formats/worldfile"
)

// fileCap is how many decoded documents are kept, so that loading the next
// room of a world does not decode the document again. A game moves inside one
// world at a time; two cover a move into the next world while rooms of the old
// one may still load, and the old and the new text of an edit.
const fileCap = 2

var shared cache

// Decode is [worldfile.Decode] with a shared result: a text decoded a short
// time ago returns the same File. It keeps a copy of data, so the caller may
// reuse the slice. A document that does not decode is not kept. It is safe for
// concurrent use; callers with the same text wait for one decode.
func Decode(data []byte) (*worldfile.File, error) { return shared.decode(data) }

// Room is [worldfile.File.Room] with a shared result: as long as anyone still
// uses the Room that an earlier call returned for f and id, it returns that
// one. It keeps no room alive itself, because a decoded room is many times
// bigger than its text and a game walks through many. An error is not kept. It
// is safe for concurrent use; callers for the same room wait for one decode.
func Room(f *worldfile.File, id string) (*worldfile.Room, error) { return shared.room(f, id) }

// DecodeRoom is [Decode] and then [Room].
func DecodeRoom(data []byte, id string) (*worldfile.File, *worldfile.Room, error) {
	f, err := Decode(data)
	if err != nil {
		return nil, nil, err
	}
	r, err := Room(f, id)
	if err != nil {
		return nil, nil, err
	}
	return f, r, nil
}

type cache struct {
	mu    sync.Mutex
	files []*fileEntry // most recent first
	rooms map[roomKey]*roomEntry
}

// fileEntry is one text and its decoded form. once makes callers that come
// during the decode wait for it, without holding up the ones for other texts.
type fileEntry struct {
	data []byte
	once sync.Once
	file *worldfile.File
	err  error
}

// roomKey names a room of one File. The weak pointer keeps the File
// collectable and never equals the one of a later File at the same address.
type roomKey struct {
	file weak.Pointer[worldfile.File]
	id   string
}

type roomEntry struct {
	mu   sync.Mutex // held during the decode, so a second caller waits
	room weak.Pointer[worldfile.Room]
}

func (c *cache) decode(data []byte) (*worldfile.File, error) {
	e := c.fileEntry(data)
	e.once.Do(func() { e.file, e.err = worldfile.Decode(e.data) })
	if e.err != nil {
		c.drop(e)
	}
	return e.file, e.err
}

// fileEntry returns the entry of data, a new one if there is none, and makes
// it the most recent.
func (c *cache) fileEntry(data []byte) *fileEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.files {
		if bytes.Equal(e.data, data) {
			copy(c.files[1:i+1], c.files[:i])
			c.files[0] = e
			return e
		}
	}
	e := &fileEntry{data: bytes.Clone(data)}
	c.files = append([]*fileEntry{e}, c.files[:min(len(c.files), fileCap-1)]...)
	return e
}

func (c *cache) drop(e *fileEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := make([]*fileEntry, 0, fileCap)
	for _, o := range c.files {
		if o != e {
			kept = append(kept, o)
		}
	}
	c.files = kept
}

func (c *cache) room(f *worldfile.File, id string) (*worldfile.Room, error) {
	if id == "" {
		id = f.DefaultRoom
	}
	if _, ok := f.RoomRef(id); !ok {
		return f.Room(id) // the error for an unknown room; no entry for it
	}
	e := c.roomEntry(roomKey{weak.Make(f), id})
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.room.Value(); r != nil {
		return r, nil
	}
	r, err := f.Room(id)
	if err != nil {
		return nil, err
	}
	e.room = weak.Make(r)
	return r, nil
}

func (c *cache) roomEntry(k roomKey) *roomEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.rooms[k]; e != nil {
		return e
	}
	// A new entry is rare (a room load or an edit), so it is the time to
	// forget the entries of Files that are gone.
	for old := range c.rooms {
		if old.file.Value() == nil {
			delete(c.rooms, old)
		}
	}
	if c.rooms == nil {
		c.rooms = map[roomKey]*roomEntry{}
	}
	e := &roomEntry{}
	c.rooms[k] = e
	return e
}
