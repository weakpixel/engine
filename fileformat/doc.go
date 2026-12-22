// Package fileformat recognizes foreign file formats by their content, for
// files whose name says too little: a plain *.json or *.xml. An imported
// Aseprite export, Tiled map or TexturePacker atlas often keeps the generic
// name its tool gave it, while the engine's own formats and the well-defined
// suffixes (*.tmj, *.tsx, *.png, ...) say what a file is by name. Suffixes
// stay the preferred way; callers look at the content only when [Sniffs]
// holds for a name that no kind's suffix matches.
//
// [Detect] reads the whole document, because Aseprite writes "meta" after
// "frames". It recognizes:
//
//   - JSON: a Tiled map ("type": "map", or "orientation" and "layers"), tileset
//     ("type": "tileset", or "tilewidth" and "tilecount"), world ("type":
//     "world", or "maps" with "fileName"), an Aseprite export ("frames" and a
//     "meta.app" naming Aseprite) and a TexturePacker atlas ("frames" and
//     "meta.image").
//   - XML: a Tiled tileset (root "tileset"), a Tiled map (root "map", which
//     the engine does not read) and a Starling/ShoeBox TextureAtlas (root
//     "TextureAtlas").
//
// The package imports the standard library only, so the runtime (render) and
// the editor (editor/filekind) share one set of rules.
package fileformat
