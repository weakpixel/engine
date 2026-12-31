# Copy, paste and duplicate

How objects of a room or a prefab are copied, for every host of the level editor.
The code is `editor/clipboard.go` and `editor/bridge/clipboard.go`; tiles have their own commands ([painting](editor-world-protocol.md#painting)).

## Messages

They are behind the capability `edit.clipboard`.

| Direction | Type | Fields | Meaning |
| --- | --- | --- | --- |
| host → game | `copy` | `ids` | Copy these objects and what is attached to them. Answered with `copied`; ids that name no object send nothing. |
| game → host | `copied` | `ids`, `clip` | The host keeps `clip`, an opaque value, and sends it back to paste it. `ids` are the document's objects in it: a cut is a copy after which the host deletes them. |
| host → game | `paste` | `clip` | Make new objects of the clip at the mouse. Answered with `createAll` or `error`. |
| host → game | `duplicate` | `ids` | Make copies one grid cell right and down of the originals, without touching the host's clip. Answered as `paste` is. |
| game → host | `createAll` | `room?`, `objects` | Append these objects to the document, in a world to the objects of `room`, as one change (`worldedit.AddObjects`). A host selects them. |

During Play and in a world's overview the answer is `error`.

## Decisions

- **The game makes the copy and the new records.**
  Only it knows world positions, the mouse, the snap mode and which component fields name an object.
- **The host keeps the clip.**
  It outlives the open file, so a paste works in another room, world or prefab, and after the game's build was loaded again.
  The clip holds the records as text, so later changes of the originals do not reach it.
- **The object closest to the middle goes to the mouse,** rounded by the snap mode, and the others keep their distance to it.
  Rounding each would change the group.
  With the mouse outside the view it goes to the middle of the view.
- **Held keys do not change the snap mode of a paste.**
  Ctrl or Cmd is down for the paste itself and would always switch to the grid.
- **A paste never hides an object like it.**
  Where one is already, it goes one grid cell further, so pasting twice without moving the mouse shows two objects.
- **References follow the copies.**
  A reference to an object outside the clip stays in the same file while that object exists, and becomes null elsewhere: an equal id in another room is another object.
- **Attached objects** come along with their parent, as they go with it on Delete.
  One copied without its parent stays attached in the same file; elsewhere it stands alone where it was, turned and scaled as it was.
- **A part of a prefab instance** copies its instance, since it cannot stand alone.
- **A paste into a prefab** attaches the objects to its root, and is refused as a whole when it would make a prefab cycle or a prefab is missing.
- **Layers:** an object keeps its layer when the world has an objects layer of that id, else it goes to the current one.
- **Ids** count on: `crate` and `crate-2` become the next free `crate-<n>`.
  Ids of a paste stay taken until a text has them, so two quick pastes do not collide.
