package testassets_test

import (
	"testing"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/render"
	testassets "github.com/weakpixel/engine/testdata/assets"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/formats/worldfile"
)

// maxBytes keeps the library small: tests should not grow it into a demo.
const maxBytes = 64 << 10

func TestLibStaysSmall(t *testing.T) {
	total := 0
	for _, f := range testassets.Lib() {
		total += len(f.Data)
	}
	if total > maxBytes {
		t.Fatalf("the library is %d bytes, over %d", total, maxBytes)
	}
}

// TestLibIsValid: every reference resolves, and the world, both rooms and the
// animation load with the engine's loaders.
func TestLibIsValid(t *testing.T) {
	_, findings, err := library.Scan(testassets.Lib())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if f.Severity == library.Error {
			t.Errorf("%v", f)
		}
	}

	srv := asset.NewServer(asset.Options{FS: testassets.Lib()})
	defer srv.Close()
	render.RegisterLoaders(srv, render.LoaderOptions{})
	tilemap.RegisterLoaders(srv)
	anim.RegisterLoaders(srv)
	if err := worldfile.Validate(testassets.Lib()[testassets.World].Data); err != nil {
		t.Error(err)
	}
	for _, room := range []string{"level-1", "level-2"} {
		if _, err := tilemap.LoadMapSync(srv.Global(), testassets.World+"#"+room); err != nil {
			t.Error(err)
		}
	}
	if _, err := anim.LoadClipSetSync(srv.Global(), "global/hero/hero.anim.json"); err != nil {
		t.Error(err)
	}
}
