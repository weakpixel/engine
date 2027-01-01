# Editor edits: protocol message or text edit

How a change to a document reaches its text, for every host of the level editor (Studio, the MCP server, tests).
The messages are in [editor-protocol.md](editor-protocol.md) and [editor-world-protocol.md](editor-world-protocol.md); the world text functions are in [worlds.md](../guide/engine/worlds.md#editing-the-text).

## The rule

The host owns every document's text and its undo.
The game applies whatever text it gets (`document`).
Two things decide how an edit reaches the text:

1. **Where the edit starts decides the path.**
   An edit that starts in the viewport (a drag, a paint stroke, a drop, a click on the canvas) is a **protocol message** from the game, because only the game knows the values: the cursor in world space, snapping, picking, prefab overrides, the live preview.
   An edit that starts in a panel, a menu, an inspector or a tool (the values are typed or picked from lists the host has) is a **direct text edit** by the host, with no message.
   It keeps working while the game build compiles, fails or reloads, and it needs no round trip.
2. **The change to the text is always engine code that hosts call.**
   It is a function with the standard library, `jsonedit` and the package of the file format (`worldmap/worldfile`, `tiled`) as its only imports: text in, text out, minimal splices, never an invalid document.
   A protocol message maps one to one onto such a function, and the host applies the message with one call.
   Studio never works out where a value goes in the file.

One user action is one text change and one undo step.
A gesture that changes several places (a resize that shifts the content) is one message with everything in it, never a move followed by edits.
The game counts its own message as applied, so the echoed `document` changes nothing and spawns nothing again.

After the host accepts the new world text, the engine compares the old and new
documents with `support/worldchange`. Formatting and metadata are reusable;
tile cells reload through `SetWorldData`; object edits reapply the open room's
objects; room moves move overview maps (and replace the open room map so its
collision world follows); layer topology, render-band changes such as
visibility/Y-sort, and room layer geometry replace maps. Layer and room effect
values update in place. This classification is shared by editor sync, engine
world hot reload, and MCP commit results; it does not change the host protocol.
A room that does not decode counts as changed in every part, so an invalid
room blocks no edit, and the edit that repairs it spawns it again.

The same MCP commit boundary also uses `support/assetchange` for prefab,
animation-definition and particle-effect documents. These results describe
references, topology, geometry, playback, visual/simulation fields and live
particle restart fields. They are diagnostics and synchronization vocabulary:
prefab reload still affects future spawns, animation playback keeps its
existing runtime policy, and particle lanes restart only for their existing
cycle-key changes.

## What exists

| Edit | Starts in | Path | Text function |
| --- | --- | --- | --- |
| Drag the cross of a static camera | The room view | Message `roomCamera` | `worldedit.SetRoomCameraAnchor` |
| Drag one or several rooms, create a room, resize a room | The overview | Message `roomMove`, `roomsMove`, `roomCreate`, `roomResize` | `worldedit.MoveRoom`, `MoveRooms`, `CreateRoom`, `ResizeRoom` |
| Paint tiles | A room view | Message `tiles`, `tileLayerResize` | `worldedit.SetTiles`, `ResizeTileLayer` |
| Paste or duplicate rooms | The overview | Message `roomsCopy` | `worldedit.DuplicateRooms` |
| Drag an object, drop or create one, set an asset field | A room view | Message `edit`, `create`, `field` with a `room` | `worldedit.SetObjectComponent`, `AddObject`, `SetObjectField` |
| Paste or duplicate objects | A room view | Message `createAll` with a `room` | `worldedit.AddObjects` |
| Add, duplicate, delete, rename, reorder or change a layer | A layer panel | Direct text edit | `worldedit.CreateLayer`, `DuplicateLayer`, `DeleteLayer`, `RenameLayer`, `MoveLayer`, `SetLayer` |
| Put an object on another layer | An inspector | Direct text edit | `worldedit.SetObjectLayer` |
| Edit a room's objects with the document edits (delete, rename, duplicate, parent, features, prefabs, components) | A panel or inspector in a room view | Direct text edit | `worldedit.EditRoom` around the host's document edit; `RoomText` to read |
| Set or remove a room's own effect of a layer | A layer panel in a room view | Direct text edit | `worldedit.SetRoomEffect`, `ClearRoomEffects`, `RemoveLayerEffect` |
| Set or clear a room's picture of an image layer, clear a room's tiles of a layer | A layer panel in a room view | Direct text edit | `worldedit.SetRoomImage`, `ClearRoomLayer` |
| Add, remove or rename a tileset | A tileset panel | Direct text edit | `worldedit.AddTileset`, `RemoveTileset`, `RenameTileset` |
| Rename, delete, duplicate or name a room, pick the default room | A rooms panel | Direct text edit | `worldedit.RenameRoom`, `DeleteRoom`, `DeleteRooms`, `DuplicateRoom`, `SetRoomName`, `SetDefaultRoom` |
| Set the world grid, a layer grid or the default layer | A world settings panel | Direct text edit | `worldedit.SetWorldGrid`, `SetLayerGrid`, `SetDefaultLayer` |
| Set, remove or rename a custom property of a tileset's tile | A properties panel beside the tileset preview | Direct text edit of the `.tsj` or `.tsx` | `tilesetedit.SetTileProp`, `RemoveTileProp`, `RenameTileProp` (`tiled/tilesetedit`) |
| Change a tileset's image, grid, settings or own properties, or a tile's class | A properties panel beside the tileset preview | Direct text edit of the `.tsj` or `.tsx` | `tilesetedit.SetImage`, `SetGrid`, `SetSettings`, `SetProp`, `RemoveProp`, `RenameProp`, `SetTileClass` |
| Create a world | A menu | A new file | `worldfile.New` |
| Create a tileset for an image | A menu | A new file | `tilesetedit.New` |

`hostedit.Apply(text, message)` in `editor/bridge/hostedit` applies any of the messages in the first four rows to the text, so a host has one call for all of them.
The bridge's tests use it as their host (`TestWorldRoundTrip`): the message, applied and sent back as a `document`, must change nothing more.

## Why

- **A message needs the game.**
  A panel edit sent through the game stops working when the game does not run, and it adds a round trip to every click.
  `objectLayer` was such a message: no host message could trigger it, so a host had to write the layer itself, and the message was removed.
- **Text logic in the host splits the truth.**
  When each host works out its own paths, a resize writes different files in Studio and in the MCP server.
  One tested function per edit gives every host the same result, and a host's job shrinks to "call it and push the result on the undo stack".
- **One call is one undo step.**
  A function that returns the whole new text lets the host keep one history of whole texts, whatever the edit touched.

## Adding an edit

1. Decide the path with the rule above.
2. Write the text function in `worldmap/worldedit` (or the package of the document kind) with its payload types, and test the valid result, the formatting kept and the errors.
3. For a message, add the `hostedit` case, the event, the bridge message and its capability, a round-trip test, and the row in the protocol page.
4. For a panel edit, add an MCP tool when an agent would use it, and check that the level editor picks the change up from `document` alone; where it caches something (the room maps cache their layers), make it respawn.

The skill `editor-edits` walks through these steps.
