package fileformat

import "slices"

// fields lists the files an asset field takes, by the field's asset kind
// (the kind of its +game:asset:kind marker, as registered in package
// assetkind). It is here and not on assetkind.Register because tools check
// keys without linking the packages that load them.
var fields = []struct {
	field string
	files []Kind
}{
	{"clip", []Kind{KindAnim, KindAseprite}},
	{"dialogue", []Kind{KindDialogue}},
	{"effect", []Kind{KindEffect}},
	{"font", []Kind{KindFont}},
	// The music/ folder decides how a package preloads an audio file, not
	// which field may name it.
	{"music", []Kind{KindAudio}},
	{"runtime/prefab", []Kind{KindPrefab}},
	{"runtime/script", []Kind{KindScript}},
	{"shader", []Kind{KindShader}},
	{"runtime/sound", []Kind{KindAudio}},
	// Every file but the texture gives its frames ("hero.atlas.json#idle"). An
	// animation definition has none of its own: they are the export's.
	{"sprite", []Kind{KindTexture, KindAtlas, KindAseprite, KindTileset}},
	{"voice", []Kind{KindVoice}},
}

// Fields returns the asset kinds of fields the table knows, sorted. It
// allocates.
func Fields() []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.field
	}
	return out
}

// FieldFiles returns the kinds of file an asset field of the asset kind
// field ("sprite") takes; nil for an asset kind that is not in the table (a
// game's own). The slice is the caller's.
func FieldFiles(field string) []Kind {
	for _, f := range fields {
		if f.field == field {
			return slices.Clone(f.files)
		}
	}
	return nil
}

// MainField returns the asset kind of the field a file of kind k usually
// goes into, which a file dropped on the editor's canvas becomes: "sprite"
// for a texture, an atlas or a tileset, "clip" for an Aseprite export,
// "runtime/sound" for audio. It is "" for a file no field takes.
func MainField(k Kind) string {
	switch k {
	case KindTexture, KindAtlas, KindTileset:
		return "sprite"
	case KindAnim, KindAseprite:
		return "clip"
	case KindAudio:
		return "runtime/sound"
	case KindFont, KindShader, KindPrefab, KindEffect, KindVoice, KindDialogue, KindScript:
		return string(k)
	}
	return ""
}
