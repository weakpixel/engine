package assetlist

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

// server serves the listing endpoint over files and counts requests by
// "dir depth".
type server struct {
	mu    sync.Mutex
	files fstest.MapFS
	reqs  []string
	fail  atomic.Bool
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.reqs = append(s.reqs, r.URL.Query().Get("dir")+" "+r.URL.Query().Get("depth"))
	files := s.files
	s.mu.Unlock()
	if s.fail.Load() {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	Handler(files).ServeHTTP(w, r)
}

func (s *server) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.reqs)
}

func (s *server) set(files fstest.MapFS) {
	s.mu.Lock()
	s.files = files
	s.mu.Unlock()
}

func newFixture(t *testing.T) (*FS, *server) {
	t.Helper()
	f := func() *fstest.MapFile { return &fstest.MapFile{} }
	srv := &server{files: fstest.MapFS{
		"readme.json":      f(),
		"global/ui.png":    f(),
		"global/lib/ai.gs": f(),
		"big/a/one.png":    f(),
		"big/a/b/two.png":  f(),
		"big/c/three.png":  f(),
		"empty/.keep":      f(),
		"big/.assetignore": f(),
	}}
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	l, err := New(hs.URL+"/list", nil)
	if err != nil {
		t.Fatal(err)
	}
	return l, srv
}

func names(entries []fs.DirEntry) []string {
	var out []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() {
			n += "/"
		}
		out = append(out, n)
	}
	return out
}

func TestReadDir(t *testing.T) {
	l, _ := newFixture(t)
	for _, tc := range []struct {
		dir  string
		want []string
	}{
		{".", []string{"big/", "empty/", "global/", "readme.json"}},
		{"global", []string{"lib/", "ui.png"}},
		{"big", []string{".assetignore", "a/", "c/"}},
		{"big/a", []string{"b/", "one.png"}},
		{"big/a/b", []string{"two.png"}},
	} {
		got, err := l.ReadDir(tc.dir)
		if err != nil || !slices.Equal(names(got), tc.want) {
			t.Errorf("ReadDir(%q) = %q, %v; want %q", tc.dir, names(got), err, tc.want)
		}
	}
	for _, bad := range []string{"nope", "global/nope", "readme.json", "big/a/one.png"} {
		if _, err := l.ReadDir(bad); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ReadDir(%q) error = %v, want not exist", bad, err)
		}
	}
	if _, err := l.ReadDir("../x"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("ReadDir(../x) error = %v, want invalid", err)
	}
}

// TestRequests checks that listing folders asks for each folder once, and
// that ListTree first makes walking a tree one request.
func TestRequests(t *testing.T) {
	l, srv := newFixture(t)
	var walked []string
	err := fs.WalkDir(l, "big", func(p string, d fs.DirEntry, err error) error {
		walked = append(walked, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"big", "big/.assetignore", "big/a", "big/a/b", "big/a/b/two.png", "big/a/one.png", "big/c", "big/c/three.png"}; !slices.Equal(walked, want) {
		t.Errorf("walk = %q, want %q", walked, want)
	}
	folders := []string{". 1", "big 1", "big/a 1", "big/a/b 1", "big/c 1"}
	if got := srv.requests(); !slices.Equal(got, folders) {
		t.Errorf("requests = %q, want %q", got, folders)
	}
	if !l.IsDir("big/a/b") || l.IsDir("big/a/one.png") || l.IsDir("global") != true {
		t.Error("IsDir wrong")
	}
	if got := srv.requests(); !slices.Equal(got, folders) {
		t.Errorf("requests after IsDir = %q, want %q: listed folders answer by themselves", got, folders)
	}
}

// TestListTree checks that a tree is fetched with one request, answers for
// everything below it, and is forgotten when something in it changes.
func TestListTree(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want []string
	}{
		{"big", []string{"big all"}},
		{"big/a", []string{"big/a all"}},
		{".", []string{". all"}},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			l, srv := newFixture(t)
			walk := func() {
				t.Helper()
				for range 2 {
					if err := l.ListTree(tc.dir); err != nil {
						t.Fatal(err)
					}
				}
				err := fs.WalkDir(l, tc.dir, func(_ string, _ fs.DirEntry, err error) error { return err })
				if err != nil {
					t.Fatal(err)
				}
				if !l.IsDir("big/a/b") || l.IsDir("big/a/zero") {
					t.Error("IsDir wrong")
				}
			}
			walk()
			got := slices.DeleteFunc(srv.requests(), func(r string) bool { return strings.HasSuffix(r, " 1") })
			if !slices.Equal(got, tc.want) {
				t.Errorf("tree requests = %q, want %q", got, tc.want)
			}
			l.Invalidate("big/a/new.png")
			walk()
			got = slices.DeleteFunc(srv.requests(), func(r string) bool { return strings.HasSuffix(r, " 1") })
			if want := append(tc.want, tc.want...); !slices.Equal(got, want) {
				t.Errorf("tree requests after a change = %q, want %q", got, want)
			}
		})
	}
}

// TestIsDirListsOnlyTheParent checks that asking about a name in a top folder
// that is not listed as a whole lists the name's parent only, once.
func TestIsDirListsOnlyTheParent(t *testing.T) {
	l, srv := newFixture(t)
	for _, name := range []string{"big/a/one.png", "big/a/b", "big/a/two.png", "big/a/one.png"} {
		_ = l.IsDir(name)
	}
	if got, want := srv.requests(), []string{". 1", "big/a 1"}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
	if !l.IsDir("big/a/b") || l.IsDir("big/a/one.png") || l.IsDir("big/nope") || l.IsDir("readme.json") {
		t.Error("IsDir wrong")
	}
}

