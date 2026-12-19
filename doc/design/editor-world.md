# Level editor: the world stage

How the level editor edits a native world document (`*.world.json`) and why.
The API is in the guide's [editor.md](../guide/engine/editor.md#worlds); the messages are in [editor-world-protocol.md](editor-world-protocol.md); the format is in [worlds.md](worlds.md).

## A third stage

A world opens in its own stage, `world`, chosen by the file kind `world` (`.world.json`).
Like a level it runs `Game.Setup` and the game's systems, because rooms are played as levels.
Unlike a level it loads no backdrop: the session spawns the rooms itself, so the host does not need to know which maps a world draws.
The Tiled `.world` kind keeps its viewer and is now `filekind.TiledWorld`, so the name `world` belongs to the engine's own format.

## Two views, one path

The overview (the path alone) spawns every room's map at its `position` and no objects, and draws each room's outline and name.
The room view (`forest.world.json#start`) edits one room's objects as a level's.
Selecting a room is `open` with a fragment, which reuses `open`'s camera and Play handling and needs no message of its own.
The overview spawns every room's map instead of thumbnails; a large world may need thumbnails later.

**Objects stay at their world position.**
The room view spawns the room at its real `position` and adds it to every root's `Transform`, as `LoadRoom` does, and the session converts back to room-local values when it writes an edit.
Neighbor rooms can then be shown as context later without a coordinate switch.

## The text is the source

The host owns the text and its undo, and the text is usually ahead of the saved file.
Rooms are therefore spawned from the text through `Engine.LoadRoomData`, which hands the text to the asset server in place of the file (`SetWorldData`).
A new text is a hot reload: the World asset and every loaded room map reload from it at the next update, as if the file changed on disk.
The rejected options were a room spawner inside the editor, which would copy and drift from the engine's layer, band and collision code, and writing the file before each apply, which would take the text and undo away from the host.
The session spawns its maps with `NoDocuments` and the open room's objects itself, so that `Apply` can diff them by id.

**Only the open room applies.**
`Apply` decodes the world's header and the open room (`worldfile.DecodeRoom`) and diffs that room's objects as a level's.
A change to another room reloads only that room's map, so the cost of an edit does not grow with the world.
A map whose layer structure is unchanged (only tiles or the position changed) reloads in place or moves; another change spawns it again.
A room spawned from new text waits until its map was reloaded from that text, so its map and objects never come from two versions.

**Bands are resolved on apply.**
A record's `layer` names its band and the drawn components' `Layer` is the sublayer, so the session runs the same resolution as `LoadRoom` after it sets components.
When one drawn component of an object or its band changes, all of its drawn components are set again, because a resolved value cannot be told from an authored one.
Problems that do not stop a document (an object without a band, an offset outside it, a tile layer in a Y-sorted band, a bad `editor` block) are warnings sent as `error` messages starting with `world: `, once while they last.

## Grids and bands

The grid is a cell size per axis and an origin (`editor.Grid`), because a world's snap grids come from its `editor` block and need not be square or start at 0.
The overview snaps room drags to `editor.worldGrid`; the room view uses the current band's `editor.layerGrids` entry, else the world's tile size from the room's corner.
The current band is a session setting: new objects and drops go into it, else into `editor.defaultLayer`.

## Painting

Tiles are painted in the viewport, not in the host, because the viewport knows the cells under the cursor and the map draws them.
A stroke is previewed locally and becomes one `tiles` edit when it ends, or one `tileLayerResize` when it reached past the layer, so a stroke is one undo step in the host.
The preview stays until the map reloads from the host's new text, so the picture never flickers back to the old tiles.

## Not built yet

- Neighbor rooms as context in the room view, and selecting objects across rooms.
- Thumbnails for the overview of a large world.
- Band effects and Y-sort in the overview beyond what each room's spawn installs, and the Y-sort tile warning for rooms other than the open one.
