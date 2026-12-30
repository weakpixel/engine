package library

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/formats/fileformat"
)

// ref is one file a file names.
type ref struct {
	// Path is the referenced file, relative to the library root, without
	// "#sub". Empty if Raw leaves the root.
	Path string
	// Raw is the text as the file wrote it.
	Raw string
	// Library marks an import of a script library, or the "script" of a
	// world: Path is the library's folder ("global/lib/combat"), which holds
	// its .gs files.
	Library bool
}

// relRefKeys are the JSON object keys whose string values name files
// relative to the file they are in: Tiled maps, tilesets and worlds
// ("source", "image", "fileName"), TexturePacker and Aseprite
// exports ("image", under "meta" for the last two) and animation definitions
// ("sheet"). These are exactly the dependencies the engine's loaders
// declare, so one generic walk covers every format.
var relRefKeys = map[string]bool{"source": true, "image": true, "fileName": true, "sheet": true}

// jsonFile reports whether p is a JSON document the scanner reads.
func jsonFile(p string) bool {
	switch fileformat.KindOf(p) {
	case fileformat.KindMap, fileformat.KindTileset:
		return !xmlFile(p)
	}
	return fileformat.HasSuffix(p, ".json")
}

// xmlFile reports whether p is an XML document the scanner reads: a Tiled
// XML tileset (*.tsx) or map (*.tmx), or a plain *.xml, which may be either or
// a TextureAtlas.
func xmlFile(p string) bool {
	return fileformat.HasSuffix(p, ".tsx") || fileformat.HasSuffix(p, ".tmx") || fileformat.HasSuffix(p, ".xml")
}

// plainDocument reports whether p may be an asset by its content only: a
// *.json or *.xml, which loads by its explicit key.
func plainDocument(p string) bool { return KindOf(p) == KindUnknown && fileformat.Sniffs(p) }

