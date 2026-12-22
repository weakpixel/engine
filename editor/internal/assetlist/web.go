package assetlist

import (
	"io/fs"
)

// Web is the workspace over HTTP as one file system: file contents come
// from Files (an httpfs), folders and what exists from List. It is what a
// tool page reads its assets from; the level editor's page adds the game's
// own files on top of the same two (editor/host).
//
// A name is looked up in the listing for Stat (so asking whether a file
// exists costs a listing of its folder, not a download); ReadFile and Open
// of a file go straight to Files.
type Web struct {
	Files fs.FS
	List  *FS
}

// Open opens a folder from the listing, anything else from Files.
func (w Web) Open(name string) (fs.File, error) {
	if w.List.IsDir(name) {
		return w.List.Open(name)
	}
	return w.Files.Open(name)
}

// ReadFile reads a file from Files: no listing is asked.
func (w Web) ReadFile(name string) ([]byte, error) { return fs.ReadFile(w.Files, name) }

// Stat answers from the listing: a folder, or a file its folder lists. The
// sizes and times are not known (zero).
func (w Web) Stat(name string) (fs.FileInfo, error) { return w.List.Stat(name) }

// ReadDir lists a folder.
func (w Web) ReadDir(name string) ([]fs.DirEntry, error) { return w.List.ReadDir(name) }

// ListTree lists a folder and everything below it at once (see
// [FS.ListTree]).
func (w Web) ListTree(dir string) error { return w.List.ListTree(dir) }

// Invalidate forgets the listing of the changed keys (see [FS.Invalidate]).
func (w Web) Invalidate(keys ...string) { w.List.Invalidate(keys...) }
