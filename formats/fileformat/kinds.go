package fileformat

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Kind is one kind of asset file. The file name decides it, in any case.
type Kind string

// The kinds. [Kind.Suffixes] has the names of each.
const (
	KindUnknown  Kind = ""         // no kind by name; a plain *.json or *.xml may have one by content
	KindPrefab   Kind = "prefab"   // a GOD prefab document
	KindWorld    Kind = "world"    // a native world
	KindEffect   Kind = "effect"   // a particle effect
	KindAtlas    Kind = "atlas"    // a texture atlas with named frames
	KindAnim     Kind = "anim"     // an animation definition
	KindAseprite Kind = "aseprite" // an Aseprite export
	KindMap      Kind = "map"      // a Tiled map
	KindTileset  Kind = "tileset"  // a Tiled tileset
	KindTexture  Kind = "texture"  // an image
	KindFont     Kind = "font"     // a TrueType or OpenType font
	KindShader   Kind = "shader"   // a Kage shader
	KindAudio    Kind = "audio"    // a sound or music file
	KindVoice    Kind = "voice"    // a voice of package speech
	KindLanguage Kind = "language" // a language of package speech
	KindDialogue Kind = "dialogue" // a dialogue of package speech
	KindBindings Kind = "bindings" // input bindings
	KindScript   Kind = "script"   // a goscript file
)

// kinds is the one list of the asset files the engine reads: the asset
// library, the loaders, the editor, the previews and the tools derive theirs
// from it. A new suffix goes here, and TestFileKindsLoad (internal/editorapp)
// then loads a file of it with the engine's loaders. Suffixes are lower case,
// and each belongs to one kind.
var kinds = []struct {
	kind     Kind
	suffixes []string
}{
	{KindPrefab, []string{".prefab.json"}},
	{KindWorld, []string{".world.json"}},
	{KindEffect, []string{".fx.json"}},
	{KindAtlas, []string{".atlas.json"}},
	{KindAnim, []string{".anim.json"}},
	{KindAseprite, []string{".aseprite.json", ".ase.json"}},
	{KindMap, []string{".tmj", ".tmx"}},
	{KindTileset, []string{".tsj", ".tsx"}},
	{KindTexture, []string{".png", ".jpg", ".jpeg"}},
	{KindFont, []string{".ttf", ".otf"}},
	{KindShader, []string{".kage"}},
	{KindAudio, []string{".wav", ".ogg", ".mp3"}},
	{KindVoice, []string{".voice.json"}},
	{KindLanguage, []string{".lang.json"}},
	{KindDialogue, []string{".dialogue.json"}},
	{KindBindings, []string{".bindings.json"}},
	{KindScript, []string{".gs"}},
}

// Kinds returns every kind, without [KindUnknown], in table order. It
// allocates.
func Kinds() []Kind {
	out := make([]Kind, len(kinds))
	for i, k := range kinds {
		out[i] = k.kind
	}
	return out
}

// Suffixes returns the name suffixes of the kind in lower case, the usual
// one first; nil for a kind that is not in the table. The slice is the
// caller's.
func (k Kind) Suffixes() []string {
	for _, e := range kinds {
		if e.kind == k {
			return slices.Clone(e.suffixes)
		}
	}
	return nil
}

// KindOf returns the kind of the file name or asset key path name (without
// "#sub") by its suffix, in any case, or [KindUnknown]. It never reads the
// file, so a plain *.json or *.xml is unknown: see [KindOfFile].
func KindOf(name string) Kind {
	for _, e := range kinds {
		for _, s := range e.suffixes {
			if HasSuffix(name, s) {
				return e.kind
			}
		}
	}
	return KindUnknown
}

