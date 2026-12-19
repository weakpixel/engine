# Editor protocol: worlds

The messages of the level editor's world stage, behind the capability `world.rooms`.
The other messages and the rules they share are in [editor-protocol.md](editor-protocol.md); the world stage itself is in [editor-world.md](editor-world.md); the document format is in [worlds.md](../guide/engine/worlds.md).

## Paths

The world stage opens a native world document (`*.world.json`, the page's `weakpixelHost.stage` `world`).
`open` and `document` always carry the whole world text.
A path without a fragment (`forest.world.json`) opens the overview: every room's map at its position and no objects.
A path with a room (`forest.world.json#start`) opens that room's objects for editing, like a level.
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
| game → host | `layers` | `layers: [{id, name?, ySort, effect}]` | The world's draw layers, back to front, for the host's layer panel. Sent with `rooms`. |
| game → host | `roomMove` | `room`, `x`, `y` | A room drag in the overview ended: write `rooms[<room>].position`. The game counts the echo as applied, so the map does not spawn again. |
| game → host | `objectLayer` | `room`, `id`, `layer` | Write `rooms[<room>].objects[<id>].layer` (`Session.SetObjectLayer`). |
| game → host | `tiles` | `room`, `layer`, `cells: [[index, value], ...]` | A paint stroke ended inside the layer's rectangle: write each `value` at `rooms[<room>].mapLayers[<layer>].tiles[<index>]`. `value` is the document's cell form: `null`, a tile id, or `{id, flip}`. Cells that keep their value are left out. |
| game → host | `tileLayerResize` | `room`, `layer`, `cellOrigin: {x, y}`, `width`, `height`, `tiles` | A stroke reached past the layer's rectangle: replace those four fields of the layer. The rectangle grows to hold every painted cell; erased cells outside it are dropped. |
| game → host | `edit`, `create`, `field` | `room` added | The open room: the object is `rooms[<room>].objects[<id>]`, and `create` appends to that room's objects. Outside a world the field is left out. |

`create` and `drop` in the overview answer `error` (`the world overview has no objects: open a room`), because there is no room to append to.

## Grids

`settings` takes `grid` as a number (square cells at the origin) or `{cellSize: {x, y}, origin: {x, y}}`; a cell side of 0 or less, or another value, answers `error` and keeps the grid.
That grid is the host's, for levels and prefabs.
A world uses the grids of its own `editor` block instead (`Session.ActiveGrid`):

| View | Grid |
| --- | --- |
| Overview | `editor.worldGrid`, else the tile size from the origin. Room drags snap their position to it. |
| Room | The current band's `editor.layerGrids` entry, its `origin` local to the room; else the tile size from the room's corner. |

The current band is `settings` `band` (a layer id, `""` for none; `Session.SetBand`), else the band of the grabbed object, so a drag of a selection across bands moves every object by the grabbed one's rounded delta.
An unknown band, or `band` outside a world, answers `error`.
A broken `editor` block, a grid with a cell of 0 or less, or an unknown layer in it are warnings: the part is ignored and the world still opens.

## Painting

`settings` takes `brush: {tool, layer?, tile?, flip?}` (`Session.SetBrush`): `tool` is `"off"` (default), `"paint"` or `"erase"`, `layer` a tile layer of the open room, `tile` the id in its tileset and `flip` names from `"horizontal"`, `"vertical"` and `"diagonal"`.
A bad tool, flip, layer or tile answers `error` and keeps the brush; a paint brush outside a room view does too.
With a paint or erase brush the left button paints the cell under the cursor instead of selecting; Shift adds a horizontal and Alt a vertical flip, per cell; Space and the middle button still pan.
The game draws the stroke at once over the map (the tile, or a tint for an erased cell) and sends one `tiles` or `tileLayerResize` when the button is released.
The preview stays until the room's map reloads from the host's new text, so the stroke never flickers back to the old cells.
A stroke that changes nothing sends nothing.

## Undo

The host owns the text and undo, as for a level.
An undo is a `document` with the old text: the game applies it like any other, so a moved room moves back, an object that changed `layer` moves back into its old band, and painted cells reload as they were.
