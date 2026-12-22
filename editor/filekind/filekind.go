// Package filekind says how wpix-editor opens each kind of file: whether it
// is edited or previewed and whether it has sound. Which names are of a kind
// is the engine's one table, package fileformat; only a plain *.json or
// *.xml, which no suffix matches, is looked at, by [OfFile], to recognize a
// foreign format (a Tiled map, an Aseprite export, ...). It imports the
// standard library and fileformat only, so the preview router
// (editor/viewer), Studio and the wpix-editor command (which adds a tool to
// every kind) read the same table.
package filekind

import (
	"fmt"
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
	// File is the kind in the engine's table of file kinds.
	File fileformat.Kind
	// Suffixes are the name suffixes of the kind, lower case; a name matches
	// in any case.
	Suffixes []string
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
	kind(Info{Kind: Sheet, File: fileformat.KindSheet, Edits: true}),
	kind(Info{Kind: Anim, File: fileformat.KindAnim, Edits: true}),
	kind(Info{Kind: Fx, File: fileformat.KindEffect, Edits: true}),
	kind(Info{Kind: Prefab, File: fileformat.KindPrefab, Edits: true, Stage: true}),
	kind(Info{Kind: World, File: fileformat.KindWorld, Edits: true, Stage: true}),
	kind(Info{Kind: Texture, File: fileformat.KindTexture}),
	kind(Info{Kind: Atlas, File: fileformat.KindAtlas}),
	kind(Info{Kind: Font, File: fileformat.KindFont}),
	kind(Info{Kind: Audio, File: fileformat.KindAudio, Sound: true}),
	kind(Info{Kind: Shader, File: fileformat.KindShader}),
	kind(Info{Kind: Map, File: fileformat.KindMap}),
	kind(Info{Kind: Tileset, File: fileformat.KindTileset}),
	kind(Info{Kind: TiledWorld, File: fileformat.KindTiledWorld}),
	kind(Info{Kind: Aseprite, File: fileformat.KindAseprite}),
	kind(Info{Kind: Voice, File: fileformat.KindVoice, Sound: true}),
	kind(Info{Kind: Dialogue, File: fileformat.KindDialogue, Sound: true}),
}

// kind fills in the suffixes of i from the engine's table.
func kind(i Info) Info {
	i.Suffixes = i.File.Suffixes()
	return i
}

// Matches reports whether the file name or asset key name is of the kind.
func (i Info) Matches(name string) bool { return fileformat.KindOf(name) == i.File }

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
	if err == nil || fileformat.KindOf(name) != fileformat.KindUnknown || !fileformat.Sniffs(name) {
		return info, err
	}
	k, rerr := fileformat.KindOfFile(fsys, name)
	if rerr != nil {
		return Info{}, rerr
	}
	for _, i := range All {
		if i.File == k {
			return i, nil
		}
	}
	return Info{}, fmt.Errorf("%w; no supported format was found in its content", err)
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
