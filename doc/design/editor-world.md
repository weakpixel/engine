# Level editor: the world stage

How the level editor edits a world document (`*.world.json`) and why.
The API is in the guide's [editor.md](../guide/engine/editor.md#worlds); the messages are in [editor-world-protocol.md](editor-world-protocol.md); the format is in [worlds.md](worlds.md).

## The stage

A world opens in its own stage, `world`, chosen by the file kind `world` (`.world.json`).
It runs `Game.Setup` and the game's systems, because rooms are what the game plays.
The session spawns the rooms itself, so the host does not need to know which maps a world draws.
The host sizes this stage to its view rather than the game's configured resolution, so the editor can use the full space without game-aspect letterboxing.
Play is the exception: it switches the engine to the game's resolution (`Engine.SetLayout`) and Stop switches it back.
Shaders of layer effects and post passes, screen layers and a camera without a zoom policy all count in logical pixels, so at the size of the view a water shader had waves of another size than in the game.
Bars beside the picture are the price, and what they hide is not visible in the game either.

## Two views, one path

The overview (the path alone) spawns every room's map at its `position` and no objects, and draws each room's outline, name and size in cells.
The room view (`forest.world.json#start`) edits one room's objects.
Selecting a room is `open` with a fragment, which reuses `open`'s camera and Play handling and needs no message of its own.
The overview spawns every room's map instead of thumbnails; a large world may need thumbnails later.

**Objects stay at their world position.**
The room view spawns the room at its real `position` and adds it to each world-space root's `Transform`, as `LoadRoom` does, and the session converts back to room-local values when it writes an edit.
`ScreenSpace` roots use logical pixels for placement, dragging and saving; a resize skips them.
Neighbor rooms can then be shown as context later without a coordinate switch.

## The text is the source

The host owns the text and its undo, and the text is usually ahead of the saved file.
Rooms are therefore spawned from the text through `Engine.LoadRoomData`, which hands the text to the asset server in place of the file (`SetWorldData`).
A new text is a hot reload: the World asset and every loaded room map reload from it at the next update, as if the file changed on disk.
An edit does not flicker: custom properties and names spawn nothing again, a room that does spawn again replaces the old one in one tick (`Engine.ReplaceRoomData`), and a reloaded map keeps the pre-rendered chunks whose tiles did not change.
The rejected options were a room spawner inside the editor, which would copy and drift from the engine's layer, band and collision code, and writing the file before each apply, which would take the text and undo away from the host.
The session spawns its maps with `NoObjects` and the open room's objects itself, so that `Apply` can diff them by id.

**Only the open room applies.**
`Apply` decodes the world's header and the open room (`worldfile.DecodeRoom`) and diffs that room's objects by id.
A change to another room reloads only that room's map, so the cost of an edit does not grow with the world.
A map whose layer structure is unchanged (only tiles or the position changed) reloads in place or moves; another change spawns it again.
A change to the world's layer list (an id, the order, a kind, a tileset list, a draw option, a `ySort` or an `effect`) spawns every map again, because a map keeps the bands and effects it was spawned with, and the engine installs the world's layers again when the loaded world is a newer version.
Layer edits are panel edits: the host changes the text with `worldmap/worldedit` and the game only applies it ([editor-edits.md](editor-edits.md)).
A room spawned from new text waits until its map was reloaded from that text, so its map and objects never come from two versions.

**Bands are resolved on apply.**
A record's `layer` names its band and the drawn components' `Layer` is the sublayer, so the session runs the same resolution as `LoadRoom` after it sets components.
When one drawn component of an object or its band changes, all of its drawn components are set again, because a resolved value cannot be told from an authored one.
Problems that do not stop a document (an object without a band, an offset outside it, a bad `editor` block) are warnings sent as `error` messages starting with `world: `, once while they last.

## Grids and bands

The grid is a cell size per axis and an origin (`editor.Grid`), because a world's snap grids come from its `editor` block and need not be square or start at 0.
The overview snaps every room edit to `editor.worldGrid` (see "Rooms" below); the room view uses the current band's `editor.layerGrids` entry, else the world's tile size from the room's corner.
A dragged object uses the grid of its own band, because a layer's grid belongs to the objects on it and not to what happens to be selected.
New objects snap in the `grid` mode only: in the other modes a drop stays under the cursor.
The current band is a session setting: new objects and drops go into it, else into `editor.defaultLayer`.

## Rooms

