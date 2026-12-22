package host

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// dirLister lists the workspace's folders: HTTP cannot, so the host serves
// a listing (the page's assetList, see editor/internal/assetlist). IsDir
// may be asked of any name, a file's included.
type dirLister interface {
	IsDir(name string) bool
	ReadDir(name string) ([]fs.DirEntry, error)
	// ListTree lists dir and everything below it at once, before a walk.
	ListTree(dir string) error
	// Invalidate forgets what is known about the changed keys.
	Invalidate(keys ...string)
}

// layeredFS reads files from web (the workspace over HTTP) and falls back to
// own, the game's own files (nil for none), for files web does not have (a
// font that exists only in memory). Folders are those of list (the
// workspace) and of own, merged: HTTP cannot list them, and the asset
// library lists the page's file system when it has no catalog.
type layeredFS struct {
	web  fs.FS
	own  fs.FS
	list dirLister
}

// newLayeredFS lays the workspace web, whose folders list lists, over own.
func newLayeredFS(web, own fs.FS, list dirLister) layeredFS {
	return layeredFS{web: web, own: own, list: list}
}

// Invalidate forgets the listing of the changed keys (see
// assetlist.FS.Invalidate): created and removed files show on the next
// listing.
func (l layeredFS) Invalidate(keys ...string) { l.list.Invalidate(keys...) }

// ListTree lists a folder of the workspace and everything below it in one
// request, for a caller that is about to walk it (see
// assetlist.FS.ListTree).
func (l layeredFS) ListTree(dir string) error { return l.list.ListTree(dir) }

// ownDir reports whether the game's own files have a folder name.
func (l layeredFS) ownDir(name string) bool {
	if l.own == nil {
		return false
	}
	st, err := fs.Stat(l.own, name)
	return err == nil && st.IsDir()
}

// isDir reports whether name is a folder of the workspace or of the game's
// files. A webview's resource server answers a directory URL with 401 (a
// plain server with 404), not a listing, so only the listings can tell.
func (l layeredFS) isDir(name string) bool { return l.list.IsDir(name) || l.ownDir(name) }

// Stat is needed explicitly: fs.WalkDir stats its root, and HTTP cannot
// answer for a directory.
func (l layeredFS) Stat(name string) (fs.FileInfo, error) {
	if l.isDir(name) {
		return dirInfo{name: path.Base(name)}, nil
	}
	st, err := fs.Stat(l.web, name)
	if errors.Is(err, fs.ErrNotExist) && l.own != nil {
		return fs.Stat(l.own, name)
	}
	return st, err
}

func (l layeredFS) Open(name string) (fs.File, error) {
	if l.isDir(name) {
		entries, err := l.ReadDir(name)
		if err != nil {
			return nil, err
		}
		return &dirFile{name: name, entries: entries}, nil
	}
	f, err := l.web.Open(name)
	if errors.Is(err, fs.ErrNotExist) && l.own != nil {
		return l.own.Open(name)
	}
	return f, err
}

func (l layeredFS) ReadFile(name string) ([]byte, error) {
	data, err := fs.ReadFile(l.web, name)
	if errors.Is(err, fs.ErrNotExist) && l.own != nil {
		return fs.ReadFile(l.own, name)
	}
	return data, err
}

// ReadDir lists the folder of the workspace and of the game's files, merged
// and sorted.
func (l layeredFS) ReadDir(name string) ([]fs.DirEntry, error) {
	var out []fs.DirEntry
	found := false
	if entries, err := l.list.ReadDir(name); err == nil {
		out, found = entries, true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if l.ownDir(name) {
		entries, err := fs.ReadDir(l.own, name)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !slices.ContainsFunc(out, func(o fs.DirEntry) bool { return o.Name() == e.Name() }) {
				out = append(out, e)
			}
		}
		found = true
	}
	if !found {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

// dirInfo is the info of a folder.
type dirInfo struct{ name string }

func (d dirInfo) Name() string       { return d.name }
func (d dirInfo) Size() int64        { return 0 }
func (d dirInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (d dirInfo) ModTime() time.Time { return time.Time{} }
func (d dirInfo) IsDir() bool        { return true }
func (d dirInfo) Sys() any           { return nil }

// dirFile is an open folder with its entries listed.
type dirFile struct {
	name    string
	entries []fs.DirEntry
	read    int
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return dirInfo{name: path.Base(d.name)}, nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: errors.New("is a directory")}
}
func (d *dirFile) Close() error { return nil }

// ReadDir implements fs.ReadDirFile.
func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := d.entries[min(d.read, len(d.entries)):]
	if n <= 0 {
		d.read = len(d.entries)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	rest = rest[:min(n, len(rest))]
	d.read += len(rest)
	return rest, nil
}
