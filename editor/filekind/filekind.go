// Package filekind is the one list of the file kinds wpix-editor opens: the
// name suffixes of each kind, whether it is edited or previewed and whether
// it has sound. The file name is the rule, as for the engine's loaders; only
// a plain *.json or *.xml that no suffix matches is looked at, by [OfFile],
// to recognize a foreign format (a Tiled map, an Aseprite export, ...). It
// imports the standard library and fileformat only, so the preview router
// (editor/viewer), Studio and the wpix-editor command (which adds a tool to
// every kind) read the same table.
package filekind

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/weakpixel/engine/fileformat"
)

// Kind names a file kind.
type Kind string

// The file kinds.
const (
	Sheet      Kind = "sheet"      // a grid sprite sheet, edited
	Anim       Kind = "anim"       // an animation definition, edited
	Fx         Kind = "fx"         // a particle effect, edited
	Prefab     Kind = "prefab"     // a prefab, edited in the level editor's prefab stage
	Texture    Kind = "texture"    // an image
	Atlas      Kind = "atlas"      // a texture atlas with named frames
	Font       Kind = "font"       // a TrueType or OpenType font
	Audio      Kind = "audio"      // a sound or music file (WAV, Ogg Vorbis, MP3), with sound
	Shader     Kind = "shader"     // a Kage shader
	Map        Kind = "map"        // a Tiled map
	Tileset    Kind = "tileset"    // a Tiled tileset
	TiledWorld Kind = "tiledworld" // a Tiled world
	World      Kind = "world"      // a native world with its rooms, edited in the level editor's world stage
	Aseprite   Kind = "aseprite"   // an Aseprite export, previewed read-only (the format belongs to Aseprite)
	Voice      Kind = "voice"      // a voice of package speech, with sound
	Dialogue   Kind = "dialogue"   // a dialogue of package speech, with sound
)

// Info is one file kind.
type Info struct {
	Kind Kind
	// Suffixes are the name suffixes of the kind, lower case.
	Suffixes []string
	// CaseSensitive is true for a kind whose suffixes match only in lower
	// case (the engine's own formats); the others match in any case.
	CaseSensitive bool
	// Edits is true for a kind that opens in its editor; the others open in
	// the preview.
	Edits bool
	// Stage is true for a kind that opens in the level editor's stage over
	// the editor protocol (a Game Object document with an inspector), not in
	// a tool of the tool shell. A stage kind is always edited.
	Stage bool
	// Sound is true for a kind whose tool plays sound (audio, voices, dialogues): its page or window
	// starts with the audio context open.
	Sound bool
}

// All lists every kind once, the edited kinds first.
var All = []Info{
	{Kind: Sheet, Suffixes: []string{".sheet.json"}, CaseSensitive: true, Edits: true},
	{Kind: Anim, Suffixes: []string{".anim.json"}, CaseSensitive: true, Edits: true},
	{Kind: Fx, Suffixes: []string{".fx.json"}, CaseSensitive: true, Edits: true},
	{Kind: Prefab, Suffixes: []string{".prefab.json"}, CaseSensitive: true, Edits: true, Stage: true},
	{Kind: World, Suffixes: []string{".world.json"}, CaseSensitive: true, Edits: true, Stage: true},
	{Kind: Texture, Suffixes: []string{".png", ".jpg", ".jpeg"}},
	{Kind: Atlas, Suffixes: []string{".atlas.json"}},
	{Kind: Font, Suffixes: []string{".ttf", ".otf"}},
	{Kind: Audio, Suffixes: []string{".wav", ".ogg", ".mp3"}, Sound: true},
	{Kind: Shader, Suffixes: []string{".kage"}},
	{Kind: Map, Suffixes: []string{".tmj"}},
	{Kind: Tileset, Suffixes: []string{".tsj", ".tsx"}},
	{Kind: TiledWorld, Suffixes: []string{".world"}},
	{Kind: Aseprite, Suffixes: []string{".aseprite.json", ".ase.json"}, CaseSensitive: true},
	{Kind: Voice, Suffixes: []string{".voice.json"}, Sound: true},
	{Kind: Dialogue, Suffixes: []string{".dialogue.json"}, Sound: true},
}

// Matches reports whether the file name or asset key name is of the kind.
func (i Info) Matches(name string) bool {
	if !i.CaseSensitive {
		name = strings.ToLower(name)
	}
	for _, s := range i.Suffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// Of returns the kind of the file name or asset key name. A name of no
// kind is an error that names the supported suffixes.
func Of(name string) (Info, error) {
	for _, i := range All {
		if i.Matches(name) {
			return i, nil
		}
	}
	return Info{}, fmt.Errorf("%s is not a file wpix-editor opens (supported: %s)", path.Base(name), Supported())
}

// OfFile returns the kind of the file name or asset key name in fsys. The
// name decides, without opening the file, unless no suffix matches and the
// name is a plain *.json or *.xml ([fileformat.Sniffs]): then the content
// is read, up to [fileformat.MaxSize], and a Tiled map, tileset or world,
// an Aseprite export or a TexturePacker or TextureAtlas XML atlas gives its
// kind. A Tiled XML
// map (TMX) is an error, since the engine does not read it. A name or
// content of no kind is the error of [Of]; for content, it adds that no
// format was found. A file that cannot be read gives the read error.
func OfFile(fsys fs.FS, name string) (Info, error) {
	info, err := Of(name)
	if err == nil || !fileformat.Sniffs(name) {
		return info, err
	}
	data, rerr := readHead(fsys, name)
	if rerr != nil {
		return Info{}, rerr
	}
	var k Kind
	switch f := fileformat.Detect(data); f {
	case fileformat.TiledMap:
		k = Map
	case fileformat.TiledTileset:
		k = Tileset
	case fileformat.TiledWorld:
		k = TiledWorld
	case fileformat.Aseprite:
		k = Aseprite
	case fileformat.TexturePacker, fileformat.TextureAtlasXML:
		k = Atlas
	case fileformat.TiledMapXML:
		return Info{}, fmt.Errorf("%s is a Tiled XML map (TMX), which the engine does not read: save it as *.tmj", path.Base(name))
	default:
		return Info{}, fmt.Errorf("%w; no supported format was found in its content", err)
	}
	info, _ = Lookup(k)
	return info, nil
}

// readHead reads the file name of fsys, at most [fileformat.MaxSize] bytes
// plus one, so [fileformat.Detect] sees a file over the cap as too large.
func readHead(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, fileformat.MaxSize+1))
}

// Lookup returns the entry of kind k; ok is false for a kind not in [All].
func Lookup(k Kind) (info Info, ok bool) {
	for _, i := range All {
		if i.Kind == k {
			return i, true
		}
	}
	return Info{}, false
}

// Supported lists every suffix of [All], comma separated, in table order.
func Supported() string {
	var s []string
	for _, i := range All {
		s = append(s, i.Suffixes...)
	}
	return strings.Join(s, ", ")
}