The overview is where rooms are laid out, so it also creates and resizes them.
Both are drags in the viewport that end in one event, like a room move: the session reports the finished edit and the host writes the text.

**One snap rule for rooms.**
Rooms are edited on the world grid whatever the snap mode is, with Alt for whole pixels (whole tiles in a world with a tile layer).
The snap mode and its Ctrl toggle were made for objects, which move on a layer grid, and a room that follows "pixel" by default lands off the grid its neighbors sit on.
This replaced the first version, where a room drag followed the snap mode like an object.

**Rooms sit on whole tiles.**
In a world with a tile layer, every room edit also ends on the tile grid, so tiles of two rooms never meet between cells and a collision grid lines up across a border.
Objects stay free: only tiles need a grid.
The session rounds and `worldedit` refuses, so an Inspector field or a tool cannot do what a drag cannot.
The file format allows it, and an old world off the grid opens with a warning, because refusing to load it would leave no way to repair it.
A tileset that does not fit the tile size is no session warning: tilesets load after the text is applied, so the host and `wpix assets check` report it from the files (`tiled.Tileset.FitsCell`).

**Rooms do not overlap.**
Rooms are laid out side by side, so no drag leaves one on top of another.
A created or resized rectangle ends at the borders of the others.
A moved room holds at a border, then lets go.
A hard stop would trap a room behind its neighbors, so a drag that goes further crosses them, and a release over a room lands on the closest free place.
The held place is computed from where the cursor wants the room and nothing else, so every border behaves the same from both sides and dragging back undoes a drag.
The session enforces this, not `worldedit` or the file format: a world whose rooms already overlap still opens, and moving a room repairs it.

Several selected rooms move as one block, so they stay together.

**A tool, not a modifier.**
Creating is a room tool the host selects (`settings.roomTool`), because a drag from empty space draws the selection box, and a modifier would not be visible on a toolbar.
The tool returns to select after one room, so a click on the host's button is one room, and the session tells the host (`roomTool`) so its button follows.

**Clicks go through overlapping objects.**
The current layer comes first, because it is the one the user works on, but it is only a preference: with nothing of it under the cursor a click takes another layer's object, and more clicks on the same spot reach every object ([order](../guide/engine/editor.md#overlapping-objects)).
A press on the selected object must drag it even when it is covered, so what a click selects is decided on release.
The price is that an object over a selected large one takes a click before it can be dragged.
Picking skips what the view does not show, so hiding a layer gives access to what is behind it.

**A double click opens a room.**
The session reports `roomOpen` and changes nothing, because the host owns the path and its tabs.
It counts clicks on release, with a clock it is given, so a drag between two clicks or a slow second click opens nothing, and the tests need no real time.
In a room view, a double click on empty space outside the open room opens the room under it, and on no room the overview (`room` `""`), so moving between rooms needs no panel.
Only empty space counts: a click on an object or inside the open room keeps its meaning there.

**Room management is text.**
Renaming, deleting, duplicating and naming rooms and picking the default room start in the host's panels, so they are `worldedit` functions and not messages ([editor-edits.md](editor-edits.md)).
A rename rewrites the `RoomExit` targets of the same world, the only references a schema-free function can find.
A delete leaves the exits that pointed at the room and returns them, so the host can name them before it asks; deleting them would remove objects the user did not pick.
A drag too small to cover a grid cell creates nothing and keeps the tool, so a stray click costs nothing.
The session picks the id (`room-<n>`) because it knows the rooms of the text and the ones still waiting for it; the host would have to read the text to do the same.

