// Package worldfile reads the native world document (*.world.json): a
// world's draw layers, tilesets and rooms.
//
// [Decode] reads the world and keeps each room as raw JSON; [File.Room]
// decodes one room when it is needed, so loading one room of a large world
// does not decode the others. [Validate] checks a whole document.
//
// Bad documents are errors, never panics. Every problem is collected with
// errors.Join and starts with its JSON path, rooms and layers named by id:
//
//	rooms[start].objects[hero].layer: unknown layer "actor"
//
// The package uses the standard library only (enforced by internal/deps):
// the engine runtime, the tools and editor hosts all read the format. The
// format is described in doc/guide/engine/worlds.md.
package worldfile
