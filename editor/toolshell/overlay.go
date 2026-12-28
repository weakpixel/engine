package toolshell

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"sync"
	"time"

	"github.com/weakpixel/engine/runtime/asset/library"
)

// OverlayFS is an asset filesystem that serves a few in-memory files over a
// base filesystem. Tools use it for assets that are code, not files, such as
// the particle editor's built-in sprites: the engine loads them like any
// other asset. Hand the same OverlayFS to [Config.FS] and to the engine's
// game.Config.FS, and to [Config.Overlay] so tools can reach it. It is safe
// for concurrent use: the asset workers read while the tool sets.
type OverlayFS struct {
	base  fs.FS
	mu    sync.RWMutex
	files map[string][]byte
}

// NewOverlayFS returns an overlay over base, which may be nil.
func NewOverlayFS(base fs.FS) *OverlayFS {
	return &OverlayFS{base: base, files: map[string][]byte{}}
}

// Set serves data under the slash-separated asset key name.
func (o *OverlayFS) Set(name string, data []byte) {
	o.mu.Lock()
	o.files[name] = data
	o.mu.Unlock()
}

// Remove stops serving the file name from memory: the base's is found again.
func (o *OverlayFS) Remove(name string) {
	o.mu.Lock()
	delete(o.files, name)
	o.mu.Unlock()
}

// Open implements [fs.FS]: an overlay file, else the base's.
func (o *OverlayFS) Open(name string) (fs.File, error) {
	o.mu.RLock()
	data, ok := o.files[name]
	o.mu.RUnlock()
	if ok {
		return &memFile{Reader: bytes.NewReader(data), name: path.Base(name), size: int64(len(data))}, nil
	}
	if o.base == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return o.base.Open(name)
}

// Stat implements [fs.StatFS]: an overlay file, else the base's, answered
// by the base's own Stat when it has one (a page's file system answers from
// its listing, without downloading the file).
func (o *OverlayFS) Stat(name string) (fs.FileInfo, error) {
	o.mu.RLock()
	data, ok := o.files[name]
	o.mu.RUnlock()
	if ok {
		return &memFile{name: path.Base(name), size: int64(len(data))}, nil
	}
	if o.base == nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return fs.Stat(o.base, name)
}

// ListTree tells the base that dir and everything below it is about to be
// walked, when it can list a tree at once (a page's file system can).
func (o *OverlayFS) ListTree(dir string) error { return library.ListTree(o.base, dir) }

// Invalidate passes the changed keys on to the base when it keeps a listing
// of them (a page's file system does): files that appeared or went away
// then show in the next listing.
func (o *OverlayFS) Invalidate(keys ...string) {
	if inv, ok := o.base.(interface{ Invalidate(...string) }); ok {
		inv.Invalidate(keys...)
	}
}

// memFile is an open overlay file.
type memFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f *memFile) Close() error               { return nil }

// fs.FileInfo of a memFile.
func (f *memFile) Name() string       { return f.name }
func (f *memFile) Size() int64        { return f.size }
func (f *memFile) Mode() fs.FileMode  { return 0o444 }
func (f *memFile) ModTime() time.Time { return time.Time{} }
func (f *memFile) IsDir() bool        { return false }
func (f *memFile) Sys() any           { return nil }

var _ io.Reader = (*memFile)(nil)