**Resize keeps the content where it is in the world.**
World content is relative to the room's top-left corner, so moving the left or top edge moves the content unless it is shifted back.
The alternative, content that moves with the corner, would make dragging an edge shift every object, and it could not grow a room to the left without moving the map.
The shifts are the object `Transform`s and the `cellOrigin` of the room's tile layer entries.
A room has no per-layer `offset` (draw options belong to the world's layer), so tiles can only shift by whole cells.
The whole-tile rule above therefore also keeps content from landing between cells.
They travel in the `roomResize` message with the new rectangle, so the host writes them as one change and one undo step instead of a move followed by edits.
They are computed from the document's text, because the overview spawns no objects to read a position from.
A prefab instance's `Pos` is its prefab's root with its override over it, so the session loads the room's prefabs while the edge is dragged and the event waits if one is not ready at the release.
The data of a shrunk room stays, even outside the room, so a resize never deletes work.

**The map does not respawn for a size change.**
The room's `size` and `name` are not part of what the spawned map depends on, so a resize that moves no layer leaves the map alone, and one that changes a layer's origin spawns it again at the same world position.

## Painting

Tiles are painted in the viewport, not in the host, because the viewport knows the cells under the cursor and the map draws them.
A stroke is previewed locally and becomes one `tiles` edit when it ends, or one `tileLayerResize` when it reached past the layer, so a stroke is one undo step in the host.
Every tool (a stamp, a fill, a shape, a line) only decides which cells the stroke has, so hosts know two messages and not one per tool.
The tool's keys are read in the viewport too, because it has the keyboard while the user paints; the `brush` message keeps the host's toolbar in step.
The flips are on X, V and C and not on Tiled's X, Y and Z: the editor reads key positions, and Y and Z trade places on some layouts.
The cells of a line, a shape and a connected area are plain functions (`editor/tile-shapes.go`), so they are tested without a game.
The tile selection lives in the viewport and not in the text, so selecting is no undo step; moving, cutting and deleting its tiles are strokes like any other.
Copying makes a stamp instead of filling a clipboard: painting it already works in every room of the world, and tiles mean nothing outside their world.
A random brush picks the tile of a cell from a seed and the cell, so the preview and the stroke agree; the seed changes with each stroke.
The preview stays until the map reloads from the host's new text, so the picture never flickers back to the old tiles.

## The camera frame

The room view draws a frame for what one game screen shows in the open room: the screen's logical size divided by the zoom the room's camera settings ask for, centered on the room.
A fixed or fitting zoom shows how much of the room the game will show, a static camera shows where it will sit (with a cross at its center), and for a following camera the frame is the size of the view, not its place.
Without a zoom policy the frame uses the game camera's zoom, saved while the editor camera is in use.
The frame is also the screen of [screen layers](editor-screen-layers.md).
The block is read from the last applied text (the room's block merged over the world's) and the base from `Engine.CameraBase`, so editing the block in the host moves the frame with the text, and the frame is a pure function of both (`cameraFrame`).
It has no text label: the mode is visible only through the cross, and the settings are the host's to show.

Play applies the open room's camera settings explicitly (`Engine.ApplyRoomCamera`), because the overview loads every room and the engine's own rule, the last room that spawned, would pick another one.
Every other room spawns with `KeepEffects`, so only the open room shows its own effects, the overview shows the world's, and an edit that spawns the open room again never hands over to a neighbor.
Stop applies the open room's values again (`Engine.ApplyRoomEffects`).
Stop gives the editor camera back (position and zoom), which also undoes what a zoom policy wrote during Play.
Editing is a direct text edit by the host (`worldedit.SetWorldCamera`, `SetRoomCamera`), with no protocol message.

## Play across rooms

Play in a room view is the game's own room director entering the open room from the session's text (`room.Rooms.PlayFrom`), not a second implementation of scrolling and exits inside the editor.
So whatever a room change does in the game (hooks, events, camera, loading ahead) happens in Play too.
The other way, giving the director the session's own objects, was rejected: a room that unloads and loads again would exist twice, once from the text and once from the session.

**The hero comes along.**
The hero is usually placed in one room only, so Play of any other room had no player and nothing for the camera to follow.
`PlayFrom` enters the world as the game does: its [script](world-script.md) runs, and a hero that is still missing comes from the world's default room.
The author changes nothing in the game, and Play and Run World start a room the same way.
A setting that names the player's prefab was not needed: `RoomTraveler` already marks the hero.
Unlike a direct run nothing covers the screen, because the session's own view shows until the open room is there; a hero from the default room can come a tick or two later, and that room unloads in the tick it spawns, so no frame shows it.

**Nothing flickers.**
The session's maps and objects show until the director's room has spawned, and are deleted at the start of the next tick, before any game system runs, because the director holds the simulation until then.
Stop takes the director's rooms back (`room.Rooms.Release`), deletes their objects and leaves their maps in place until the session's own have spawned.

**Ids keep working.**
The document's ids point to the director's entities during Play, so the live values and a new text reach them.
An object that is gone stays gone when a new text arrives, since every edit would else bring back what the hero picked up.

## Not built yet

- Neighbor rooms as context in the room view, and selecting objects across rooms.
- Thumbnails for the overview of a large world.
- A warning for rooms that overlap in the file, or for content outside its room.
- Band effects and Y-sort in the overview beyond what each room's spawn installs.
