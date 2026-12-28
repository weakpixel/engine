package game

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sync"
	"time"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/formats/worldfile"
)

// This file lets a tool hand the engine the text of a world document
// instead of the file on disk: an editor shows the text it holds, which is
// ahead of the saved file (unsaved edits, undo). The text replaces the file
// in the asset server's file system, so the World asset, every room map
// ("<world>#<room>") and LoadRoom read it, and a new text reloads them like
// a changed file (hot reload).

// SetWorldData makes the engine read the world document worldKey
// ("forest.world.json") from data instead of Config.FS, until it is called
// again; nil data goes back to the file. data is copied. A loaded World and
// the loaded maps of its rooms reload from the new text at the next
// [Engine.Update], exactly as when the file changes on disk: a Ready asset
// keeps its old value until the new one is decoded, and on a decoding error
// the old value stays and the error goes to Config.OnAssetError. Setting
// the same text again reloads nothing.
//
// Only the asset server sees the text: game code that reads Config.FS
// directly still reads the file. It panics with "game: SetWorldData" for a
// key without the .world.json suffix and when Config.FS is nil.
func (e *Engine) SetWorldData(worldKey string, data []byte) {
	if !fileformat.HasSuffix(worldKey, worldfile.Suffix) {
		panicf(fmt.Sprintf("SetWorldData %q: want a %s world", worldKey, worldfile.Suffix))
	}
	if e.data == nil {
		panicf(fmt.Sprintf("SetWorldData %q: Config.FS is nil", worldKey))
	}
	if e.data.set(worldKey, data) {
		e.assets.Changed(worldKey)
	}
}

// LoadRoomData is [Engine.LoadRoom] on the text data of the world document
// worldKey, for a tool that holds the text: it calls [Engine.SetWorldData]
// and loads the room. The room is decoded from the world text that is set
// when it spawns (a later SetWorldData before then wins), and it waits for
// its map to be reloaded from that text, so its map and its objects never
// come from two versions of the document. opts.NoObjects spawns the
// room's map without its objects (and loads none of its prefabs), for an
// editor that spawns the objects itself. Errors are those of LoadRoom.
func (e *Engine) LoadRoomData(worldKey, roomID string, data []byte, opts tilemap.SpawnOptions) (*Room, error) {
	if e.cfg.FS == nil {
		return nil, fmt.Errorf("game: LoadRoom %q: Config.FS is nil", worldKey)
	}
	if !fileformat.HasSuffix(worldKey, worldfile.Suffix) {
		return nil, fmt.Errorf("game: LoadRoom %q: want a %s world", worldKey, worldfile.Suffix)
	}
	e.SetWorldData(worldKey, data)
	r, err := e.LoadRoom(worldKey, roomID, opts)
	if err != nil {
		return nil, err
	}
	r.world.data = true
	return r, nil
}

// ReplaceRoomData is [Engine.LoadRoomData] for a room that takes the place
// of old, a room loaded before, for a tool that changed something a spawned
// room does not follow (its layers, say): old keeps showing until the new
// room settles, and is unloaded in the tick the new one spawns, before
// anything draws, so no frame shows neither or both. A new room that fails
// unloads old too, and so does unloading the new room before it spawned. An
// old that has not spawned itself is unloaded at once. After a nil error old
// must not be used anymore (see [Engine.UnloadRoom]); on an error it is
// unchanged. A nil old makes it LoadRoomData.
func (e *Engine) ReplaceRoomData(old *Room, worldKey, roomID string, data []byte, opts tilemap.SpawnOptions) (*Room, error) {
	r, err := e.LoadRoomData(worldKey, roomID, data, opts)
	if err != nil || old == nil {
		return r, err
	}
	if !old.spawned {
		// Nothing of old shows, but the room it was to replace does.
		r.replaces, old.replaces = old.replaces, nil
		e.UnloadRoom(old)
		return r, nil
	}
	r.replaces = old
	return r, nil
}

// worldText returns the text set with SetWorldData for key, or nil.
func (e *Engine) worldText(key string) []byte {
	if e.data == nil {
		return nil
	}
	return e.data.get(key)
}

// dataFS is the asset server's file system: Config.FS with the texts set
// by SetWorldData in front. Asset workers read it concurrently.
type dataFS struct {
	base fs.FS
	mu   sync.RWMutex
	// files holds the texts by key; each set gets a new modification time,
	// so a server that polls stamps sees the change too.
	files map[string]dataFile
	clock int64
}

type dataFile struct {
	data []byte
	mod  time.Time
}

// set replaces the text of key (nil removes it) and reports whether what
// key reads changed.
func (d *dataFS) set(key string, data []byte) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	old, had := d.files[key]
	if data == nil {
		delete(d.files, key)
		return had
	}
	if had && bytes.Equal(old.data, data) {
		return false
	}
	if d.files == nil {
		d.files = map[string]dataFile{}
	}
	d.clock++
	d.files[key] = dataFile{data: bytes.Clone(data), mod: time.Unix(0, d.clock)}
	return true
}

func (d *dataFS) get(key string) []byte {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.files[key].data
}

func (d *dataFS) lookup(name string) (dataFile, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	f, ok := d.files[name]
	return f, ok
}

// Open implements fs.FS.
func (d *dataFS) Open(name string) (fs.File, error) {
	if f, ok := d.lookup(name); ok {
		return &memFile{info: memInfo{name: path.Base(name), size: int64(len(f.data)), mod: f.mod}, r: bytes.NewReader(f.data)}, nil
	}
	return d.base.Open(name)
}

// Stat implements fs.StatFS.
func (d *dataFS) Stat(name string) (fs.FileInfo, error) {
	if f, ok := d.lookup(name); ok {
		return memInfo{name: path.Base(name), size: int64(len(f.data)), mod: f.mod}, nil
	}
	return fs.Stat(d.base, name)
}

// ReadFile implements fs.ReadFileFS.
func (d *dataFS) ReadFile(name string) ([]byte, error) {
	if f, ok := d.lookup(name); ok {
		return bytes.Clone(f.data), nil
	}
	return fs.ReadFile(d.base, name)
}

// ReadDir implements fs.ReadDirFS; a text never adds a directory entry.
func (d *dataFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(d.base, name) }

type memFile struct {
	info memInfo
	r    *bytes.Reader
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *memFile) Close() error               { return nil }

var _ io.Reader = (*memFile)(nil)

type memInfo struct {
	name string
	size int64
	mod  time.Time
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return i.size }
func (i memInfo) Mode() fs.FileMode  { return 0o444 }
func (i memInfo) ModTime() time.Time { return i.mod }
func (i memInfo) IsDir() bool        { return false }
func (i memInfo) Sys() any           { return nil }
