package engine_test

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/game/scriptgame/scripttest"
)

// testFile matches a script of the page with the file it belongs to.
var testFile = regexp.MustCompile("(?s)`assets/([\\w./-]+_test\\.gs)`:\n\n```go\n(.*?)```")

// TestScriptTestsPage runs the tests the page shows in the tutorial's game.
func TestScriptTestsPage(t *testing.T) {
	page, err := os.ReadFile("script-tests.md")
	if err != nil {
		t.Fatal(err)
	}
	files := tutorialAssets(t)
	shown := testFile.FindAllStringSubmatch(string(page), -1)
	if n := strings.Count(string(page), "```go\n"); len(shown) != n || n == 0 {
		t.Fatalf("%d of %d scripts name their file", len(shown), n)
	}
	for _, m := range shown {
		files[m[1]] = &fstest.MapFile{Data: []byte(m[2])}
	}
	src, err := scriptgame.ReadSource(os.DirFS("../start/first-game"))
	if err != nil {
		t.Fatal(err)
	}
	results, err := scripttest.Run(scripttest.Options{Source: src, Assets: files})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Status != scripttest.Passed {
			t.Errorf("%s: %s %v\n%s", r.Test, r.Status, r.Problems, r.Log)
		}
	}
	if len(results) < 8 { // the tutorial's own, and those of the page
		t.Errorf("only %d tests ran", len(results))
	}
}

// tutorialAssets returns the assets of the tutorial's game, with an empty
// picture for the one that wpix new writes.
func tutorialAssets(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	root := os.DirFS("../start/first-game/assets")
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, name)
		files[name] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	files["global/sprites/player.png"] = &fstest.MapFile{Data: picture.Bytes()}
	return files
}
