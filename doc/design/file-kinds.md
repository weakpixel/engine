# File kinds

Which asset files the engine reads, and how the library, the loaders, the editor, the previews and the tools agree on it.
The formats themselves are in the guide: [asset kinds](../guide/engine/asset-kinds.md#file-formats), [asset library](../guide/engine/asset-library.md#file-names).

## One table

- **`fileformat` holds the only list of suffixes** (`kinds.go`): one `Kind` per format, with its suffixes.
  It imports the standard library only, so the runtime, the editor, the MCP server and the Studio process can all read it.
  Before, five packages kept their own list, and a file one of them accepted another one refused.
- **Each layer derives its own view.**
  `library.Kind` is coarser: a grid sheet and an atlas are both `atlas`, an animation definition and an Aseprite export both `clipset`, and audio is `sound` or `music` by its folder.
  `editor/filekind` adds how `wpix-editor` opens a kind (edited, stage, sound).
- **Packages that own a format keep a suffix constant** (`tiled.MapSuffix`, `animfile.Suffix`, ...), because some of them may import the standard library only.
  `TestSuffixConstants` in `internal/editorapp` compares the constants with the table.
- **Suffixes match in any case**, everywhere.
  `wpix assets check` still warns about upper-case names, and a key must spell the name exactly.
- **A plain `*.json` or `*.xml` has a kind only by its content** (`fileformat.KindOfFile`, which reads it with `Detect`).
  The atlas loader, the previews, field drops in the level editor and the MCP server look at the content; the library never does, so such a file loads by its key and not with its package.
  `Engine.LoadMap` takes a plain `*.json` as a map, the rule the map list of a Tiled world has.

## What a field takes

`fileformat.FieldFiles` lists the file kinds an asset field takes, by the asset kind of its marker: a `sprite` field takes a texture and every file that has frames.
It is not part of `assetkind.Register`, because the MCP server checks keys without linking the packages that load them.
The `music/` folder decides how a package preloads an audio file, not which field may name it.

The level editor sends both directions in `ready` ([editor-protocol.md](editor-protocol.md)):

- `fieldFiles`, from a field's asset kind to the suffixes it takes, for asset pickers.
  One suffix can fit several fields (`.ogg`: `sound` and `music`).
- `assetKinds`, from a suffix to the one field it usually goes into (`fileformat.MainField`), for a drop on the canvas.
  A host that knows no `fieldFiles` picks by it.

`fieldFiles` needs no capability: a host that does not find it uses `assetKinds`.

A file with several parts gives one of them when it is dropped on a field: an animation its default clip, a sheet, atlas, export or tileset its first frame, a font the size 16.
The author changes the part after `#` in the field.

## References through XML

The library follows references to and from `*.xml`, as it does for `*.json`.
A `<tileset>` names its `source` images, and a `<TextureAtlas>` names the PNG called like itself, which is what its loader reads.
Without this a level that draws a sprite of another package's XML atlas would not list that package in `uses`, and a packed build would not mount it.
The image is then a dependency and no entry of its package, as for a plain `*.json` atlas.

## Keeping it true

`TestFileKindsLoad` and `TestFieldFilesLoad` (`internal/editorapp`) load a file of every suffix with the engine's loaders, as a package entry and through every field that takes it.
A new suffix goes into the table, and these tests then ask for a sample of it.