// scanRefs returns the files that the file at p (contents data) refers to.
// Asset files that are not JSON have none. Prefabs (*.prefab.json),
// effects (*.fx.json) and native worlds (*.world.json) name assets by key,
// relative to the root, in any string field: every string whose path part has a known kind, or ends in .json or
// .xml, counts. Voices and
// dialogues name their samples, language and voices relative to themselves
// (speechRef). Other JSON files name files relative to their own directory
// under relRefKeys.
// A file that is not valid JSON has no references; its loader reports it.
func scanRefs(p string, data []byte) []ref {
	if KindOf(p) == KindScript {
		return scriptRefs(data)
	}
	if xmlFile(p) {
		return xmlRefs(p, data)
	}
	if !jsonFile(p) {
		return nil
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var out []ref
	seen := map[string]bool{}
	add := func(raw, joined string) {
		r := ref{Raw: raw}
		if clean := path.Clean(joined); fs.ValidPath(clean) && !strings.HasPrefix(raw, "/") {
			r.Path = clean
		}
		if !seen[r.Raw+"\x00"+r.Path] {
			seen[r.Raw+"\x00"+r.Path] = true
			out = append(out, r)
		}
	}
	if k := KindOf(p); k == KindPrefab || k == KindEffect || k == KindWorld {
		walkStrings(doc, "", func(_, s string) {
			key, _, _ := strings.Cut(s, "#")
			if KindOf(key) != KindUnknown || plainDocument(key) {
				add(s, key)
			}
		})
		if k == KindWorld {
			out = append(out, worldScript(doc)...)
		}
		return sortRefs(out)
	}
	dir := path.Dir(p)
	if k := KindOf(p); k == KindVoice || k == KindDialogue {
		walkStrings(doc, "", func(field, s string) {
			if key, ok := speechRef(k, field, s); ok {
				add(s, path.Join(dir, key))
			}
		})
		return sortRefs(out)
	}
	walkStrings(doc, "", func(field, s string) {
		if relRefKeys[field] && s != "" {
			key, _, _ := strings.Cut(s, "#")
			add(s, path.Join(dir, key))
		}
	})
	return sortRefs(out)
}

// xmlRefs returns the files an XML document names relative to its
// directory. A Tiled tileset or map names the value of every "source"
// attribute (images, and a map's tilesets); a TextureAtlas names the PNG called like itself,
// as its loader reads it (not imagePath, which is often stale). Any other
// document names nothing. A document that is not well-formed has the
// references read before the error; its loader reports it.
func xmlRefs(p string, data []byte) []ref {
	dir := path.Dir(p)
	var out []ref
	seen := map[string]bool{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	root := true
	for {
		tok, err := dec.Token()
		if err != nil {
			break // io.EOF, or malformed: keep what was read
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if root {
			root = false
			switch start.Name.Local {
			case "tileset", "map":
			case "TextureAtlas":
				image := strings.TrimSuffix(p, path.Ext(p)) + ".png"
				return []ref{{Raw: path.Base(image), Path: image}}
			default:
				return nil
			}
		}
		for _, a := range start.Attr {
			if a.Name.Local != "source" || a.Value == "" || seen[a.Value] {
				continue
			}
			seen[a.Value] = true
			r := ref{Raw: a.Value}
			key, _, _ := strings.Cut(a.Value, "#")
			if clean := path.Clean(path.Join(dir, key)); fs.ValidPath(clean) && !strings.HasPrefix(a.Value, "/") {
				r.Path = clean
			}
			out = append(out, r)
		}
	}
	return sortRefs(out)
}

// sortRefs orders refs by their text: JSON objects decode into maps, whose
// order is random, and findings must be stable.
func sortRefs(refs []ref) []ref {
	slices.SortFunc(refs, func(a, b ref) int { return strings.Compare(a.Raw, b.Raw) })
	return refs
}

// walkStrings calls fn for every string in v with the name of the object
// field holding it ("" inside arrays at the top level).
func walkStrings(v any, field string, fn func(field, s string)) {
	switch v := v.(type) {
	case string:
		fn(field, v)
	case []any:
		for _, e := range v {
			walkStrings(e, field, fn)
		}
	case map[string]any:
		for k, e := range v {
			walkStrings(e, k, fn)
		}
	}
}

// speechRef returns the file, relative to the file it is in, that the field
// of a voice or dialogue file names: a voice's instrument "sample" and its
// "language" (a *.lang.json path, or a name that means <name>.lang.json next
// to the voice, as speech resolves it), and a dialogue speaker's
// "voice" when it is a *.voice.json file (not a starter voice).
func speechRef(k Kind, field, s string) (string, bool) {
	if s == "" {
		return "", false
	}
	switch {
	case k == KindVoice && field == "sample":
		return s, true
	case k == KindVoice && field == "language":
		if KindOf(s) != KindLanguage {
			s += ".lang.json"
		}
		return s, true
	case k == KindDialogue && field == "voice" && KindOf(s) == KindVoice:
		return s, true
	}
	return "", false
}

// worldScript returns the script library that a world names in "script".
func worldScript(doc any) []ref {
	world, _ := doc.(map[string]any)
	script, _ := world["script"].(string)
	if script == "" {
		return nil
	}
	return []ref{libraryRef(script)}
}

// libraryRef is the reference to the script library at the folder dir.
func libraryRef(dir string) ref {
	r := ref{Raw: dir, Library: true}
	if clean := path.Clean(dir); fs.ValidPath(clean) && clean == dir {
		r.Path = clean
	}
	return r
}

// scriptRefs returns the script libraries a goscript file imports: each
// import path is a library folder relative to the root
// (import "global/lib/combat"). Only the imports are parsed; a file that
// does not parse has none, and its loader reports it.
func scriptRefs(data []byte) []ref {
	f, err := parser.ParseFile(token.NewFileSet(), "", data, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var out []ref
	for _, spec := range f.Imports {
		raw, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		out = append(out, libraryRef(raw))
	}
	return sortRefs(out)
}

// IsLibraryDir reports whether dir is a script library folder of a package,
// <package>/lib/<name>.
func IsLibraryDir(dir string) bool {
	parts := strings.Split(dir, "/")
	return len(parts) == 3 && parts[0] != "" && parts[1] == LibDir && parts[2] != ""
}

// LibDir is the folder of a package (or of the root) that holds script
// libraries, one folder per library.
const LibDir = "lib"
