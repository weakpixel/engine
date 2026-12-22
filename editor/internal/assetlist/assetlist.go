// Package assetlist lists the folders of a workspace over HTTP, for the
// editor pages: HTTP cannot list directories, so the host serves a
// listing endpoint (the page's assetList, doc/design/tool-shell.md) and
// this package reads it.
//
// It lists folders and says whether a name is a folder; it does not read
// files (the page's httpfs does). A page with a library of fifty thousand
// files then asks only for the folders it looks into: each is one request,
// kept until it changes. A walk of a whole tree asks for the tree first
// ([FS.ListTree]), which is one request too. Asking whether a name is a
// folder (which a file system layered over HTTP does for every file it opens)
// lists only the name's parent.
package assetlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Response is the body of the listing endpoint: the keys (root-relative,
// slash-separated) of the folders and files it lists, sorted. The host
// package of the endpoint and this client agree on it.
type Response struct {
	Dirs  []string `json:"dirs"`
	Files []string `json:"files"`
}

// FS is a read-only view of the folders of a workspace, filled from the
// listing endpoint on demand and kept until [FS.Invalidate]. It is safe for
// concurrent use. It is an fs.FS whose files do not exist: Open succeeds
// for folders only, so that fs.WalkDir and fs.ReadDir work on it.
type FS struct {
	base   *url.URL
	client *http.Client

	mu      sync.Mutex
	shallow map[string]*listing // a folder's direct children, by folder ("." for the root)
	trees   map[string]*listing // a folder and everything below it, by folder (ListTree)
}

// listing is one fetched answer: the folders it covers, by key.
type listing struct {
	once    sync.Once
	folders map[string]*folder
	err     error
	ready   atomic.Bool // folders is set: it may be read without waiting for once
}

// folder holds the names of a folder's children, sorted.
type folder struct{ dirs, files []string }

// New returns a listing of the endpoint at endpoint (an absolute URL).
// client may be nil for http.DefaultClient.
func New(endpoint string, client *http.Client) (*FS, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("assetlist: %q is not an absolute URL", endpoint)
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &FS{base: u, client: client, shallow: map[string]*listing{}, trees: map[string]*listing{}}, nil
}

// fetch asks the endpoint for the folder dir ("." for the root), its direct
// children or everything below it.
func (f *FS) fetch(dir string, all bool) (*Response, error) {
	u := *f.base
	q := u.Query()
	q.Set("dir", dir)
	if all {
		q.Set("depth", "all")
	} else {
		q.Set("depth", "1")
	}
	u.RawQuery = q.Encode()
	client := f.client
	if client.Timeout == 0 {
		c := *client
		c.Timeout = 30 * time.Second
		client = &c
	}
	resp, err := client.Get(u.String())
	if err != nil {
		return nil, fmt.Errorf("assetlist: list %s: %w", dir, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrNotExist}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, fmt.Errorf("assetlist: list %s: %s", dir, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("assetlist: list %s: %w", dir, err)
	}
	var out Response
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("assetlist: list %s: %w", dir, err)
	}
	return &out, nil
}

// shallowListing returns the direct children of the folder dir ("." for the
// root), fetching them once.
func (f *FS) shallowListing(dir string) (*listing, error) {
	f.mu.Lock()
	l := f.shallow[dir]
	if l == nil {
		l = &listing{}
		f.shallow[dir] = l
	}
	f.mu.Unlock()
	l.once.Do(func() {
		var r *Response
		if r, l.err = f.fetch(dir, false); l.err == nil {
			l.folders = map[string]*folder{dir: buildFolder(dir, r)}
			l.ready.Store(true)
		}
	})
	if l.err != nil {
		f.forget(func() {
			if f.shallow[dir] == l {
				delete(f.shallow, dir)
			}
		})
		return nil, l.err
	}
	return l, nil
}

// rootListing returns the root's direct children.
func (f *FS) rootListing() (*listing, error) { return f.shallowListing(".") }

// ListTree fetches the folder dir ("." for the root) and everything below it
// in one request, for a caller that is about to walk it: until something in
// it changes, listing a folder of the tree asks nothing more. It fails with
// fs.ErrNotExist for a name that is no folder.
func (f *FS) ListTree(dir string) error {
	if !fs.ValidPath(dir) {
		return &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrInvalid}
	}
	if f.coveringTree(dir) != nil {
		return nil
	}
	f.mu.Lock()
	l := f.trees[dir]
	if l == nil {
		l = &listing{}
		f.trees[dir] = l
	}
	f.mu.Unlock()
	l.once.Do(func() {
		var r *Response
		if r, l.err = f.fetch(dir, true); l.err == nil {
			l.folders = buildTree(dir, r)
			l.ready.Store(true)
		}
	})
	if l.err != nil {
		f.forget(func() {
			if f.trees[dir] == l {
				delete(f.trees, dir)
			}
		})
	}
	return l.err
}

