package library

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const atlasXML = `<TextureAtlas imagePath="stale.png"><SubTexture name="coin.png" x="0" y="0" width="8" height="8"/></TextureAtlas>`

// xmlFixture is a library whose world draws a sprite of an XML atlas and an
// XML tileset of another package.
func xmlFixture() fstest.MapFS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"global/a.kage":       file("package main"),
		"art/sheet.xml":       file(atlasXML),
		"art/sheet.png":       file(""),
		"art/tiles.xml":       file(`<tileset><image source="tiles.png"/></tileset>`),
		"art/tiles.png":       file(""),
		"forest/a.world.json": file(`{"objects":[{"components":{"Sprite":{"ID":"art/sheet.xml#coin.png"}}},{"components":{"Tiles":{"Set":"art/tiles.xml"}}}]}`),
	}
}

func TestXMLReferences(t *testing.T) {
	cat, findings, err := Scan(xmlFixture())
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Errorf("findings %v, want none: both files are used", findings)
	}
	forest, _ := cat.Package("forest")
	if !slices.Equal(forest.Uses, []string{"art"}) {
		t.Errorf("forest uses %v, want art", forest.Uses)
	}
	if art, _ := cat.Package("art"); len(art.Entries) != 0 {
		t.Errorf("entries %v, want none: the images belong to the XML files", art.Entries)
	}

	fsys := xmlFixture()
	delete(fsys, "art/tiles.xml")
	delete(fsys, "art/sheet.png")
	_, findings, err = Scan(fsys)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range findings {
		got = append(got, f.String())
	}
	for _, want := range []string{"no such file art/tiles.xml", "no such file art/sheet.png"} {
		if !strings.Contains(strings.Join(got, "\n"), want) {
			t.Errorf("findings %q, want %q", got, want)
		}
	}
}

func TestXMLRefsOfOtherDocuments(t *testing.T) {
	if refs := scanRefs("a/feed.xml", []byte(`<feed><item source="a.png"/></feed>`)); len(refs) != 0 {
		t.Errorf("refs %v, want none", refs)
	}
	if refs := scanRefs("a/Sheet.XML", []byte(atlasXML)); len(refs) != 1 || refs[0].Path != "a/Sheet.png" {
		t.Errorf("refs %v, want a/Sheet.png", refs)
	}
}

// TestPackedXMLReference: holding the world's package mounts the package of
// the XML atlas its sprite names.
func TestPackedXMLReference(t *testing.T) {
	out := t.TempDir()
	if _, _, err := WritePacks(xmlFixture(), out); err != nil {
		t.Fatal(err)
	}
	lib, srv := open(t, noList{os.DirFS(out)})
	ld := lib.HoldPackage(srv.NewScope("world"), "forest")
	settle(t, lib, srv, ld)
	if _, err := fs.ReadFile(lib.FS(), "art/sheet.xml"); err != nil {
		t.Error(err)
	}
}

func TestEntryWithoutKind(t *testing.T) {
	fsys := xmlFixture()
	fsys[ConfigFile] = &fstest.MapFile{Data: []byte(`{"entries":{"art":["art/sheet.xml"]}}`)}
	_, findings, err := Scan(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Severity != Warning || !strings.Contains(findings[0].Msg, `entry "art/sheet.xml": the name has no known kind`) {
		t.Errorf("findings %v, want one warning for the entry", findings)
	}
}

// TestScanTMXRefs: a Tiled map in XML names its tilesets and images like one
// in JSON does.
func TestScanTMXRefs(t *testing.T) {
	refs := scanRefs("maps/a.tmx", []byte(`<map><tileset firstgid="1" source="../tiles/t.tsx"/><imagelayer><image source="sky.png"/></imagelayer></map>`))
	var got []string
	for _, r := range refs {
		got = append(got, r.Path)
	}
	if want := []string{"tiles/t.tsx", "maps/sky.png"}; !slices.Equal(got, want) {
		t.Errorf("refs = %v, want %v", got, want)
	}
}
