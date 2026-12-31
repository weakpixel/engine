// Package worldedit changes the text of a native world document
// (*.world.json): text in, text out.
//
// A host (Studio, the MCP server, a test) owns the document's text and its
// undo. Each function here is one edit: it takes the whole world text and
// returns the whole new text, or an error and no text. The result differs
// from the input only where the edit needs it (the changes are
// [jsonedit] splices, so indentation, key order and every other byte stay),
// and it always validates ([worldfile.Validate]); an input that is not a
// valid world is refused. One call is one change, so a host makes one undo
// step of it.
//
// There are two groups of functions:
//
//   - panel edits, which no editor message triggers: the world's layers
//     ([CreateLayer], [RenameLayer], [MoveLayer], [SetLayer],
//     [DeleteLayer], [SetObjectLayer]), a room's objects through the
//     host's document edits ([RoomText], [EditRoom]), a room's content of a
//     layer ([SetRoomImage], [ClearRoomLayer]) and its own effect of a
//     layer ([SetRoomEffect], [ClearRoomEffects], [RemoveLayerEffect]), tilesets ([AddTileset],
//     [RemoveTileset], [RenameTileset]), rooms ([RenameRoom],
//     [DeleteRoom], [DeleteRooms], [DuplicateRoom], [SetRoomName], [SetDefaultRoom]) and
//     the editor block ([SetWorldGrid], [SetLayerGrid], [SetDefaultLayer]);
//   - the text side of the world messages the level editor's game sends
//     ([MoveRoom], [MoveRooms], [CreateRoom], [ResizeRoom], [SetTiles],
//     [ResizeTileLayer], [SetObjectComponent], [AddObject]); the editor's
//     events carry the same payload types.
//
// The package imports the standard library, worldmap/worldfile and jsonedit
// only, so it runs without Ebiten. Errors start with "worldedit: ".
package worldedit
