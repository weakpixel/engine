// Package assetlist lists the folders of a workspace over HTTP, for the
// editor pages: HTTP cannot list directories, so the host serves a
// listing endpoint (the page's assetList, doc/design/tool-shell.md) and
// this package reads it.
//
// It lists folders and says whether a name is a folder; it does not read
// files (the page's httpfs does). A page with a library of fifty thousand
// files then asks for what it walks: the root first, and a top folder as a
// whole the first time something is listed inside it, which is one request
// for a walk of a package. Asking whether a name is a folder (which a file
// system layered over HTTP does for every file it opens) lists only the
// name's parent, so opening one file of a large folder never lists the whole
// folder.
package assetlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	tops    map[string]*listing // a top folder and everything below it, by name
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
	return &FS{base: u, client: client, shallow: map[string]*listing{}, tops: map[string]*listing{}}, nil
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

// topListing returns everything below the top folder, fetching it once.
func (f *FS) topListing(top string) (*listing, error) {
	f.mu.Lock()
	l := f.tops[top]
	if l == nil {
		l = &listing{}
		f.tops[top] = l
	}
	f.mu.Unlock()
	l.once.Do(func() {
		var r *Response
		if r, l.err = f.fetch(top, true); l.err == nil {
			l.folders = buildTree(top, r)
			l.ready.Store(true)
		}
	})
	if l.err != nil {
		f.forget(func() {
			if f.tops[top] == l {
				delete(f.tops, top)
			}
		})
		return nil, l.err
	}
	return l, nil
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

// buildTree makes the folders of a depth=all answer for the top folder.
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
		if parent := path.Dir(d); parent != "." {
			fd := get(parent)
			fd.dirs = append(fd.dirs, path.Base(d))
		}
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

// lookup returns the folder name, or fs.ErrNotExist.
func (f *FS) lookup(op, name string) (*folder, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	root, err := f.rootListing()
	if err != nil {
		return nil, err
	}
	if name == "." {
		return root.folders["."], nil
	}
	top, _, _ := strings.Cut(name, "/")
	if !slices.Contains(root.folders["."].dirs, top) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	tl, err := f.topListing(top)
	if err != nil {
		return nil, err
	}
	fd := tl.folders[name]
	if fd == nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return fd, nil
}

// IsDir reports whether name is a listed folder. It lists as little as it
// can: the root, and the parent of name unless the name's top folder is
// listed as a whole already. A failed request counts as no.
func (f *FS) IsDir(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	if name == "." {
		return true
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
	f.mu.Lock()
	tl := f.tops[top]
	f.mu.Unlock()
	if tl != nil && tl.ready.Load() {
		return tl.folders[name] != nil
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
			if l, err := f.shallowListing(parent); err == nil && slices.Contains(l.folders[parent].files, path.Base(name)) {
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
// changed): the next look into their top folders asks the endpoint again.
// A change at the root, or a new top folder, also forgets the root's
// listing.
func (f *FS) Invalidate(keys ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range keys {
		k = path.Clean(strings.TrimPrefix(k, "/"))
		if k == "." {
			f.shallow, f.tops = map[string]*listing{}, map[string]*listing{}
			continue
		}
		top, _, nested := strings.Cut(k, "/")
		delete(f.tops, top)
		for dir := range f.shallow {
			if dir == top || strings.HasPrefix(dir, top+"/") {
				delete(f.shallow, dir)
			}
		}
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