// coveringTree returns a fetched tree that name is in, or nil.
func (f *FS) coveringTree(name string) *listing {
	f.mu.Lock()
	defer f.mu.Unlock()
	for dir := name; ; dir = path.Dir(dir) {
		if l := f.trees[dir]; l != nil && l.ready.Load() {
			return l
		}
		if dir == "." {
			return nil
		}
	}
}

// forget runs fn under the lock: a failed fetch is not remembered, so the
// next call asks again.
func (f *FS) forget(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// buildFolder makes the folder dir of a depth-1 answer.
func buildFolder(dir string, r *Response) *folder {
	fd := &folder{}
	for _, d := range r.Dirs {
		fd.dirs = append(fd.dirs, path.Base(d))
	}
	for _, name := range r.Files {
		fd.files = append(fd.files, path.Base(name))
	}
	slices.Sort(fd.dirs)
	slices.Sort(fd.files)
	return fd
}

// buildTree makes the folders of a depth=all answer for the folder top.
func buildTree(top string, r *Response) map[string]*folder {
	m := map[string]*folder{top: {}}
	get := func(key string) *folder {
		fd := m[key]
		if fd == nil {
			fd = &folder{}
			m[key] = fd
		}
		return fd
	}
	for _, d := range r.Dirs {
		get(d)
		parent := get(path.Dir(d))
		parent.dirs = append(parent.dirs, path.Base(d))
	}
	for _, name := range r.Files {
		fd := get(path.Dir(name))
		fd.files = append(fd.files, path.Base(name))
	}
	for _, fd := range m {
		slices.Sort(fd.dirs)
		slices.Sort(fd.files)
	}
	return m
}

// lookup returns the folder name, or fs.ErrNotExist. It asks only for
// folders that its parent lists, so a missing folder costs no request of its
// own.
func (f *FS) lookup(op, name string) (*folder, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	if tree := f.coveringTree(name); tree != nil {
		if fd := tree.folders[name]; fd != nil {
			return fd, nil
		}
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	if name != "." {
		parent, err := f.lookup(op, path.Dir(name))
		if err != nil {
			return nil, err
		}
		if !slices.Contains(parent.dirs, path.Base(name)) {
			return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
		}
	}
	l, err := f.shallowListing(name)
	if err != nil {
		return nil, err
	}
	return l.folders[name], nil
}

// IsDir reports whether name is a listed folder. It lists as little as it
// can: the root, and the parent of name unless a fetched tree covers name.
// A failed request counts as no.
func (f *FS) IsDir(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	if name == "." {
		return true
	}
	if tree := f.coveringTree(name); tree != nil {
		return tree.folders[name] != nil
	}
	root, err := f.rootListing()
	if err != nil {
		return false
	}
	top, _, nested := strings.Cut(name, "/")
	if !slices.Contains(root.folders["."].dirs, top) {
		return false
	}
	if !nested {
		return true
	}
	parent, err := f.shallowListing(path.Dir(name))
	if err != nil {
		return false
	}
	return slices.Contains(parent.folders[path.Dir(name)].dirs, path.Base(name))
}

// ReadDir implements fs.ReadDirFS: the folders then the files of a folder
// ("." for the root), sorted by name. It asks the endpoint the first time a
// folder is looked into (see the package comment). The entries carry names
// and kinds only.
func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	fd, err := f.lookup("readdir", name)
	if err != nil {
		return nil, err
	}
	out := make([]fs.DirEntry, 0, len(fd.dirs)+len(fd.files))
	for _, d := range fd.dirs {
		out = append(out, entry{name: d, dir: true})
	}
	for _, n := range fd.files {
		out = append(out, entry{name: n})
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

// Stat implements fs.StatFS for folders and for files the listing has.
func (f *FS) Stat(name string) (fs.FileInfo, error) {
	if f.IsDir(name) {
		return entry{name: path.Base(name), dir: true}, nil
	}
	if name != "." && fs.ValidPath(name) {
		parent := path.Dir(name)
		if f.IsDir(parent) {
			if fd, err := f.lookup("stat", parent); err == nil && slices.Contains(fd.files, path.Base(name)) {
				return entry{name: path.Base(name)}, nil
			}
		}
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

// Open implements fs.FS for folders, which fs.WalkDir needs. It fails with
// fs.ErrNotExist for everything else: the listing holds no file contents.
func (f *FS) Open(name string) (fs.File, error) {
	if !f.IsDir(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &dirFile{fs: f, name: name}, nil
}

// Invalidate forgets what the listing knows about the keys that changed
// (created, removed or renamed files and folders, or a folder whose content
// changed): the next look into their top folders asks the endpoint again. A
// tree of the whole root is forgotten by any change.
// A change at the root, or a new top folder, also forgets the root's
// listing.
func (f *FS) Invalidate(keys ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range keys {
		k = path.Clean(strings.TrimPrefix(k, "/"))
		if k == "." {
			f.shallow, f.trees = map[string]*listing{}, map[string]*listing{}
			continue
		}
		top, _, nested := strings.Cut(k, "/")
		inTop := func(dir string, _ *listing) bool { return dir == top || strings.HasPrefix(dir, top+"/") }
		maps.DeleteFunc(f.shallow, inTop)
		maps.DeleteFunc(f.trees, inTop)
		delete(f.trees, ".")
		// A file at the root, or a top folder created or removed: the root
		// changed. A change inside a top folder the root does not list yet
		// (a fetch still in flight may predate it) is a new top folder.
		root := f.shallow["."]
		if !nested {
			delete(f.shallow, ".")
		} else if root != nil && (!root.ready.Load() || !slices.Contains(root.folders["."].dirs, top)) {
			delete(f.shallow, ".")
		}
	}
}

// entry is a name and a kind: fs.DirEntry and fs.FileInfo.
type entry struct {
	name string
	dir  bool
}

func (e entry) Name() string { return e.name }
func (e entry) IsDir() bool  { return e.dir }
func (e entry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}
func (e entry) Info() (fs.FileInfo, error) { return e, nil }
func (e entry) Size() int64                { return 0 }
func (e entry) Mode() fs.FileMode {
	if e.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (e entry) ModTime() time.Time { return time.Time{} }
func (e entry) Sys() any           { return nil }

// dirFile is an open folder.
type dirFile struct {
	fs     *FS
	name   string
	read   int
	closed bool
}

func (d *dirFile) Stat() (fs.FileInfo, error) {
	return entry{name: path.Base(d.name), dir: true}, nil
}
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: errors.New("is a directory")}
}
func (d *dirFile) Close() error { d.closed = true; return nil }

// ReadDir implements fs.ReadDirFile.
func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	all, err := d.fs.ReadDir(d.name)
	if err != nil {
		return nil, err
	}
	rest := all[min(d.read, len(all)):]
	if n <= 0 {
		d.read = len(all)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	rest = rest[:min(n, len(rest))]
	d.read += len(rest)
	return rest, nil
}
