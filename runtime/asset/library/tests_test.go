package library

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// testsFixture is a game with tests, and ignore lines that try to get them in.
func testsFixture() fstest.MapFS {
	return fstest.MapFS{
		".assetignore":                  {Data: []byte("!tests/\n!*_test.gs\n")},
		"global/lib/combat/combat.gs":   {Data: []byte("package combat\n")},
		"global/lib/combat/hit_test.gs": {Data: []byte("package combat\n")},
		"global/tests/plain.txt":        {Data: []byte("only the top folder is special")},
		"tests/a_test.gs":               {Data: []byte("package tests\n")},
		"tests/room.world.json":         {Data: []byte("{}")},
		"tests/lib/helpers/helpers.gs":  {Data: []byte("package helpers\n")},
		"testsuite/readme_test.gs.txt":  {Data: []byte("x")},
	}
}

func TestLibraryLeavesTestsOut(t *testing.T) {
	game := []string{"global/lib/combat/combat.gs", "global/tests/plain.txt", "testsuite/readme_test.gs.txt"}
	all := append([]string{"global/lib/combat/hit_test.gs", "tests/a_test.gs", "tests/lib/helpers/helpers.gs", "tests/room.world.json"}, game...)
	slices.Sort(all)
	for _, tt := range []struct {
		name string
		opts []Option
		want []string
	}{{"game", nil, game}, {"with tests", []Option{WithTests()}, all}} {
		t.Run(tt.name, func(t *testing.T) {
			files, err := Files(testsFixture(), tt.opts...)
			if err != nil || !slices.Equal(files, tt.want) {
				t.Errorf("Files = %v, %v\nwant %v", files, err, tt.want)
			}
			lib, err := Open(testsFixture(), tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			if got := lib.HasPackage("tests"); got != (tt.opts != nil) {
				t.Errorf("HasPackage(tests) = %v", got)
			}
			ig, err := ReadIgnore(testsFixture(), tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range all {
				_, err := fs.ReadFile(lib.FS(), key)
				if in := slices.Contains(tt.want, key); in != (err == nil) || !in && !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("read %s: %v", key, err)
				}
				if ignored, _ := ig.Match(key, false); ignored == slices.Contains(tt.want, key) {
					t.Errorf("ignored(%s) = %v", key, ignored)
				}
			}
		})
	}
}

func TestScanAndPacksLeaveTestsOut(t *testing.T) {
	fsys := testsFixture()
	cat, _, err := WritePacks(fsys, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if text := string(cat.Encode()); strings.Contains(text, "_test.gs\"") || strings.Contains(text, "\"tests/") {
		t.Errorf("the catalog of the packs has tests:\n%s", text)
	}
}

func TestTestFile(t *testing.T) {
	for key, want := range map[string]bool{
		"tests": true, "tests/a.png": true, "a/b_test.gs": true, "_test.gs": true,
		"test/a.png": false, "global/tests/a.png": false, "a/b_test.go": false, "": false,
	} {
		if got := TestFile(key); got != want {
			t.Errorf("TestFile(%q) = %v", key, got)
		}
	}
}
