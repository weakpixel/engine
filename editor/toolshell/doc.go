// Package toolshell is the shell the wpix-editor tools run on: a
// [game.Tool] on an engine with no game systems, so assets load through the
// engine's asset server and the content is drawn by the engine's renderer.
// The shell owns the viewport (pan, zoom, grid), the tool's [State] and,
// for document tools, the document.
//
// A tool describes its controls as data ([State]: groups of semantic
// [Control] values) and never draws widgets itself. Two renderers show the
// same state: the debugui renderer of package debugpanel in the native
// window, and a host such as Studio, which receives the state as JSON over
// the tool protocol, sets values and invokes actions. The shell validates
// every set and invoke against the current state before the tool sees it.
// Document tools edit text through [Document]: a file on disk with its own
// undo natively, the host's document in a host.
//
// The package imports neither debugui nor the editor host, so the wasm build
// needs no go.sum entries beyond the engine's. See doc/design/tool-protocol.md
// for the protocol and doc/design/tool-shell.md for the shell.
package toolshell
