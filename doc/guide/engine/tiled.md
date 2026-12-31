# Tiled tilesets and map previews

The engine reads tilesets made in [Tiled](https://www.mapeditor.org/): `*.tsj` (JSON) and `*.tsx` (XML). A [world](worlds.md) paints its tile layers with them, and they hold what belongs to a single tile: collision shapes, animations, a class and custom properties.

A game does not load Tiled maps (`*.tmx`, `*.tmj`); its levels are rooms of a world. The editor still [previews a map](#previewing-a-tiled-map). Tiled worlds (`*.world`) are not read at all.

| Package | Job |
| --- | --- |
| `tiled` | The file model and decoding of tilesets and maps, plus the checks one file allows. Standard library only, so tools can use it without Ebiten. |
| `tiled/tilesetedit` | Creates a tileset for an image, and changes the grid, settings and properties in the text of one. |
| `tilemap` | The asset type `Tileset` with its loader and handle. |
| `worldmap/tiledimport` | Converts a map to the text of a world, for the preview. |

## Tilesets

| Kind | Key | Load with | Handle | Depends on |
| --- | --- | --- | --- | --- |
| `tilemap.Tileset` | `"tiles/temple.tsj"` or `"tiles/temple.tsx"` | `tilemap.LoadTileset` | `tilemap.TilesetHandle` | `render.Atlas` of the same key (single image) or one `render.Sprite` per tile image (collection) |

`LoadTilesetSync`, `HoldTileset` and `tilemap.TilesetStoreOf(srv).Get(h)` work like for the other kinds ([assets.md](assets.md#game-facing-handles)). A world loads the tilesets it names; you rarely load one yourself.
Image paths inside the file are relative to the file, as Tiled writes them.

A single-image tileset is also an **atlas**: `render.LoadAtlas(sc, "tiles/temple.tsj")` cuts it by `tilewidth`/`tileheight`, `margin`, `spacing` and `columns`, and `render.LoadSprite(sc, "tiles/temple.tsj#92")` is the sprite of local tile 92. The `Tileset` asset takes its sprites from there. Loading a collection tileset as an atlas fails ("collection tileset has no single image; load it as tilemap.Tileset").

A tileset that kept a generic name loads by its explicit key (`tiles.json` or `tiles.xml`): the loader recognizes a Tiled tileset by its content. Prefer the suffixes, because the asset library groups files by name only.

| Feature | Support |
| --- | --- |
| Images | a single image or an image collection; a missing or broken one gives placeholder tiles, see [missing tilesets and images](tilemaps.md#missing-tilesets-and-images) |
| Animations | yes, one clock for the whole engine |
| Collision | the tile's object group, converted to `tilemap.Shape`s (rectangles, ellipses, polygons and points keep their kind; polylines, text boxes and tile objects become polygons with the same bounding box), see [collision grid](tilemaps.md#collision-grid) |
| Options | `tileoffset`, `tilerendersize` `tile` and `grid` with `fillmode: stretch`. `preserve-aspect-fit` is a load error. |
| Class and custom properties | every type (string, int, float, bool, color, file, object, class) as data. Defaults of custom types from the `.tiled-project` are **not** applied (the project file is not read). |
| Other | `transparentcolor` (a color key) is a load error: use an image with alpha. A format `version` whose major part is not 1 is a load error. Wang sets, terrains and editor settings are ignored. |

Unsupported features are always errors, never silently dropped. Each error names the feature, and all problems of a file are reported at once (`errors.Join`). Unknown fields are ignored: Tiled adds fields between versions.

### XML tilesets

A `*.tsx` tileset decodes to the same `tiled.Tileset` as the same tileset saved as `*.tsj`, with the same checks and errors, so the two formats are interchangeable.
`tiled.DecodeTileset` tells them apart by content: data whose first character (after white space and a byte order mark) is `<` is XML.
The `source` of a world's tileset may name either format.

| XML only | Support |
| --- | --- |
| `trans` on an `<image>` | the `transparentcolor` load error |
| Image data in the file (`<image><data>`) | load error: `unsupported Tiled feature: embedded image data`; save the image as a file |
| Members of a `class` property | their types are dropped, as in JSON: members are untyped and their values inferred (see `tiled.Property`) |
| A string with line breaks (the element's text) | read like the `value` attribute |

## Tile properties

`Tile.Class` and `Tile.Props` hold what the file says about a tile. In a game you usually want the tile under a position:

```go
tile, ok := rooms.Current().TileAt("ground", feet) // a layer id and a position in the world
if ok {
	speed, ok := tile.Props.Float("speed")
	// ...
}
```

`Room.TileAt` reports false outside the room, on an empty cell and for a layer that is not a tile layer. It does not allocate. Scripts call `room.TileAt("ground", pos)`. The recipe [slow down on mud](../recipes/tile-properties.md) shows it in full.

`Class` is the file's `class` when set, else its `type`: Tiled 1.9 renamed one to the other, and files saved for compatibility still write `type`.

`tiled.Properties` is an ordered list with typed getters that return `(value, ok)`; `ok` is false when the property is missing or has another type:

```go
name, ok := tile.Props.String("material")
speed, ok := tile.Props.Float("speed")   // an "int" property widens to float64
static, ok := tile.Props.Bool("static")
c, ok := tile.Props.Color("glow")        // tiled.Color; gfx.Color(c) converts
stats, ok := tile.Props.Class("stats")   // the members the file sets, by name
```

Getters: `String`, `File`, `Int`, `Float`, `Bool`, `Color`, `Object`, `Class`, and `Get` for the raw `Property{Name, Type, PropertyType, Value}`. Except for the reserved ones, the engine gives no tile property a meaning of its own.

### Reserved tile properties

| Name | Type | Does |
| --- | --- | --- |
| `collisionCategory` | string | What the tile is to colliders, such as `hazard`, in place of the category of its tile layer ([worlds](worlds.md#layers)). `tile.Props.CollisionCategory()` reads it |

```json
{ "id": 7, "properties": [ { "name": "collisionCategory", "type": "string", "value": "hazard" } ] }
```

`tiled.ReservedTileProperties` is this list for hosts and tools, `tiled.IsReservedTileProperty(name)` asks for one. `wpix assets check` reports a wrong type or an empty name.

### Editing the properties

The Studio edits a tile's properties: open the tileset and click a tile. In code, package `tiled/tilesetedit` (standard library only) changes the text of a `*.tsj` or `*.tsx` file and keeps every other byte, so Tiled still opens it and a diff stays small:

```go
text, err = tilesetedit.SetTileProp(text, 3, tiled.Property{Name: "speed", Type: "float", Value: 0.5})
text, err = tilesetedit.RenameTileProp(text, 3, "speed", "pace")
text, err = tilesetedit.RemoveTileProp(text, 3, "pace")
```

A new property goes last, and a tile the file has no entry for gets one. A class value can be renamed or removed, not set. A tile the tileset does not have, a taken name and a value that does not match its type are errors.
`SetProp`, `RenameProp` and `RemoveProp` do the same for the properties of the tileset itself, and `SetTileClass` sets a tile's class.

## Creating a tileset and changing its grid

`tilesetedit` also makes a tileset for an image and changes how an existing one cuts its image, again as text in and text out, for `*.tsj` and `*.tsx`:

```go
grid := tiled.Grid{TileWidth: 16, TileHeight: 16, Margin: 0, Spacing: 1}
text, err = tilesetedit.New("terrain", "terrain.png", image.Pt(256, 128), grid) // a *.tsj

grid.TileWidth = 32
text, lost, err := tilesetedit.SetGrid(text, grid, image.Pt(256, 128))
```

The image size is the caller's to read from the file: the package opens no files.
`tiled.Grid.Count(w, h)` says how many columns and rows an image has room for, counted as Tiled does, and the file's `columns` and `tilecount` follow from it.
A grid without room for one tile is an error.

| Function | What it does |
| --- | --- |
| `New(name, source, size, grid)` | The text of a new `*.tsj` tileset; `source` is the image's path relative to the tileset |
| `SetGrid(doc, grid, size)` | Tile size, margin, spacing and image size of a single-image tileset. The grid and size the file already has change nothing |
| `SetImage(doc, source, size)` | Another image, cut with the present grid |
| `SetSettings(doc, settings)` | Name, class, `tilerendersize` (`ScaleToCell`) and `tileoffset`. `SettingsOf` reads them |

**Tiles keep their ids** when the grid changes, so with another number of columns an id shows another part of the image, in the tileset's own data and in every world that uses it.
Data of ids past the new last tile is removed, and so are animations that show one of them; `lost` lists both.
Before a change, check the worlds that use the tileset: `FitsCell` for [the tile grid](worlds.md#the-tile-grid), and the `MaxID` of [`worldedit.TilesetUsage`](worlds.md#editing-the-text), because a room that shows a tile the tileset no longer has does not load.

## Previewing a Tiled map

`wpix-editor level-1.tmx` and the Studio show a Tiled map, read-only: Tiled's XML format (`*.tmx`), which it saves by default, or its JSON format (`*.tmj`). The map is converted in memory to a world with one room, so it draws exactly as that world would in the game. Layers toggle, and the objects of the map are outlined and named. Nothing is written to disk.

What a world cannot hold is listed as a warning:

| In the map | In the preview |
| --- | --- |
| Groups | their offset, opacity, tint, parallax and visibility are composed into the layers inside |
| Layers with the same name | the later ones get a number |
| Object layers | outlined and named; they are no Game Objects |
| An embedded image collection | its cells are empty; export the tileset from Tiled |
| Custom properties of the map and its tile and image layers | become [`props`](worlds.md#custom-properties); `shader` and `shaderParams` of a layer set its shader. Object references and class values are left out, and so are properties of groups and object layers |
| A background color, a render order other than right-down | left out |

Both formats show the same map. These are errors: an orientation other than `orthogonal`, layer data compressed with zstd, an embedded single-image tileset (Tiled: Tileset > Export Tileset As) and object templates.

In code, `tiledimport.Convert(key, data)` returns the world's text, the map's layers and objects, and the warnings.
