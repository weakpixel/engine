# Level editor

`editor` is the core of the Weakpixel level editor: a [`game.Tool`](dev-tools.md#the-tool-hook) that edits a world or a prefab in the running game. The game renders the room with its real systems and assets; the editor picks, selects and drags objects, moves its own camera, and runs Play/Stop. It has no widgets and no undo history: a *shell* drives it. The shell is an *editor host* such as [Weakpixel Studio](https://github.com/weakpixel/studio), which runs the game as WebAssembly in a web view and keeps the file as a text document, so the host owns undo and save.

This page is for people who make their game editable, extend the editor or write a host. To *use* an editor, read [edit visually](../start/editing.md).

A game that does not attach the editor links none of its code. For an editor host the game has a second `main` behind the `editor` build tag that calls [`host.Run`](#making-a-game-editable). To drive a session by hand instead (your own shell, a test):

```go
s := editor.New(editor.Config{Path: "forest/forest.world.json#start"})
cfg.Tool = s
```

A Go game made with `wpix new --go` does this: its `editor.go` is the reference. A script game needs nothing: its editor build comes with the engine release.

## Session

| API | Does |
| --- | --- |
| `editor.New(Config)` | A session in edit mode. `Config.Path` names the document: a [world](#worlds) (`*.world.json`, optionally `#<room>`), or the prefab of a prefab stage; `Config.Events` receives [events](#events); `Config.OnReset` runs after Stop; `Config.OnOpen` runs when `OpenAt` switches files; `Config.Stage` makes it a [prefab stage](#stages); `Config.Screen` and `Config.IntegerScale` are the game's resolution, which the camera frame shows and [Play](#modes) runs at (the host sets them from the game's config). |
| `Open(text)` | Loads the document. Every object needs a unique `"id"`. Errors are joined; nothing spawns then. A document whose [prefabs](#prefab-instances) are still loading opens empty and is applied once they are ready (`Pending()`, then an `Applied` event). |
| `Apply(text)` | Applies a new version of the document [by id](#applying-a-document). All or nothing; waits for loading prefabs like `Open`. |
| `Name()` | The top-level `"name"` of the last document `Open` accepted (`""` if none); a rejected document leaves it. The host reads the file itself, so the protocol is unchanged. |
| `Pending()` | Whether a document given to `Open` or `Apply` waits for its prefabs. |
| `Document()`, `IDs()`, `Entity(id)` | The open room or prefab as a `*game.Room`, its object ids in document order, an object's entity. |
| `Select(ids...)`, `Selected()` | Set or read the selection (ids). |
| `SetColliders(show)`, `Colliders()` | Turn the collider outlines of edit mode on (default) or off; read the state. The host sends it with the `settings` message. |
| `SetLayerEffects(show)`, `LayerEffects()` | Show (default) or hide the effects of all layers in edit mode, when a darkness or a haze is in the way of editing: those of world layers and rooms, and the shaders of tile and image layers. The document does not change, and Play always has them. The host sends it with the `settings` message. |
| `Pick(worldPos)`, `Bounds(id)` | Front-most object at a world point; an object's world bounds. |
| `Frame()` | Centers the camera on the selection, or on the whole room, and zooms so their bounds fill 90% of the view, at most 8x (bounds without width or height keep the zoom). Opening a room frames it. |
| `Reveal()` | Pans the camera to the selection only when it is not inside the view shrunk by 10% per side; zoom stays. Nothing in Play or without a selection. |
| `Play()`, `Stop()`, `Step()`, `Playing()`, `Pause(on)`, `Paused()` | See [modes](#modes). |
| `Transitions()`, `PreviewTransition(name, target)` | The names of the game's [room transitions](rooms.md#custom-transitions), and a preview of one in a room view: the real transition with its own durations, from the open room to the room `target` (else the next room, else an empty place). It shows the new room without its objects, hides the gizmos, changes nothing, and ends early at a click, a key, a new text, a camera command or Play. |
| `SetScripts(on)`, `Scripts()` | Turn script execution on (default) or off in Play; see [modes](#modes). |
| `Inject(Injection)` | Hold keys, a mouse and a virtual gamepad (`InjectedPad`) for `Ticks` game ticks in Play, on top of the devices; see [modes](#modes). |

Use a session on the game goroutine only. Open it once the engine exists, for example from the `Init` of the system that loads the room, or a Start hook.

## Applying a document

`Apply` compares the new document with the last applied one, object by object:

- an id that is new, or whose prefab or part changed, gets a new entity;
- an id that is gone is deleted;
- a component is set only if its JSON changed (whitespace does not count), and removed if it disappeared;
- when objects were created or deleted, components with entity references are decoded again, so references follow the current entities.

The whole document is checked first (JSON shape, ids, no `class` or `group`, every component against its schema, every changed component through `god.DecodeComponent`). On any problem nothing changes and the errors come back joined, each naming the object; a value that does not match its schema reads `objects[0] (a): Transform: $.Pos.X: ...`. Asset keys resolve in the room's asset scope.

### Parent links

`Open` and `Apply` refuse a document whose `Parent` links the World cannot hold, after prefab instances are expanded and before anything is decoded:

| Document | Error |
| --- | --- |
| An object attached to itself, directly or through other objects | `objects[1] (a): Parent: object "a" is attached to itself` |
| In a prefab stage, an object that does not reach the root (the first object) through `Parent` | `objects[1] (a): Parent: object "a" is not attached to the root "r"`; without a `Parent` component: `objects[1] (a): object "a" is not attached to the root "r" (no Parent)` |

The hierarchy stage would panic on a cycle, and it deletes an object whose `Parent` names no live entity (a `null` `Entity`), which would leave nothing to inspect and fix. The prefab stage applies the rule the prefab loader applies ([prefabs with several objects](game-objects.md#prefabs-with-several-objects), `prefab.Unattached`). A room may hold objects without a `Parent`.

### Prefab instances

An object can be an [instance of a prefab](game-objects.md#prefabs): `{"id", "prefab": "<key>", "components": {overrides}}`. A prefab file's optional top-level `"name"` is accepted and ignored by the session ; the protocol is unchanged. The session loads the prefab into the room's asset scope (it stays held until the room is unloaded) and compares the **merged** components, the overrides over the prefab's values, so the rules above apply unchanged. Its entity carries `god.PrefabInstance` like a spawned one (`god.PrefabOf`), and an object that becomes an instance, or switches prefab, gets a new entity.

- **Loading.** While a prefab the document uses is loading, `Open` and `Apply` return nil and the document waits (`Pending()`); it is applied in a later edit tick and the outcome is an `Applied{Err}` event. A newer document replaces one that waits. A prefab that fails is an error of the objects that use it: `objects[0] (a): prefab "global/prefabs/villager.prefab.json": ...`.
- **Saved prefabs.** When a prefab the room uses is reloaded (its file was saved, so the shell reported it with `asset.Server.Changed`), the session applies the current document again in the next edit tick, so every instance that does not override the changed field follows it; the outcome is an `Applied` event. A variant follows a saved base too (its file is read again).
- **Cycles.** In a prefab stage, an instance of the prefab being edited (`Config.Path`), or of a prefab built from it, directly or through others (`god.Prefab.DependsOn`), is refused: saved, the file would fail with `prefab cycle`. `Session.CheckNesting(p)` returns the error; `Open` and `Apply` report it as `objects[1] (i): prefab "a.prefab.json" is the prefab being edited: it cannot hold an instance of itself`, or `... prefab "b.prefab.json" is built from "a.prefab.json", the prefab being edited: an instance of it would make a prefab cycle`. The bridge checks a `create` or a dropped prefab first and sends an `error` instead of the object. A room has no such limit.
- **Drags** of an instance report its override, not the whole component: `Edit.Override` is set and `Edit.JSON` holds only the fields that differ from the prefab (`{}` when none do, and the shell drops the entry).

## Worlds

A session whose path is a [world](worlds.md) (`forest.world.json`) edits that world; the session's path, or the path given to `OpenAt`, decides what it shows:

| Path | Shows |
| --- | --- |
| `forest.world.json` | The **overview**: every room's map at its `position`, no objects, each room's outline drawn over it with its [name and size](#editing-rooms) above it, and a green line where two rooms with [open borders](rooms.md#open-borders) connect (blue where the view slides). Rooms are moved, resized and created here, see [Editing rooms](#editing-rooms). Nothing else is selectable. |
| `forest.world.json#start` | The **room view**: the room `start`, its map and its objects. |

`editor.WorldPath(path)` splits such a path into the world key and the room id. The text given to `Open`, `OpenAt` and `Apply` is always the whole world document. The session spawns room maps from that text with [`ReplaceRoomData`](worlds.md#loading-a-room) and `NoObjects`, so the view shows what the host holds, not the saved file, and spawns the open room's objects itself:

- **Only the open room applies.** `Apply` decodes the world's header and the open room, and diffs that room's objects by id. A change to another room reloads only its map in the overview and changes nothing in a room view. A change to the open room's tiles or pictures reloads its map; its objects stay.
- **Coordinates.** Objects live at their world position: the room's `position` plus a root's `Transform`. Edits (`Edit`, drops, created objects through `DocumentPos(p)`) are written room-local, so moving a room never rewrites its objects.
- **Layers.** Each record's `"layer"` names its band (an `objects` layer of the world) and the drawn components' `Layer` is the sublayer, as `LoadRoom` resolves them. A host puts a record on another band by editing the text (`worldedit.SetObjectLayer`), not through the session. A prefab with `"layer"` is an error.
- **Text edits.** The edits that start in the viewport (`RoomMove`, `RoomsMove`, `RoomCreate`, `RoomResize`, `Tiles`, `TileLayerResize`, and `Edit` in a room) are events; the host writes each into the world text with the matching function of [`worldmap/worldedit`](worlds.md#editing-the-text), or all of them with `hostedit.Apply` of `editor/bridge/hostedit`. Edits from a panel (layers, an object's layer, a room's picture or cleared content, tilesets, rooms, the `editor` block, and a room's objects through `worldedit.EditRoom`) are not events: the host edits the text with `worldedit` and applies the new document. After a layer is added, moved, renamed, deleted or any of its settings changed, `Apply` spawns the room maps again, so the new bands and effects show without reopening.
- **Band.** `SetBand(id)` picks the current band, an `objects` layer (`""` clears it; a tile or image layer is an error). New objects go into `DefaultBand()`: the current band, else `editor.defaultLayer`, else none. Selecting an objects layer turns tile painting off.
- **Lists.** `InWorld()`, `OpenRoom()`, `Rooms()` (id, name, position, size), `WorldLayerList()` (id, kind, name, Y-sort, effect, a tile layer's tilesets, the file's `visible`, the editor's hidden flag) and `WorldLayers()` (the layer table) describe the open world.
- **Hiding a layer.** `SetWorldLayerHidden(id, hidden)` hides a world layer in the editor's view only, to make working easier: it sets the renderer's `render.HideEditor` flag on the layer's band and writes no text. It lasts while the same world is open, across rooms, Play and Stop, follows the band when layers move, and ends with another file; `WorldLayerHidden(id)` reads it. It returns an error when no world is open or the world has no layer `id`. The game's own visibility (`visible`, `Engine.SetWorldLayerVisible`) is a separate flag, so neither undoes the other.
- **Warnings.** `Warnings()` returns what does not stop a document, each starting with `world: `: an ignored part of the `editor` block, a drawn object without a `"layer"` or with a sublayer outside its band, a `LayerOffset` chain that leaves its band, and, in a world with a tile layer, a room or an `editor.worldGrid` that is not whole tiles.
- **Grids.** In a world, `ActiveGrid()` is the overview's `editor.worldGrid`, or in a room view the `editor.layerGrids` entry of the current band (while an object is dragged, of that object's band) at the room's position, else the world's tile size from the room's corner. [Snapping](#snapping-and-the-grid) and the drawn grid use it; `SetGrid` applies outside worlds.

### Editing rooms

The overview edits the rectangles of rooms. What the left button does depends on the room tool, `SetRoomTool(tool)` (`RoomTool()` reads it, `ParseRoomTool` reads the names `select` and `create`):

| `RoomTool` | Name | Left button |
| --- | --- | --- |
| `RoomToolSelect` (the default) | `select` | Drags a room by its body, resizes it by an edge or a corner |
| `RoomToolCreate` | `create` | Drags out the rectangle of a new room, wherever the cursor is |

`SetRoomTool` returns an error outside a world, and for `RoomToolCreate` in a room view. The tool is `select` again after every `Open` and `OpenAt`. Setting it drops a drag in progress.

**Labels.** Above each room stand its name (its id when it has none) and its size in cells of the world's tile size, such as `20 × 12 cells`. The text keeps its size on screen at every zoom (18 and 14 gizmo pixels). Where the next label on the right leaves too little space, the size loses the word `cells` and then goes, and the name is cut with `…`. A room lower on screen than its label shows only its name, and one lower than the name has no label. The selected room always shows its whole label, over the others. Where the place above a room is outside the window, its label holds at the top or left edge while the room is in view. The size follows a resize, and a create drag shows the size of the new room.

**Snapping.** Every room edit rounds to the overview's grid (`editor.worldGrid`, else the world's tile size), whatever `SetSnap` says, so rooms line up on one grid. Alt rounds to whole pixels instead. In a world with a tile layer every edit also ends on whole tiles, see **Edges on tiles** below. Ctrl and Meta do not change what rooms snap to.

**Selecting and moving.** Click a room to select it; its outline is highlighted and its resize handles appear. Clicking empty space clears the selection. Dragging the body of an unselected room only selects it. Drag the body of the selected room to move it. On release the session emits `RoomMove` with the new `position`; the room's objects and tiles are room-local, so they move with it. A drag that ends where it began emits nothing.

**Several rooms.** After `SetRoomMultiSelect(true)`, Shift, Ctrl or Meta and a click adds a room to the selection or takes it out, and a box dragged from empty space selects the rooms it touches (with a modifier it adds them). Dragging one of the selected rooms moves them all: that room snaps to the grid, the others keep their distance to it, and all of them together hold at borders and land on the closest free place. On release the session emits one `RoomsMove` with every room's new position, or a `RoomMove` when only one room is selected. A click on one of them selects it alone. Only a single selected room has resize handles and always shows its whole label. The default is off, because a host has to write a `RoomsMove` (`worldedit.MoveRooms`, or `hostedit.Apply`). To delete the rooms that `RoomSelection` reports as one change, call `worldedit.DeleteRooms`.

**Moving across rooms.** Rooms do not overlap, so a moved room never ends up on top of another one. When the cursor takes the dragged room over another room, the dragged room holds at the closest free place, against the border. Dragging more than 24 gizmo pixels further breaks it free: it follows the cursor over the other room, drawn in the warning color, with an outline of the place it would land on. It takes hold again within the same distance of a border on any side, so a room can be dragged across others. Released over another room, it lands on the outlined place, the closest free one. A border holds a room even where it is off the world grid (in a world with a tile layer, at the last whole tile before it). Rooms that already overlap in the file (written by hand, say) stay as they are until one of them is moved.

**Opening.** Two clicks on the same room within `editor.DoubleClick` (400 ms), with no drag between, emit `RoomOpen{Room}`. The first click selects the room; the second opens it. The session changes nothing: the host opens the room view (`<world>#<room>`). In a room view, two clicks on empty space outside the open room within `editor.DoubleClick` emit `RoomOpen` too: with the room under the cursor, or with `Room` `""` on no room, which opens the overview (`<world>`). A click inside the open room, or on an object, is no such click.

**Creating.** With `RoomToolCreate`, pressing and dragging draws a rectangle with both corners rounded to the grid. The rectangle ends at the borders of other rooms. A drag that begins inside a room is drawn in the warning color and creates nothing. Releasing it emits `RoomCreate{Room, Position, Size}` and `RoomToolChange{RoomToolSelect}`, so a host's toolbar follows. The session picks the id `room-<n>` for the lowest `n` that no room has. The host appends a room with that id, position and size, no `name`, no content and no objects. The rectangle stays drawn until the next text is applied; the text with the room spawns its empty map. A drag that ends less than one grid cell wide or high creates nothing and keeps the tool.

**Resizing.** Only the selected room can be resized. Its handles are squares on its corners and edge midpoints. Pressing within 3 gizmo pixels of a handle grabs that edge, and near a corner both edges; the cursor shows the resize arrows. The border, handles and hit area follow [Gizmo size](#modes). A room that is too small on screen keeps its middle third as its body. Each grabbed edge follows the cursor rounded to the grid. A room keeps at least one cell of the grid it snaps to on each axis, and an edge stops at the opposite one and at the border of another room. On release the session emits `RoomResize{Room, Position, Size, Layers, Edits}`, unless the room ended where it began.

**Edges on tiles.** When the world has a tile layer, rooms sit on whole tiles, so that the tiles of all rooms share one grid. Moving, creating and resizing round to the common multiple of the overview's grid and the tile size (a 12 pixel grid over 8 pixel tiles gives 24), and with Alt to the tile size. An edge that another room stops ends at the last whole tile before it. A room that is off the tile grid in the file (written by hand, or before this rule) still opens, with a [warning](#worlds): moving it takes it onto the grid, and resizing it moves its edges by whole tiles. A world without a tile layer has no such rule.

**What a resize keeps in place.** Everything a room holds is placed relative to its top-left corner, so moving the left or top edge by `d` would move the content. The session keeps it where it is in the world by shifting it by `-d`, and reports the shifts in the same event, so the host writes them as one change and one undo step:

| Content | Shift |
| --- | --- |
| The room's cells of a tile layer | `cellOrigin` by `-d` in whole cells: a `LayerShift{Layer, CellOrigin}` with the new value |
| The room's picture of an image layer | Nothing: a picture is placed by its layer, which belongs to the world |
| A root object, without a `Parent` | Its `Transform.Pos`, as an `Edit`: the whole component pruned for a plain object, the override (`Override` set) for a prefab instance. An instance's `Pos` is its prefab's root, with its own override over it |
| An object with a `Parent` | Nothing, it follows its parent |

A resize of the right or bottom edge has no shifts. The data of a shrunk room is kept, even where it now lies outside the room. The shifts are computed from the text, not from entities, because the overview spawns no objects. The session loads the room's prefab instances while the edge is dragged; if one is still loading at the release, the event waits for it. An instance whose prefab fails to load is not shifted and is a [warning](#worlds).

### Tile painting

`SetBrush(Brush{Tool, Layer, Stamp})` turns the mouse in a room view into a tile brush on the world's tile layer `Layer`. A host clears the current objects band before enabling the brush. The `Stamp{Width, Height, Cells}` is what the brush paints: a rectangle of tiles, row by row, each naming its tileset (`""` is the layer's first) and its flips. An empty cell of the stamp leaves the room's cell as it is. `TileStamp(tile)` makes the stamp of a single tile; `FlipHorizontal`, `FlipVertical` and `Rotate` return a changed stamp, moving its cells and flipping each tile.

| `PaintTool` | Name | Key | Left button |
| --- | --- | --- | --- |
| `PaintOff` (the default) | `off` | Escape | Selects and drags objects |
| `PaintTiles` | `paint` | B | Paints the stamp, its middle under the cursor. A drag repeats it in steps of its own size, without gaps. With Shift, a press paints a line from the end of the last stroke |
| `PaintErase` | `erase` | E | Empties cells along the drag; Shift as for `paint` |
| `PaintFill` | `fill` | F | Fills the connected cells (over their sides) that have the same tile and flips as the clicked one, or are empty as it is, up to the room's border |
| `PaintRect` | `rect` | R | Fills the dragged rectangle. Shift makes it a square, Alt draws it from its center |
| `PaintEllipse` | `ellipse` | O | Fills the dragged ellipse; Shift and Alt as for `rect` |
| `PaintSelect` | `select` | S | Selects the cells of the dragged rectangle |
| `PaintWand` | `wand` | W | Selects the connected cells that are the same as the clicked one, as `fill` finds them |
| `PaintSame` | `same` | A | Selects every cell of the room that is the same as the clicked one |

A fill and a shape repeat the stamp from their top left cell. The right button takes the tiles of the dragged rectangle (or of one cell) as the stamp and keeps the tool; only empty cells take nothing. With `erase` it empties the dragged rectangle. X and V flip the stamp horizontally and vertically, and C turns it 90° clockwise; the keys are positions of a US keyboard. Escape during a drag drops the drag. With `Brush.Random` each cell gets a random tile of the stamp instead (one that the stamp has twice comes twice as often), and `paint` covers the cell under the cursor; the preview shows the tiles that the click paints. When a key or the right button changes the brush, the session emits `BrushChange{Brush}`; `SetBrush` emits nothing. The brush stays when another room of the world opens; its tool goes off where it does not fit, as in the overview.

The view shows what a click would paint under the cursor, and a stroke at once as a preview over the map (a preview of more than 4,096 cells is only tinted). The document changes when the stroke ends, as one `Tiles` event (each changed cell's index into the room's `tiles` array of the layer and its new value, with its tileset), or one `TileLayerResize` when the stroke reached past the room's rectangle of cells (the new `cellOrigin`, `width`, `height` and the whole `tiles` array). The preview stays until the map reloads from the host's new text, so the text stays the result and undo in the host restores the cells. Erasing outside the layer changes nothing, and no tool changes a cell outside the open room. `SetBrush` returns an error for any tool but `PaintOff` outside a room view, while an objects band is selected, for an unknown tile layer, a stamp without cells (`PaintErase` needs none), a tileset the layer does not list, or a negative tile. `ParsePaintTool` reads the names.

#### Selecting tiles

The select tools mark cells of the open room. A new selection replaces the old one; with Shift it is added, with Ctrl or Meta removed, and with both only what is in both stays. The selection belongs to the view: it is not in the document and changes no text. It stays when another tool or another tile layer is chosen, and ends with Escape (a second Escape turns the tool off), `PaintOff`, another room and Play. `SelectedCells()` counts it, and each change emits `TileSelectionChange{Cells}`.

- **Moving.** With a select tool, a drag that begins inside the selection moves its tiles, and with Alt it copies them. Empty cells replace nothing, tiles moved past the room's border are dropped, and the selection goes along.
- **Painting inside.** While cells are selected, every tool changes only those. `fill` finds its area among them, and with Shift it fills the whole selection.
- **Commands.** `TileSelection(cmd)` does what a host has on its edit keys: `TileCopy`, `TileCut`, `TileDelete`, `TileSelectAll` and `TileSelectNone` (`ParseTileCommand` reads `copy`, `cut`, `delete`, `all` and `none`). Copy and cut make the selected tiles the stamp (`BrushChange` with `Copied`), with empty cells where nothing was selected, turn `PaintTiles` on and drop the selection, so the next click pastes, also in another room of the world. They name each tile's tileset, so `SetBrush` refuses the stamp on a layer without it. Without selected tiles these three do nothing; without a paint tool every command is an error.

A move, a cut and a delete are one `Tiles` or `TileLayerResize` event each, like a stroke.

## Modes

In **edit mode** (after `Open`) the engine runs paused (`TickPause`): assets load and reload, animations play and the frame draws, but game systems and the input stage do not run, except systems that opt in with [`game.EditRunner`](dev-tools.md#the-tool-hook) (setup work the edited scene needs, such as placing the hero; [what runs when](engine.md#what-runs-when)). The editor reads the mouse itself:

| Input | Does |
| --- | --- |
| Left press on an object | Selects it (replacing the selection) and starts a drag; [which one](#overlapping-objects) when several overlap. A part of a prefab instance is selected by itself; hold Alt to select its whole instance |
| Shift, Ctrl or Meta + left press on an object | Adds it to the selection, or removes it if selected, and drags the selection |
| Left press on a selected object | Keeps the selection and drags all of it, also when another object covers it; released without a drag, it is a click and selects the object that comes first there, or the next one for another click on [the same spot](#overlapping-objects) |
| Left drag | Moves the dragged objects' `Transform.Pos` (the `Parent` `Local.Pos` of an attached object), the grabbed one rounded by the [snap mode](#snapping-and-the-grid); the others keep their offset to it. An object whose parent is dragged too is not moved by itself. An attached object with `PlaceAbsolute` moves with a dragged ancestor too (it is placed from its `Local` again on each step) and gets no edit, since its `Local` does not change. The root of a prefab stage is not moved ([the root](#the-root-of-a-prefab)) |
| Left press on a gizmo of the selected object | Starts a move along one axis, a rotation or a scale |
| Left release | Ends the drag: one `Edit` event per changed object with its whole `Transform` (a prefab instance's `Transform` override), or, for an attached object, its whole `Parent` (an override for a part or an instance) |
| Left press on empty space, then drag | Draws a selection box; on release it selects the shown objects whose bounds it touches (added to the selection with Shift, Ctrl or Meta) |
| Left click on empty space | Clears the selection (a box under 3 window pixels; with a modifier it changes nothing) |
| Middle drag, or Space with left drag | Pans the editor camera (the right button does nothing, except with a [tile brush](#tile-painting)). A left press with Space held pans instead of picking; a drag that began earlier is not interrupted |
| Wheel | Zooms around the cursor: 10% per notch, eased over a few ticks |

Picking measures sprites by the visible art of their loaded frame (the bounds of the pixels with alpha above 0, found once per frame and cached; pivot, trim, scale; rotation and flips ignored). While the pixels cannot be read (the sprite is loading), the whole frame counts, `DebugShape`s by their outline, anything else as an 8×8 handle at its position. When the click hits no object, an object smaller on screen than 12 device-independent pixels is picked within a 12 px square around its center (the nearest center wins), so tiny or far zoomed-out objects stay clickable. The selection is outlined in window pixels, never smaller than that square.

**Move handle.** With exactly one object selected (and a `Transform`), two arrows start at its position: X red to the right, Y green down, 40 pixels long however the camera is zoomed. A press within 6 pixels of an arrow (handles are tested before objects) drags along that axis; the other axis stays at its start value. **Snapping:** the [snap mode](#snapping-and-the-grid) rounds the dragged `Pos` on the axis it moves. The position is the start position plus the cursor's movement since the press, rounded on each axis the cursor has moved along; an axis it has not moved along keeps its start value, so a click, or a drag back to the press, never rounds an object that starts off the grid.

**Tween motion.** With one object selected that has a `TweenMotion` ([tween motion](tweens.md#tween-motion)) moving its position, a dashed orange line leads from the object to the motion's end point, with an 8 pixel orange knob there. The knob is tested before the other gizmos. Dragging it writes `Value`: relative to the object when the motion is relative, else the world position, and in the parent's space for a child the hierarchy places. **Snapping:** the [snap mode](#snapping-and-the-grid) rounds the end point (its world position, before it is made relative or put in the parent's space), as for the move handle. The release sends one `Edit` for `TweenMotion` (an override for a prefab instance); the object itself does not move. A motion of another field (a tint, a scale) has no handle.

**Rotate and scale.** With one object selected, a ring of radius 56 pixels carries a blue knob at the object's `Transform.Rot`, and a white scale box stands on the diagonal at (26, 26) from the object. Dragging the knob turns the object so it keeps following the cursor's angle around the object; dragging the box scales both axes by the ratio of the cursor's distance to the distance at the press. **Shift** rounds the rotation to 15 degrees and the scale to steps of 0.25. A zero `Scale` is read as (1, 1) and written out. The gizmos are tested knob, box, the panel or collider resize knobs, then arrows, all before objects; none shows for several objects. For an object attached with `Parent` the gizmos stand at its world position and edit its `Local` (move: `Pos`, rotate: `Rot`, scale: `Scale`) relative to its parent, so a part of a multi-object prefab can be placed in the viewport; a dotted line joins a selected attached object to its parent.

**Panel size.** With one object selected that has a `NineSlice` or a `ParallaxPanel`, and a `Transform` without rotation or a negative `Scale`, eight white knobs with a dark rim (6 pixels) stand on the panel's rectangle: the four corners and the middle of each edge. Dragging one moves the grabbed edge or edges with the cursor and writes the `Size` of the component; the opposite side keeps its world position, so `Transform.Pos` moves too when the pivot is not on that side (always for the left and top edges at the default `Origin`; for an attached object its `Local.Pos`). `Size` is whole pixels (before `Transform.Scale`) and at least 1 per axis, so an edge stops one pixel short of the opposite one. A zero `Size` axis is the image's size and is written out as that size. **Snapping:** the [snap mode](#snapping-and-the-grid) rounds the grabbed edge's world position first. A knob is tested after the scale box and before the move arrows, so it wins where it lies on an arrow; the arrows stay grabbable between the knobs. The root of a prefab stage does not move, so it only has the knobs that leave `Pos` alone (with `Origin` 0: the right, bottom and bottom-right ones). The release sends an `Edit` for `Transform` (for `Parent` when attached; only when `Pos` moved) and one for the component, as overrides for a prefab instance.

**Collider size.** With one object selected that has a rectangular `Collider` and no `NineSlice` or `ParallaxPanel`, the same eight knobs stand on the collider's outline. They write `Collider.Size` and leave `Collider.Offset` alone. Right and bottom edges change only the size; left and top edges also move `Transform.Pos` so the opposite edge stays in place. `Size` is whole pixels and at least 1 per axis. A zero size is written out as a real size after a drag. A circle has one knob at the rightmost point of its outline. Dragging it changes only `Collider.Size.X`, the radius, and keeps the circle center, `Collider.Offset`, `Size.Y` and `Transform.Pos` fixed. **Snapping:** the [snap mode](#snapping-and-the-grid) rounds the grabbed collider edge or the circle's circumference position in world space first. Custom and animation-owned colliders have no resize knobs. Rotation and a negative `Scale` hide the knobs. A panel's knobs win when an object has both components. The prefab-stage root shows only knobs that leave `Pos` alone, so a rectangular collider at the default offset shows the right, bottom and bottom-right knobs. The release sends an `Edit` for `Collider`, and also `Transform` or `Parent` when a rectangular collider's `Pos` moved, as overrides for a prefab instance.

**Camera zones.** A [`CameraZone`](camera.md#camera-zones) is outlined in violet, with its id on a label above it and its icon in its middle. The outline (within 5 pixels), the label and the icon select the zone and drag it; the area inside does not, so the objects there stay easy to pick. One selected zone has the same eight knobs, which write `CameraZone.Size`, and the move arrows at its icon. It has no rotate knob and no scale box, because a zone ignores `Rot` and `Scale`. A zone that also has art, a panel or a `Collider` keeps the gizmos of that object.

**What a camera shows.** In a room a white frame shows one game screen at the camera's zoom, with a label: the room's camera, or the camera of the one selected zone in the middle of it. A selected zone, or the room's camera while nothing is selected, also shows where the target can be on that screen:

| On the screen | Means |
| --- | --- |
| A green dashed rectangle, **Dead zone** | The camera stands still while the target moves inside it. On an axis the camera does not follow it is as large as the screen |
| An orange dotted circle, **Look-ahead** | How far the target gets from the middle while the camera looks ahead of it. It is a line for a camera that follows one axis |

The settings are those of the game: a zone's own, else the room's, else the engine's defaults. A zone with a mistake shows no camera, because the game ignores it.

**Static camera.** In a room with a [static camera](camera.md#static-camera) the white frame stands where the camera does, with a cross in its middle. After `SetRoomCameraDrag(true)` a drag of the cross moves the camera, on the snap grid and as far as its view stays inside the room, and emits `RoomCamera`.

**Gizmo size.** The sizes above are device-independent pixels, so the gizmos look the same on a high-density display. `SetGizmoScale(s)` draws and picks them `s` times as large, 1 (the default) to 3; hosts offer 1x, 2x and 3x (settings `gizmoScale`). In a world's overview, it also scales the selected room's border, resize handles and their hit area, and the labels of the rooms.

**Markers and collider outlines.** In edit mode an object with a `Transform` and no art (no sprite, panel, label, particle emitter or debug shape) is drawn as a 12 px box with a cross, so a sound emitter, a spawn point or a sensor can be seen and picked: cyan with a `SoundEmitter`, blue with a `Collider`, grey else. An object whose art is smaller on screen than 12 px gets a white 12 px box around it, the area that picks it. Sizes are device-independent pixels, so they look the same on a HiDPI display. Every `collision.Collider` is outlined in the color of its lowest layer, as the debug overlay does in play (placed with `collision.ShapeOf`, since the collision `Space` is empty while paused; custom shape kinds are not drawn). `SetColliders(false)` turns the outlines off.

**Camera.** The editor camera is reported as a `Camera{X, Y, Zoom}` event once it has stayed put for 15 ticks after a pan, zoom or frame. `SetCamera(pos, zoom)` restores it, for a shell that rebuilt the game; a room opened afterwards is not framed over it.

`Step()` runs the game for one tick, in edit mode or in a paused Play. **`Pause(true)`** holds Play still without resetting anything (the game keeps drawing, its systems and input stage do not run, and animations, particles and tweens stop with the [tool clock](dev-tools.md#the-tool-hook)) and `Pause(false)` resumes it; both emit `Mode{Play, Paused}`, and edit mode ignores them. **`Inject`** adds input for agents and tests: the keys, mouse and pad of an `Injection` are merged into what the game polls for its next `Ticks` ticks (a paused Play polls nothing, so they wait for steps); a new injection replaces the rest of the last, edit mode ignores it and `Stop` drops it. The pad is announced to the router as connected the first time and stays connected. **`Play()`** restores the game's camera and runs the game with input. It runs at the game's own resolution (`Config.Screen`), not at the size of the view, so layer effects, screen layers and the camera look as in the game; where the view has another shape, bars show beside the picture. While the document still waits for its prefabs (`Pending()`), the game stands still, and it starts as soon as they are loaded. **`Stop()`** closes the [scenes](engine.md#scenes) the game pushed during Play and opens those it popped again, deletes the entities created during Play, restores the room's objects from the document (every component, and objects the game deleted), keeps the selection, clears every tween (`Engine.Tweens().Clear()`), gives the [resources of script libraries](scripting.md#declaring-a-resource-in-a-library), the [time scale](engine.md#time) and the gravity their values from before Play, calls `Config.OnReset` and returns to the editor camera. Entities the game owned before Play (for example a hero spawned by a system) keep their Play state unless `OnReset` resets them.

**Rooms in Play.** In a room view, a game that installs a [room director](rooms.md) plays from the open room as it does on its own: the director enters the room with the objects where the text has them, open borders scroll into the next room, exits and `GoTo` lead anywhere, and the hooks of `room.Config` run (`OnUnload` not at `Stop`). `Stop` shows the open room again. Play enters the world too, so its [script](worlds.md#the-world-script) runs `Enter`, which may spawn the hero; in edit mode it never runs, and `Stop` deletes what it made. Else, in a room the hero is not placed in, the director [fetches it](rooms.md#going-to-a-room-from-code) from the world's default room, onto the first spawn point of the open room or else into its middle. The hero is the object with `RoomTraveler`; a room without one anywhere plays without it. The ids of the open room's objects name the director's entities during Play. A new text during Play still changes the objects that are there; one that is gone (picked up, or its room unloaded) stays gone until `Stop`. The game must not enter a room itself in its editor build. Without a director, with `NoExits` or with `room.Config.Scene`, and in a room the game cannot load (a drawn object without a layer), Play stays in the open room.

In a [prefab stage](#stages) the modes work the same, except that a stage has no game camera: `Play()` keeps the editor camera and `Stop()` leaves it where it is. The middle button, Space with the left button and the wheel still pan and zoom the view in Play (running or paused); selection, gizmos and drags stay off, and the grid (when shown) and axes still draw.

**Scripts.** `SetScripts(false)` turns script execution off and `SetScripts(true)` (the default) on again, in a room and in a stage, also during Play. The session passes it to the world's script runtime ([`Runtime.SetEnabled`](scripting.md#in-the-editor)), also to one installed later; without a runtime it does nothing. With scripts off, Play runs the game's systems and tweens but no behavior. `Scripts()` reports the switch; the bridge sets it from `settings.scripts`.

### Overlapping objects

Where several objects lie under the cursor, `Pick(p)` and the first click take the first in this order:

1. The objects of the current layer of a room (`SetBand`), then those of the other layers. Without a current layer, and outside a world, all objects count alike.
2. Within each, the marker icons of objects without art, because they are drawn over the picture, then the other objects.
3. Higher render layers, then lower on screen, then later in the document.

Another click on the same spot (within 4 device-independent pixels, with nothing else pressed between) selects the next object in that order, and the first again after the last. That also works where the selected object's gizmo lies under the cursor. A press with a modifier always toggles the first one.

Only what the view shows can be picked by a click or a selection box: not the objects of a layer [hidden in the editor](#worlds), whose marker icons are not drawn either, and not art on a layer the game hides (`visible`). The icons on a layer only the game hides stay and can be picked. `Select` selects any object.

### Snapping and the grid

`SetSnap(mode)` sets how a drag rounds the position it moves: the object under the cursor, an arrow of the move handle, the end point of a tween motion and the edges of a panel or rectangular collider. The rounded value is the position, not the distance moved, so an object that starts off the grid lands on it once the cursor moves (a click alone changes nothing).

| `SnapMode` | Name | Rounds to |
| --- | --- | --- |
| `SnapPixel` (the zero value, the default) | `pixel` | Whole world units. A pixel game's art sits at whole positions; fractions only blur sprites and add noise to the files. One unit, whatever the zoom |
| `SnapGrid` | `grid` | The corners of the [active grid](#worlds), shown or not |
| `SnapFree` | `free` | Nothing |

New objects (created or dropped) follow the mode only when it is `grid`: they start on the closest corner of the grid of the layer they go on (`Session.SnapNew`). In the other modes they start exactly where they were asked for.

Rooms of a world's overview do not follow the snap mode, see [Editing rooms](#editing-rooms). Keys held during the drag change the mode, and they are read on every tick, so pressing one after the button went down takes effect from then on:

| Held | Mode during the drag |
| --- | --- |
| Alt (Option) | `free`. Alt wins when Ctrl or Meta is held too |
| Ctrl or Meta (Cmd) | `grid`, or `pixel` when the mode is already `grid` |

Ctrl or Meta held when the button goes down still toggles the object in the selection, and the drag that follows snaps to the grid. Shift does not change the mode; it rounds the rotate and scale gizmos (see Rotate and scale above).

The grid is one `Grid{CellSize, Origin}` per session in world units, set with `SetGrid(g)` (`DefaultGrid`, `SquareGrid(16)`, until set; `Grid()` returns it), that `grid` mode rounds to and the lines are drawn at. Cells can be wider than high; `Origin` shifts the corners. `Grid.Snap(p, axes)` rounds the axes of `p` whose `axes` component is not 0. A [world](#worlds) uses its document's grids instead; `ActiveGrid()` returns the grid in use. `SetGridShown(shown)` shows or hides the lines without changing what `grid` mode does. Until it is called a [prefab stage](#stages) shows its grid, also in Play, and a room shows none; once shown, a room draws it in edit mode only, under the collider outlines, markers and gizmos. Every `gridMajorEvery`-th line (the 8th) is brighter, and where cells are under 4 window pixels only every 8th line is drawn (then every 64th, and so on), so a whole world on screen still shows a grid. A stage also draws the origin axes. `SetGrid` panics when a side of the cell is not greater than 0 and `SetSnap` on a mode that does not exist; a host checks its input first (the bridge answers an `error`, see the [protocol](../../design/editor-protocol.md)).

| Panic | When |
| --- | --- |
| `editor: grid cell size must be positive` | `SetGrid` with a cell side of 0 or less (or NaN) |
| `editor: unknown snap mode N` | `SetSnap` with a value that is not one of the three modes |

## Pacing

A session paces the game so an editor that sits still costs little CPU. It sets the tick rate (`ebiten.SetTPS`) by what is happening, and draws a frame only after a tick that changed the picture (it is a [`game.DrawGate`](dev-tools.md#the-tool-hook)):

| State | Tick rate (`editor.DefaultRates`) | Frames drawn |
| --- | --- | --- |
| Edit mode, a paused Play or a stage, nothing happening | `Idle`, 10 | One after each tick that changed the picture |
| The same while the user works in the view, and for `editor.ActiveFor` (500 ms) after | `Active`, 60 | One after each tick |
| An unpaused Play | The game's own rate (`ebiten.TPS()` at the first tick, so `game.Config.TPS` holds) | Every frame |
| Hidden (`SetVisible(false)`), in any mode | `Hidden`, 0: no ticks | None |

Work in the view is a mouse move, a button or key held, the wheel, a drag, or a camera that moved in an edit tick. `Session.Wake()` (safe from any goroutine) raises the rate at once, so the next tick comes within a frame, and that tick sets the rate of its state again: a wake is not work, so a host that polls the game does not keep it at the active rate. The bridge calls it for every message it receives, and in a browser `editor/host` calls it on every pointer, wheel and key event of the page, so the first click after an idle stretch is not delayed. A frame between two ticks would show the same picture, since `Draw` never reads the World and the editor camera does not blend between ticks; only the shader `Time` and animations step at the tick rate, so at the idle rate they play at 10 frames a second. A tick that changed the picture is one with work in it, one after `Session.Invalidate()` (the bridge calls it for every message but `status`, `inspect` and `screenshot`, since the session draws the selection and outlines over the frame), or one that [`Engine.FrameChanged`](dev-tools.md#the-tool-hook) reports: a room that stands still draws nothing until something moves.

`Session.SetRates(r)` sets the rates (`Rates.Check`: `Idle` and `Hidden` 0 or more, `Active` 1 or more; idle equal to active gives a fixed rate), `SetVisible` hides or shows the view (a session starts visible; showing it again counts as work), `TPS()` is the rate of the current state and `Draws()` counts the drawn frames. `Config.FixedRate` turns pacing off: the rate is never changed and every frame is drawn. A headless run (`editor/headless.Run`) sets it, since it ticks on its own clock.

A room with anything that moves on its own (a sprite clip, an animated tile, particles, an item with a shader, a post pass) changes on every tick, so it draws at the idle rate forever. `Session.SetAnimate(false)` stops that: outside Play (edit mode and a stage) the session pauses the [tool clock](dev-tools.md#the-tool-hook) (`Engine.ToolTime()`), so clips and animated tiles keep their frame, particles stand still and emit nothing, tweens stop and the shader `Time` stays, and an idle view draws no frames. Play animates, except while it is paused: `Session.Pause` pauses the tool clock too, and `Session.Step` runs it for one tick. A session starts with `Animate()` true; the bridge sets it from `settings.animate`.

## Bridge

`editor/bridge` puts the [JSON protocol](../../design/editor-protocol.md#protocol) in front of a session for a host such as Weakpixel Studio. `bridge.New(cfg, transport)` returns a `*Bridge` (it embeds the `*Session`; set it as `Config.Tool`); `Receive(msg)` queues a message from any goroutine. In a browser, `bridge.ConnectHost(cfg)` connects to the page's host script and returns false when there is none, so a game falls back to a plain session.

## Making a game editable

A host such as Weakpixel Studio builds the main package of a Go game with `GOOS=js GOARCH=wasm` and `-tags editor`, and runs it in its view. The game does not wire the editor in itself: `editor/host` is the entry of the editor build. The game describes itself with a `host.Game` and a `main` that exists only under the `editor` tag; its normal `main` (`//go:build !editor`) is not compiled in.

```go
//go:build editor

package main

func main() {
	err := host.Run(host.Game{
		FS:     diskAssets,              // the game's own assets (a folder on disk, in-memory extras); no embed
		World:  "forest/forest.world.json#start", // opened when there is no host
		Config: func(fsys fs.FS) (game.Config, error) { /* library.Open(fsys), resolution, ... */ },
		Setup:  func(e *game.Engine) { /* AddRunner ... */ },
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

| `host.Game` field | Does |
| --- | --- |
| `FS` | The game's own assets: a folder on disk (`os.DirFS`) or in-memory extras. An editor build embeds nothing (embedding stays a feature of the game's normal build). In a host the project's files are read first (over HTTP, so a saved file reloads in place) and these fill in what the project lacks; without one they are the assets. Directories are listed from the host's listing endpoint (`weakpixelHost.assetList`, see [tool-shell.md](../../design/tool-shell.md)) plus these files, because HTTP cannot list them; an editor page loads assets on demand (`game.Config.AssetsOnDemand`). |
| `Config` | The engine config over the FS the host built. The host sets `Tool`. |
| `Setup` | Adds the game's systems to the engine. World stage only. A game with scripts calls `script.Install` here; when it does not, the bridge installs scripts on its first tick, so behaviors load and show their parameters in every stage ([scripting](scripting.md#in-the-editor)). |
| `World` | The world, with `#<room>` for one room of it, opened when there is no host (`go run -tags editor .`), and the default first file. |

`host.Run` connects the bridge (a plain `editor.Session` without a host), builds the FS, creates the engine and opens the file. A host sends the document after the game's `ready`; without one `host.Run` reads `Game.World` from the FS. `host.Build` does the same without running the window, for tests. The `editor.go` that `wpix new --go` writes is the reference.

### Stages

The host tells the page which stage to run (`globalThis.weakpixelHost.stage`) and which file to open first (`path`), and reloads the page when the stage changes, because Ebiten runs one game per process. Switching between two rooms, or two prefabs, stays in the page.

| Stage | Files | Runs |
| --- | --- | --- |
| `world` (the default) | `*.world.json` | `Game.Setup`. The session spawns the [world](#worlds) itself. The editor fills the host view instead of letterboxing to the game's configured resolution. The game starts paused; Play runs the game's systems. |
| `prefab` | `*.prefab.json` | The engine's own stages only: no `Setup`, no rooms, no camera rig. The prefab sits on a dark background with a [grid](#snapping-and-the-grid) of 16 world units (until the host sets another) and red and green axes at the origin. Animations and particles preview. Play, Pause, Step and Stop work as in a room ([modes](#modes)): Play runs the engine's systems (input, `TweenMotion` and tweens, the follow camera), those of `Game.Prefab` and the prefab's script behaviors on the prefab alone, and Stop puts it back as written. There is no physics unless `Game.Prefab` adds it, so nothing falls. The host installs scripts with the default `script.Config` and adds `script.Behaviors` to `StageSimulate` after `Game.Prefab`, unless `Game.Prefab` installed scripts itself. A host opens it in the engine-only `wpix-editor` build, not in the game's: a component only a GOD file of the project names is built from its schema (see [prefabs without the game's build](#prefabs-without-the-games-build)). A game can supply [its own `wpix-editor`](#a-games-own-wpix-editor) that adds systems here. |

#### The root of a prefab

The first object of a prefab is its root, and its `Transform.Pos` stays where it is in the stage: the move arrows are not drawn, and dragging it does nothing. The position is the anchor an instance is placed at: a room writes its own position, and `Spawn` takes one, so moving the root in the stage would only shift the whole group and the place an [absolute](hierarchy.md#absolute-children) part starts from. Move the other objects, or change a sprite's `Origin`, to change the layout. Rotating and scaling the root still work, because an instance keeps them as defaults. A drag of a selection that includes the root moves the other objects only, and an object attached to it reports its `Parent` `Local`.

A prefab whose root is not at the origin opens as it is: the stage applies it and does not warn, and the prefab keeps spawning offset by that position when code spawns it without a `Transform`. A host can show the offset and move the root back with an ordinary document edit.

#### Prefabs without the game's build

A prefab's stage runs none of the game's code, so a host builds it from the engine's `tools/wpix-editor` (wasm) instead of the game, and a change in the game's Go code does not rebuild it. The host passes the project's GOD files to the page (`weakpixelHost.god`). A component that only a GOD file names, such as a game's own `game.Armor`, is a **schema component** there: the stage builds a Go type from its GOD schema ([schema components](../god/game-object-definition.md#extra-components)) and puts it into the world, so a tween of one of its fields, a script and a feature's `Has` check see it. Its `Vec2` and `Color` fields are the engine's types. No code of the game runs on it, so it draws nothing of its own, and the file text stays the host's: the inspector shows and edits it from its schema. A schema that has no Go form makes the component **data only**, reported as an error: checked against its schema, kept and edited in the file, not in the world. A component key in no GOD file is still an error. Rooms keep the game's own build, which runs its systems; a component of another module that it does not link is a schema component there too.

To keep every such component data only, set `DataOnly` in `host.Game` (or `app.Extension` for [a game's own `wpix-editor`](#a-games-own-wpix-editor)).

#### A game's own wpix-editor

When schema components are not enough, because a prefab should hold the game's own Go types or run the game's edit mode systems or drawing, the game builds its own `wpix-editor`: a `main` package that imports the game's packages and calls `app.Main` (package `github.com/weakpixel/engine/editor/app`) with an `app.Extension`.
It is the engine's `wpix-editor` (every tool and the prefab stage) plus what the `Extension` adds:

```go
//go:build js && wasm

// Command tools is the project's own wpix-editor.
package main

import (
	"github.com/weakpixel/engine/editor/app"

	"example.com/mygame/spin"
)

func main() { app.Main(app.Extension{Prefab: spin.Install}) }
```

Name its folder in [`.weakpixel.json`](../project-file.md) as `editor.tools` (for example `"tools": "./editor/tools"`), and the hosts build it to WebAssembly instead of the engine's `wpix-editor` for the tools and the prefab stage.
`app.Main` exists only in the js/wasm build; `app.Extension` builds everywhere.

| `Extension` field | Does |
| --- | --- |
| `Prefab func(e *game.Engine)` | Adds systems and state to the prefab stage's engine after it exists, like `Game.Setup` in the world stage. Its systems run in the stage's Play and Step; those that are a `game.EditRunner` run in edit mode too. A game with its own script bindings calls `script.Install` here and adds its behaviors runner; the host then installs none. Nil adds nothing. |
| `DataOnly bool` | Keeps the components of GOD files that the build does not link data only instead of building them from their schemas (`host.Game.DataOnly`). |

`host.Game` has the same `Prefab` hook, so the game's editor build and its own `wpix-editor` can share one function; `host.Build` calls it in the prefab stage only.
The game's packages are linked, so their components are their Go types there; the GOD files of the page still register any component the build does not link.
The tools ignore the `Extension`.
The build depends on the game's code, so a host rebuilds it when the game's Go files change, where the engine's `wpix-editor` depends on the engine version only.
Leave `editor.tools` out unless the prefab stage needs the game's code: the engine's build opens every prefab.

## wpix-editor

`wpix-editor` opens one file in a window and shows its tool's panel in two columns over the viewport. The file name picks the kind, and every kind has one tool: a kind that can be edited opens its editor, any other kind opens its preview. There are no modes and no tool names on the command line. The design is in [tool-shell.md](../../design/tool-shell.md).

```sh
go tool wpix-editor assets/player/idle.png
go tool wpix-editor assets/player/player.atlas.json
go tool wpix-editor assets/global/fonts/ui.ttf
go tool wpix-editor assets/player/player.anim.json
go tool wpix-editor --sheet assets/player/player.aseprite.json assets/player/new.anim.json
go tool wpix-editor assets/gfx/tiles.tsj
go tool wpix-editor assets/global/fx/sparks.fx.json
go tool wpix-editor assets/talk/kip.voice.json
go tool wpix-editor help
```

`--sheet <export>` is only for a new `.anim.json`; on any other file it is a usage error. `go tool wpix-editor --help` lists the kinds. Usage errors (no file, two files, a file of no kind, a flag for the wrong kind) exit with 2, other failures with 1.

With `WPIX_BRIDGE` set, a native program drives it instead of a person: it connects to the host, sends the tool's controls and takes values and commands over the [tool protocol](../../design/tool-protocol.md), and a document tool edits through the host, which owns the file and so must find it: a missing file is an error, and there is no starter. The window shows unless `WPIX_HEADLESS=1`. The tool ends when the host closes the connection. The [MCP server](../tools.md#tools) is such a host; the variables are in [dev-tools](dev-tools.md#host-variables).

A Go project made by `wpix new --go` has the tool. For an existing one, add it once:

```sh
go get -tool github.com/weakpixel/engine/tools/wpix-editor
```

| File | Opens | Shows |
| --- | --- | --- |
| `*.anim.json` | [Editor](#the-anim-tool) | The [animation definition](animation.md#animation-definition-animjson) on its sheet: play a clip, draw and edit the pivot, body and hit and hurt boxes, and edit the rest of the format in the panel |
| `*.fx.json` | [Editor](#the-fx-tool) | A [particle effect](particles.md#authoring) with presets, image and shader pickers and the fields that matter |
| `.png`, `.jpg`, `.jpeg` | [Preview](#previews) | The texture on a grid, with its size, the pixel under the mouse and the grid cell under the mouse |
| `*.atlas.json` | [Preview](#previews) | The atlas's frames over its texture, with their indices and names |
| `.ttf`, `.otf` | [Preview](#previews) | A font as the engine draws it, at the sizes the project uses |
| `.kage` | Preview | A [shader](shaders.md) drawn on a texture, with a control per `+shader:param` marker |
| `.tmj`, `.tmx`, `.tsj`, `.tsx` | [Preview](#previews) | A Tiled [map](tiled.md#previewing-a-tiled-map) or [tileset](tiled.md) |
| `*.aseprite.json`, `*.ase.json` | Preview | An Aseprite export's clips with the sheet's own timing, in the [anim tool's](#the-anim-tool) layout, read-only (the format belongs to Aseprite) |
| `.wav`, `.ogg`, `.mp3` | Preview, with sound | A sound or music file as the engine loads it: its waveform with a playhead, Play or Pause (Enter), a position slider, Loop and Volume, and its format, length and size. Nothing plays until you press Play, and opening, switching to or reloading a file never starts it |
| `*.voice.json`, `*.dialogue.json` | Preview, with sound | A [voice](speech.md#previewing-voices-and-dialogues) says a line you type in the panel, with the piano roll of its notes; a dialogue plays in a box line by line. Edit them in the Voice Editor |

Suffixes match in any case. **Files named only `.json` or `.xml`.** The suffix is the preferred way and always wins: a file with a suffix of the table opens as that kind without being read. An imported file often keeps the generic name its tool gave it, so a file whose name ends in `.json` or `.xml` and matches no suffix above is read, and its content gives the kind: a Tiled map or tileset, an Aseprite export (its `meta.app` names Aseprite) a TexturePacker atlas or a Starling/ShoeBox `TextureAtlas` XML opens in the atlas preview, and a Tiled map or tileset in XML (TMX or TSX content) opens like one in JSON. A file of no known format is refused like any unknown name. No other suffix is read: an unknown suffix such as `.dat`, a name without extension and the well-defined suffixes (`.tmj`, `.tsx`, `.png`, ...) are decided by the name. The engine's own formats (`*.anim.json`, `*.fx.json`, `*.prefab.json`, `*.world.json`, `*.voice.json`, `*.dialogue.json`) and `.kage` need their suffix. Rename an imported file to its suffix to keep it out of this check; the [asset library](asset-library.md) never reads content, so a plain `.json` is not grouped or preloaded by its package.

**New files.** A file of an edited kind that does not exist yet opens as an unsaved document, and Ctrl/Cmd+S creates it: a `.fx.json` starts from the default effect (its built-in sprite is copied next to it as `<name>.png` on the first save), and a `.anim.json` needs `--sheet <export>`. Without the flag a missing definition is an error that names it. A missing file of any other kind is an error.

**Sound.** Only a window that opens an audio file, a voice or a dialogue starts the sound. The audio preview plays through its own player, not through the mixer, so bus volumes do not apply; Volume in the panel only changes the preview. Without an audio device it still opens and keeps time, silently.

The asset root is `assets.root` of the [`.weakpixel.json`](../project-file.md) found from the file's folder, or the file's folder without one; a file outside the root is an error. The file's asset key is its path relative to the root. A PNG saved while the tool is open reloads.

| Input | Does |
| --- | --- |
| Middle mouse drag, or Space with left drag | Pan (the same in the level editor) |
| Mouse wheel | Zoom around the cursor (1/16 to 64): 10% per notch, eased over a few ticks |
| `F` | Frame the content (the panel's Fit) |
| `1` | Zoom 1 |
| `Tab` | Hide or show both panels |
| Ctrl or Cmd with `Z`, `Shift+Z` or `Y`, `S` | Undo, redo and save, for tools that edit a file |

Play and step are F5/F10 in the level editor and `Enter`/`.` in the tools on purpose.

The panels lie over the viewport, which fills the window: the left one holds the View section and the lists you pick content from, the right one the properties of what is selected (and the status line). The left panel is left out in a window narrower than 800 pixels; its sections then join the right one. Fit frames the content in the free area between the panels; with the panels hidden (`Tab`) it uses the whole window. The View section holds the grid (on or off, cell size, offset), the background, the zoom, and the Fit and 1:1 buttons. Zoomed out so far that cells would be under 4 pixels, the grid shows every eighth line (every 64th, and so on), so a large map or world still has one. Mouse and keys go to a panel while the cursor is over it or a text field has focus. In a host that shows the panel in a view of its own, it stays one column.

### Previews

The preview (the `view` tool) shows every kind that is not edited, with the engine's own loaders, so it needs no game code and works while the game does not compile.

- **Atlas.** A `*.atlas.json` or a tileset: the texture with every frame outlined, labelled with its index and name (the Labels dropdown on the left picks index, name, both or none; small frames are labelled only when hovered). The left Frames list picks a frame like a click on it does (a click on the selected entry clears the selection). The panel describes the frame under the mouse: its rect in the texture, untrimmed size, trim offset and pivot. A click selects a frame and keeps it described; a click on nothing clears it. Where frames overlap, the smaller one is picked.
- **Map.** The map as the world it [converts to](tiled.md#previewing-a-tiled-map). The left panel holds the layer toggles, the Names switch and what the conversion left out; the Object section on the right describes the selected object, else the one under the mouse.
- **Font.** Sample text at the sizes the project uses: the view scans the `*.world.json` and `*.prefab.json` files of the asset root for `fonts/ui.ttf#16` style keys of the opened font (at most 300 files), or shows 12, 16, 24 and 32 px when there are none. The panel changes the sample text and adds one more size to compare, and lists each size's line height. The text is drawn with the face a `gfx.Label` uses, in black or white to suit the background.

### The fx tool

`go tool wpix-editor <name>.fx.json` with a file that does not exist yet opens the default smoke effect, already playing; Ctrl/Cmd+S writes it and the built-in sprite as `<name>.png` next to it, so the saved effect never names a built-in image. In a browser host a new effect opens untitled, and **Save as** writes `global/fx/<name>.fx.json` (and the sprite) and continues on the new file; Ctrl/Cmd+Z undoes edits before and after saving. With an existing `*.fx.json` file it edits that effect and writes the whole file in the canonical form ([effect file](particles.md#the-effect-file)). The effect is placed in a room with a `ParticleEmitter` component; layer and seed belong to that component and are not edited here.

| Input | Does |
| --- | --- |
| Click in the viewport | Burst: the cycle starts again |
| Drag the cross, double click it | Move the emitter (to try `Local`); put it back at the origin. The position is never written. The cross, its 12 pixel grab reach and the direction cone follow the host's [Gizmo size](#modes) (`view.gizmo-scale`) |
| `Enter`, `.`, `R` | Play and pause, step one tick, restart (also in the panel) |

The left panel has Emitters (the list of emitters with a Mute and a Solo checkbox in each row, Duplicate, Delete, Up and Down for the selected one, Add, Reset), Preview (play, step, speed 0.1× to 2×, scrub, overlays, checker and image backgrounds) and View. The right panel has Effect (preset and Apply preset, Keep image and shader, the live particle count, Restart), Emitter (the selected emitter's name and layer), Look (image, shader and its parameters, blend, layer, color, change over life, scale, fades), Emission, Shape, Motion (angles in degrees, the direction a -180..180 slider, min/max pairs that never cross, drag never below 0), Advanced (seed, Local), Save as and Problems. A field appears only when it acts: Loop needs a Duration, the radius a circle (radius, width and height are 0..256 pixel sliders). A typed number is kept inside the field's bounds. Choosing a preset only picks it; Apply preset replaces the whole effect in one undoable edit: every other emitter is removed. A single-emitter preset keeps the shader and a project image you picked on the selected emitter; a preset marked "(N emitters)" brings its own. The Emitters section's Reset removes all emitters and starts over with one default emitter. Mute and Solo change only the preview, never the file: Solo plays that emitter alone, even a muted one, until it is cleared, and at most one emitter is soloed. The Empty preset is one plain white dot emitter to build an effect from. The shader picker also offers built-in shaders: Burn (`fx-builtin/burn.kage`) burns particles away along a glowing edge instead of fading them; the tint's alpha is the part not burned yet, so let it run from opaque to transparent over the life (the Burning scraps preset shows it). Save as copies a built-in shader next to the effect like a built-in image. The shader's parameters are labelled sliders, toggles and colors when its source has [`+shader:param` markers](shaders.md#parameter-markers) and four plain numbers otherwise.

### The anim tool

`go tool wpix-editor <file>.anim.json` plays the clips of the definition's sheet. An Aseprite export named `<name>.aseprite.json` or `<name>.ase.json` opens in the preview in the same layout, **read-only**: the clips play with the sheet's own timing, and the panel offers no editing; make a definition of it with `--sheet` (below) to add pivot and boxes. Boxes are drawn relative to the pivot, which is the origin of the view; coordinates are whole pixels. To start a definition from an Aseprite export, give a file that does not exist and the export: `wpix-editor --sheet player.aseprite.json player.anim.json` (the same starter as `wpix anim create`; Ctrl/Cmd+S creates the file).

| Key | Does |
| --- | --- |
| `S`, `P`, `H`, `U`, `B` | Select, pivot, hit box, hurt box, body tool (also the panel's Tool list) |
| Click, drag (select) | Pick the topmost box of the frame, move it; the eight handles resize it |
| Click-drag (hit, hurt, body) | Draw a box. A hit or hurt box drawn on frame n covers frame n only |
| Click or drag (pivot) | Place the pivot of the clip (its own, if it has one) or of the file |
| `Delete`, `Backspace` | Delete the selected box |
| `Alt`+arrow keys (`Shift`: 8) | Nudge the selected box by 1 pixel |
| `Enter`, `,` `.` | Play and pause, previous and next frame |
| `[` `]`, Up and Down | Previous and next clip |
| Left and Right | Previous and next frame (as `,` `.`) |
| `X` | Flip H preview |

The left panel has Playback (the clip list, play, frame, flip, tool), the Boxes list and View; the right panel has File (default clip, pivot, body), Clip (loop, fps, speed, own pivot, the duration of the shown frame), Box (the selected box's kind, id, frame range and rect, Copy to this frame, Extend to this frame, Delete; shown only with a box selected) and Problems: the errors and warnings of `wpix anim validate` (its info notes need no change and are left out). A box needs a pivot, so the first box tool use without one asks for it. A document that does not parse (an edit in a text editor, say) stays on screen dimmed and is never overwritten.

## Copy and paste

`CopyObjects(ids...)` returns a `Clip` of the objects and of what is attached to them, and `PasteObjects(clip)` returns the records of new objects made from it, for the shell to append to the document as one change. `DuplicateObjects(ids...)` does both at once.

- **Where a paste goes:** the object closest to the middle of the copied ones goes to the mouse, or to the middle of the view while the mouse is outside, rounded by the [snap mode](#snapping-and-the-grid) without held keys. The others keep their distance to it. Where an object like it is already, the paste goes one grid cell further. A duplicate goes one grid cell right and down of the originals.
- **Another file:** a clip works in every room and prefab of the game. In a prefab the objects are attached to the root; in a world they keep their layer when the world has it, else they go on `DefaultBand()`.
- **References:** entity fields and parents among the copied objects name the copies. One to another object stays in the file the clip is from, and is null elsewhere.
- **Prefab instances** are copied with their overrides; a part copies its whole instance.

All three return an error during Play and before a document is open, and the last two in a world's overview.

**Rooms.** In a world's overview `PasteRooms(ids...)` returns a `RoomCopy{Room, ID, Position}` for each room, with the middle of the group at the mouse, and `DuplicateRooms(ids...)` puts the copies right of the originals. Both round to the overview's grid, take the closest place where no copy is over another room, and keep the distance between the copies. The shell writes them as one change with `worldedit.DuplicateRooms` (or `hostedit.Apply`). The session outlines the copies until the next text and selects them when that text has them. Several copies are selected only after `SetRoomMultiSelect(true)`.

**A menu at the mouse.** A right click in edit mode emits `ContextMenu{X, Y}` when the button is released, with the position in window pixels. The click selects the object or room under it first, unless it is selected already, and on empty space it clears the selection. With a tile tool on, the right button takes tiles instead. `PasteObjectsAt(clip, p)` and `PasteRoomsAt(p, ids...)` paste at a world position, such as `WindowToWorld` of that click.

## Events

`Config.Events` gets, synchronously:

| Event | When |
| --- | --- |
| `Edit{ID, Component, JSON, Override}` | A drag ended. `JSON` is the whole component as the document holds it (asset keys, entity ids); the session already counts it as applied, so sending the edited document back changes nothing. For a prefab instance `Override` is set and `JSON` is the component's override (`{}`: none). |
| `Applied{Err}` | A document was applied (or rejected) later than `Open`/`Apply` returned: after the prefabs it waited for loaded, or after a prefab it uses changed. |
| `Selection{IDs}` | The selection changed by mouse or by `Apply` (deleted objects drop out). Not sent for `Select`. |
| `ContextMenu{X, Y}` | A right click in edit mode, see [Copy and paste](#copy-and-paste). |
| `Mode{Play, Paused}` | Play or Stop, or Play paused or resumed. |
| `Camera{X, Y, Zoom}` | The editor camera settled after moving (see Modes). |
| `RoomMove{Room, X, Y}` | A room of a world's overview was dragged: the room's new `position`. Counted as applied. |
| `RoomsMove{Moves}` | Several selected rooms were dragged together: a `RoomMove` for each, to write as one change. Counted as applied. |
| `RoomSelection{Room, Rooms}` | The rooms selected in the overview changed. `Room` is `""` for none and for several, `Rooms` lists them all. |
| `RoomCreate{Room, Position, Size}` | A create drag ended: add this room to the world's `rooms`. |
| `RoomResize{Room, Position, Size, Layers, Edits}` | A resize drag ended: the room's new rectangle and the shifts that keep its content in place. Counted as applied. |
| `RoomCamera{Room, At}` | The static camera of the open room was dragged: the room's new `camera.anchor`. Counted as applied. |
| `RoomToolChange{Tool}` | The session put the room tool back to `select` after a create. |
| `Tiles{Room, Layer, Cells}` | A paint stroke ended inside the layer's rectangle; each `TileCell` is an index into `tiles` and its value. |
| `TileLayerResize{Room, Layer, CellOrigin, Width, Height, Tiles}` | A paint stroke ended past the layer's rectangle: the layer's new extent and whole `tiles` array. |
| `BrushChange{Brush}` | A key or the right button changed the tile brush: the shell shows it and sends its next brush from it. |