// KindOfData returns the kind of name, using the name's suffix first and
// content for a plain .json or .xml name. In addition to [KindOfFile]'s
// foreign-format sniffing, it recognizes native JSON documents whose shape
// identifies them: prefabs, worlds, particle effects and animation
// definitions. It does not validate the document; the kind's decoder does
// that.
func KindOfData(name string, data []byte) Kind {
	if k := KindOf(name); k != KindUnknown || !Sniffs(name) {
		return k
	}
	if k := nativeJSONKind(data); k != KindUnknown {
		return k
	}
	switch Detect(data) {
	case TiledMap, TiledMapXML:
		return KindMap
	case TiledTileset:
		return KindTileset
	case Aseprite:
		return KindAseprite
	case TexturePacker, TextureAtlasXML:
		return KindAtlas
	}
	return KindUnknown
}

// ErrTiledWorld is the error of [KindOfFile] for a Tiled world.
var ErrTiledWorld = errors.New("a Tiled world, which the engine does not read: use a native world (*.world.json)")

// TiledWorldSuffix is the name suffix of a Tiled world, a file of no kind.
const TiledWorldSuffix = ".world"

// LevelSuffix is the name suffix of a level document, a file of no kind.
const LevelSuffix = ".level.json"

// ErrLevelDocument is the error of [KindOfFile] for a level document.
var ErrLevelDocument = errors.New("a level document, which the engine does not read: a level is a room of a world (*.world.json)")

// SheetSuffix is the name suffix of a grid sheet, a file of no kind.
const SheetSuffix = ".sheet.json"

// ErrGridSheet is the error of [KindOfFile] for a grid sheet.
var ErrGridSheet = errors.New("a grid sheet, which the engine does not read: use a Tiled tileset (*.tsj, *.tsx)")

// KindOfFile returns the kind of the file name in fsys. The name decides,
// without opening the file, unless it has no kind and is a plain *.json or
// *.xml ([Sniffs]): then the content is read, up to [MaxSize], and a Tiled
// map or tileset, an Aseprite export or a TexturePacker or
// TextureAtlas XML atlas gives its kind. It returns [KindUnknown] and no
// error for a file of no kind, [ErrTiledWorld], [ErrLevelDocument] or
// [ErrGridSheet] (wrapped) for those three, and the read error of a file that cannot be read.
func KindOfFile(fsys fs.FS, name string) (Kind, error) {
	if HasSuffix(name, LevelSuffix) {
		return KindUnknown, fmt.Errorf("%s is %w", path.Base(name), ErrLevelDocument)
	}
	if HasSuffix(name, SheetSuffix) {
		return KindUnknown, fmt.Errorf("%s is %w", path.Base(name), ErrGridSheet)
	}
	if HasSuffix(name, TiledWorldSuffix) {
		return KindUnknown, fmt.Errorf("%s is %w", path.Base(name), ErrTiledWorld)
	}
	if k := KindOf(name); k != KindUnknown || !Sniffs(name) {
		return k, nil
	}
	data, err := readHead(fsys, name)
	if err != nil {
		return KindUnknown, err
	}
	if k := nativeJSONKind(data); k != KindUnknown {
		return k, nil
	}
	switch Detect(data) {
	case TiledMap, TiledMapXML:
		return KindMap, nil
	case TiledTileset:
		return KindTileset, nil
	case TiledWorld:
		return KindUnknown, fmt.Errorf("%s is %w", path.Base(name), ErrTiledWorld)
	case Aseprite:
		return KindAseprite, nil
	case TexturePacker, TextureAtlasXML:
		return KindAtlas, nil
	}
	return KindUnknown, nil
}

// readHead reads the file name of fsys, at most [MaxSize] bytes plus one, so
// [Detect] sees a file over the cap as too large.
func readHead(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, MaxSize+1))
}

// HasSuffix reports whether name ends in suffix, in any case: the way every
// asset suffix matches.
func HasSuffix(name, suffix string) bool {
	return len(name) >= len(suffix) && strings.EqualFold(name[len(name)-len(suffix):], suffix)
}

// TrimSuffix returns name without suffix when it ends in it, in any case,
// else name.
func TrimSuffix(name, suffix string) string {
	if HasSuffix(name, suffix) {
		return name[:len(name)-len(suffix)]
	}
	return name
}