func TestStat(t *testing.T) {
	l, _ := newFixture(t)
	if st, err := fs.Stat(l, "big/a"); err != nil || !st.IsDir() || st.Name() != "a" {
		t.Errorf("Stat(big/a) = %v, %v", st, err)
	}
	if st, err := fs.Stat(l, "big/a/one.png"); err != nil || st.IsDir() {
		t.Errorf("Stat(file) = %v, %v", st, err)
	}
	if _, err := fs.Stat(l, "big/a/zero.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(missing) = %v", err)
	}
	if _, err := l.Open("big/a/one.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open(file) = %v, want not exist: the listing holds no contents", err)
	}
}

func TestEmptyFolder(t *testing.T) {
	srv := &server{files: fstest.MapFS{"top/empty": {Mode: fs.ModeDir}, "top/x.txt": {}}}
	hs := httptest.NewServer(srv)
	defer hs.Close()
	l, _ := New(hs.URL, nil)
	got, err := l.ReadDir("top/empty")
	if err != nil || len(got) != 0 {
		t.Errorf("ReadDir(empty) = %v, %v", got, err)
	}
}

// TestInvalidate checks that a change forgets only the top folder it is in.
func TestInvalidate(t *testing.T) {
	l, srv := newFixture(t)
	for _, d := range []string{"big", "global"} {
		if _, err := l.ReadDir(d); err != nil {
			t.Fatal(err)
		}
	}
	files := srv.files
	files["big/new/n.png"] = &fstest.MapFile{}
	srv.set(files)
	l.Invalidate("big/new/n.png", "big/new")
	got, _ := l.ReadDir("big")
	if want := []string{".assetignore", "a/", "c/", "new/"}; !slices.Equal(names(got), want) {
		t.Errorf("big after change = %q, want %q", names(got), want)
	}
	if _, err := l.ReadDir("global"); err != nil {
		t.Fatal(err)
	}
	if got, want := srv.requests(), []string{". 1", "big 1", "global 1", "big 1"}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}

	// A new top folder and a file at the root refresh the root.
	files["fresh/f.txt"] = &fstest.MapFile{}
	files["top.txt"] = &fstest.MapFile{}
	srv.set(files)
	l.Invalidate("fresh/f.txt", "top.txt")
	got, _ = l.ReadDir(".")
	if want := []string{"big/", "empty/", "fresh/", "global/", "readme.json", "top.txt"}; !slices.Equal(names(got), want) {
		t.Errorf("root after change = %q, want %q", names(got), want)
	}

	// A removed top folder.
	delete(files, "fresh/f.txt")
	srv.set(files)
	l.Invalidate("fresh")
	if l.IsDir("fresh") {
		t.Error("a removed top folder is still listed")
	}
}

func TestErrors(t *testing.T) {
	l, srv := newFixture(t)
	srv.fail.Store(true)
	if _, err := l.ReadDir("."); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("ReadDir with a failing server: %v, want a 500 error", err)
	}
	// A failure is not remembered.
	srv.fail.Store(false)
	if got, err := l.ReadDir("."); err != nil || len(got) == 0 {
		t.Fatalf("ReadDir after recovery: %v, %v", got, err)
	}
	if _, err := New("/list", nil); err == nil {
		t.Error("a relative endpoint was accepted")
	}
}

func TestConcurrent(t *testing.T) {
	l, srv := newFixture(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%5 == 0 {
				l.Invalidate("big/a/x.png")
			}
			if _, err := l.ReadDir("big/a"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := len(srv.requests()); n > 1+2*5 { // the root, then big and big/a at first and once per invalidation
		t.Errorf("%d requests for 20 concurrent reads", n)
	}
}

// TestHandler checks the endpoint's contract: depth, skipped folders, errors.
func TestHandler(t *testing.T) {
	f := func() *fstest.MapFile { return &fstest.MapFile{} }
	h := Handler(fstest.MapFS{
		"a/one.png":           f(),
		"a/b/two.png":         f(),
		"a/.hidden/x.png":     f(),
		"a/node_modules/y.js": f(),
		"a/.assetignore":      f(),
		"top.txt":             f(),
	})
	get := func(query string) (int, Response) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/list?"+query, nil))
		var out Response
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	for _, tc := range []struct {
		query string
		code  int
		dirs  []string
		files []string
	}{
		{"dir=.", 200, []string{"a"}, []string{"top.txt"}},
		{"", 200, []string{"a"}, []string{"top.txt"}},
		{"dir=a", 200, []string{"a/b"}, []string{"a/.assetignore", "a/one.png"}},
		{"dir=a&depth=all", 200, []string{"a/b"}, []string{"a/.assetignore", "a/b/two.png", "a/one.png"}},
		{"dir=nope", 404, nil, nil},
		{"dir=top.txt", 404, nil, nil},
		{"dir=../x", 400, nil, nil},
		{"dir=a/.hidden", 200, nil, []string{"a/.hidden/x.png"}}, // a skipped folder is skipped below its parent only
	} {
		code, got := get(tc.query)
		if code != tc.code {
			t.Errorf("%q: status %d, want %d", tc.query, code, tc.code)
			continue
		}
		if code == 200 && (!slices.Equal(got.Dirs, tc.dirs) && len(got.Dirs)+len(tc.dirs) > 0 || !slices.Equal(got.Files, tc.files) && len(got.Files)+len(tc.files) > 0) {
			t.Errorf("%q: %v, want dirs %v files %v", tc.query, got, tc.dirs, tc.files)
		}
	}
}
