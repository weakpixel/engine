# Editor protocol: worlds

The messages of the level editor's world stage, behind the capability `world.rooms`.
A host writes each game → host message below into the text with `hostedit.Apply` (`editor/bridge/hostedit`), which calls one function of `worldmap/worldedit` per message; [editor-edits.md](editor-edits.md) says why.
Panel edits (a layer, an object's layer) are not messages: the host edits the text with `worldedit` and sends the new `document`.
The other messages and the rules they share are in [editor-protocol.md](editor-protocol.md); the world stage itself is in [editor-world.md](editor-world.md); the document format is in [worlds.md](../guide/engine/worlds.md).

## Paths

The world stage opens a world document (`*.world.json`, the page's `weakpixelHost.stage` `world`).
`open` and `document` always carry the whole world text.
A path without a fragment (`forest.world.json`) opens the overview: every room's map at its position and no objects.
A path with a room (`forest.world.json#start`) opens that room's objects for editing.
Switching rooms is `open` with another fragment, so Play stops, the selection clears and the room is framed as for any file.
An unknown room answers `applied` with `error` (`unknown room "<id>"`).

## Coordinates

The game shows a room's objects at world positions: the room's `position` plus the record's `Transform`, as `game.Engine.LoadRoom` places them.
Every message that carries a position (`edit` of a `Transform`, `create`) carries it room-local, as the document holds it, so the host writes it without converting.
A drawn component's `Layer` stays the sublayer offset in the record's band.

## Messages

| Direction | Type | Fields | Meaning |
| --- | --- | --- | --- |
| game → host | `rooms` | `room`, `rooms: [{id, name?, position: {x, y}, size: {x, y}}]` | The world's rooms in document order and the open room (`""` for the overview). Sent after every `open` and `document` that was applied. |
| game → host | `layers` | `layers: [{id, kind, name?, ySort, screen?, effect, tilesets, visible, hidden, perTile?}]` | The world's layers, back to front, for the host's layer panel: `kind` is `tiles`, `image` or `objects`, and `tilesets` lists a tile layer's tilesets (empty for the other kinds). `screen` marks a [screen layer](../guide/engine/screen-layers.md). `visible` is the layer's `visible` in the file (the game's visibility), `hidden` whether the editor hides it (`worldLayerHidden`). `perTile` says why the open room draws a tile layer tile by tile in spite of `chunked` ([reasons](#why-a-layer-draws-tile-by-tile)). Sent with `rooms`, and alone when a `perTile` changes, such as when the room's map has loaded or a painted tile changes the reason. |
| game → host | `roomMove` | `room`, `x`, `y` | A room drag in the overview ended: write `rooms[<room>].position`. The game counts the echo as applied, so the map does not spawn again. |
| game → host | `roomsMove` | `moves: [{room, x, y}]` | Behind the capability `world.room-multi-select`. A drag of several selected rooms ended: write the `position` of each as one change. Counted as applied, as `roomMove`. |
| game → host | `roomOpen` | `room` | A double click on a room in the overview with the `"select"` tool, or on empty space outside the open room of a room view: open the room view, `open` with `<world>#<room>`; `room` `""` (a double click on no room in a room view) opens the overview, `<world>`. It changes no text, and the host owns the path and its tabs. |
| game → host | `roomSelection` | `room`, `rooms` | The rooms selected in the overview changed: a click on a room or on empty space with the `"select"` tool, a selection box, a `document` without a selected room, or an `open` (a room view or another file reports `""`). `rooms` lists them all, and `room` is the only one, `""` for none and for several. It changes no text; the host offers commands on them, such as deleting them (a direct text edit). |
| game → host | `roomCreate` | `room`, `position: {x, y}`, `size: {x, y}` | A create drag ended: append `{id: <room>, position, size, objects: []}` to `rooms`, without a `name`. The game draws the rectangle until the next text and spawns the room's empty map from it. |
| game → host | `roomResize` | `room`, `position`, `size`, `layers: [{layer, cellOrigin: {x, y}}]`, `edits: [{id, component, json, override?}]` | A resize drag ended: write `rooms[<room>].position` and `size`, each `cellOrigin` over the room's entry for that tile layer, and each edit as an `edit` of that object of the room, all as one change. The shifts keep the content where it is in the world, see [editor-world.md](editor-world.md). `layers` and `edits` are empty for a resize of the right or bottom edge. The echo is counted as applied. |
| game → host | `roomCamera` | `room`, `x`, `y` | Behind the capability `world.room-camera` and the setting `roomCamera`. A drag of the static camera of the open room ended: write `rooms[<room>].camera.anchor`, in pixels from the room's corner. Counted as applied. |
| game → host | `roomTool` | `tool` | The room tool went back to `"select"` after a create, so the host's toolbar follows. |
| game → host | `tiles` | `room`, `layer`, `cells: [[index, value], ...]` | A paint stroke ended inside the layer's rectangle: write each `value` at `rooms[<room>].layers[<layer>].tiles[<index>]`, creating the room's entry on the first stroke. `value` is the document's cell form: `null`, a tile id of the layer's first tileset, or `{set?, id, flip?}`. Cells that keep their value are left out. |
| game → host | `tileLayerResize` | `room`, `layer`, `cellOrigin: {x, y}`, `width`, `height`, `tiles` | A stroke reached past the layer's rectangle: replace those four fields of the room's entry for the layer. The rectangle grows to hold every painted cell; erased cells outside it are dropped. |
| game → host | `brush` | `tool`, `layer`, `stamp: {width, height, tiles}`, `random` | Behind the capability `world.tile-tools`. A key or the right button in the view changed the brush: show it, and build the next `settings.brush` from it. `width` and `height` are 0 without a stamp. |
| game → host | `tileSelection` | `cells` | Behind the capability `world.tile-selection`. The selected cells of the room view changed: how many there are now, 0 for none. |
| host → game | `tileSelection` | `command` | Behind the same capability. `"copy"`, `"cut"`, `"delete"`, `"all"` or `"none"`, for the host's edit keys (`Session.TileSelection`). Copy and cut answer with `brush` with `copied: true`, whose `stamp` a host keeps to paste it again, delete and cut with `tiles` or `tileLayerResize`. A bad name, or no paint tool, answers `error`. |
| game → host | `transitions` | `names`, `default` | Behind the capability `world.transitions`, as the next message. The room transitions the game registered, `fade` and `cut` first, for a host's pick list, and the one of exits without a name. Sent after `ready`, and again when a world opens after they changed. Without a room director `names` is empty. |
| game → host | `collisionCategories` | `names` | Behind the capability `collision.categories`, which also says that colliders and tile layers (`collisionCategory`) take any name. The names in use so far, sorted (`collision.CategoryNames`), for a host's pick list; `default` is always one. Sent with `transitions`, and again when a world opens after they changed. |
| host → game | `previewTransition` | `name`, `target?` | Show the transition (`""` is the default) in the open room view, going to the room `target` or, without it, to the next one (`Session.PreviewTransition`). It writes nothing and sends nothing at its end. Outside a room view, in Play and for an unknown name the answer is `error`. |
| host → game | `worldLayerHidden` | `layer`, `hidden` | Behind the capability `world.layer-hidden`. Hide or show the layer in the editor's view only (`Session.SetWorldLayerHidden`): it writes no text and is no undo step, and the game's own visibility is separate, so a layer is drawn when neither hides it. It lasts while the same world is open (rooms, Play, Stop, layer moves) and ends with another file. `layers` reports it; an unknown layer or no open world answers `error`. |
| game → host | `edit`, `create`, `field` | `room` added | The open room: the object is `rooms[<room>].objects[<id>]`, and `create` appends to that room's objects. Outside a world the field is left out. |

`create` and `drop` in the overview answer `error` (`the world overview has no objects: open a room`), because there is no room to append to.

## Grids

`settings` takes `grid` as a number (square cells at the origin) or `{cellSize: {x, y}, origin: {x, y}}`; a cell side of 0 or less, or another value, answers `error` and keeps the grid.
That grid is the host's, for prefabs.
A world uses the grids of its own `editor` block instead (`Session.ActiveGrid`):

| View | Grid |
| --- | --- |
| Overview | `editor.worldGrid`, else the tile size from the origin. Every room edit (move, create, resize) snaps to it, whatever the snap mode is; Alt rounds to whole pixels. With a tile layer in the world, both also round to whole tiles. |
| Room | The current band's `editor.layerGrids` entry, its `origin` local to the room; else the tile size from the room's corner. |

The current band is `settings` `band` (the id of an objects layer, `""` for none; `Session.SetBand`).
While an object is dragged the grid is that of its own band, so a drag of a selection across bands moves every object by the grabbed one's rounded delta.
An unknown band, a tile or image layer, or `band` outside a world, answers `error`.
A non-empty band turns tile painting off, and a paint or erase brush is refused while that band is selected.
A broken `editor` block, a grid with a cell of 0 or less, or an unknown layer in it are warnings: the part is ignored and the world still opens.
A room or a world grid off the tile grid is a warning too, and stays as it is.

## Rooms

`settings` takes `roomTool: "select" | "create"` (`Session.SetRoomTool`) for the overview.
With `"create"` the left button drags out a rectangle on the grid and sends one `roomCreate` on release, then `roomTool` with `"select"`; a drag below one grid cell sends nothing.
With `"select"` a drag from a room's body moves it (`roomMove`), and a drag from an edge or corner resizes it (`roomResize`).
`settings` takes `roomMultiSelect` (default false, `Session.SetRoomMultiSelect`), behind the capability `world.room-multi-select`: the user can then select several rooms, and the game sends `roomsMove` and more than one of `rooms`.
`settings` takes `roomCamera` (default false, `Session.SetRoomCameraDrag`), behind the capability `world.room-camera`: the user can then drag the cross of a static camera in the room view, and the game sends `roomCamera`.
The host turns it on, so a host that does not know `roomsMove` never loses a move.
Two clicks on the same room within 400 ms (`editor.DoubleClick`), with no drag between, send `roomOpen`.
In a room view, two such clicks on empty space outside the open room send `roomOpen` with the room under them, or with `""` on no room.
A bad name, a room view, or a session without a world answers `error` and keeps the tool.
The tool is `"select"` after every `open`.
The game picks the id of a new room, `room-<n>` for the lowest `n` that no room has, and the host writes the room it was given.

## Painting

`settings` takes `brush: {tool, layer?, stamp?}` (`Session.SetBrush`): `tool` is `"off"` (default), `"paint"`, `"erase"`, `"fill"`, `"rect"` or `"ellipse"`, and `layer` a tile layer of the world.
`stamp` is `{width, height, tiles}`, the tiles to paint row by row in the document's cell form; `null` leaves the room's cell as it is.
Without `stamp` the brush paints one tile, given by `set` (`""` for the layer's first tileset), `tile` and `flip` (names from `"horizontal"`, `"vertical"` and `"diagonal"`).
`stamp`, the last three tools and the message `brush` are behind the capability `world.tile-tools`; an older build takes the single tile only.
A bad tool, flip, layer, tileset, tile or stamp answers `error` and keeps the brush; a brush outside a room view does too.
The brush stays when another room of the world opens, and its tool goes `"off"` where it does not fit (the overview, a world without the layer).
`"select"`, `"wand"` and `"same"` as `tool`, and `random` in both `settings.brush` and the message `brush`, are behind the capability `world.tile-selection`.
What the tools, the right button and the keys do is in the [editor guide](../guide/engine/editor.md#tile-painting); Space and the middle button still pan.
The game draws the stroke at once over the map and sends one `tiles` or `tileLayerResize` when the button is released, whatever the tool, so a fill or a shape needs nothing new from a host.
The preview stays until the room's map reloads from the host's new text, so the stroke never flickers back to the old cells.
A stroke that changes nothing sends nothing.

## Why a layer draws tile by tile

`perTile` of a tile layer in `layers` is one of these codes (`tilemap.PerTile`), and is left out when chunks work, in the overview, and until the room's map has loaded.
It depends on the tiles of the open room, so it can differ between rooms.
It is a hint, not a problem: the picture is right, and only slower to draw.
A host words it itself and shows a code it does not know in a general way.

| `perTile` | The layer has |
| --- | --- |
| `scaled` | A tile scaled to the cell |
| `animated-overlap` | A tile that reaches out of its cell, and an animated tile |
| `two-way-overlap` | Tiles that reach out of their cells both sideways and up or down |
| `translucent-overlap` | A tile that reaches out of its cell, and a translucent tint or an opacity below 1 |

The reasons themselves are in the [tilemaps guide](../guide/engine/tilemaps.md#chunk-pre-rendering).

## Undo

The host owns the text and undo.
An undo is a `document` with the old text: the game applies it like any other, so a moved or resized room moves back, a created room and its map go away, an object that changed `layer` moves back into its old band, and painted cells reload as they were.
