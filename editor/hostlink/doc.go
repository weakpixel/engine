// Package hostlink is what a game or tool that runs under an editor host
// shares with that host, whichever protocol it speaks: the protocol version,
// the transport interface, the connection to the host page of a browser
// build, and the settings the host passes (stage, first file, whether it is
// untitled, asset root, file index). In a browser the settings come from
// globalThis.weakpixelHost, which the host's web view defines before the game
// starts; natively they come from WPIX_* environment variables.
//
// A native host reaches a game or tool over loopback TCP instead of a page:
// [Dial] connects with the host's secret and then both sides exchange one
// JSON message per line. The MCP server is such a host.
//
// Both the level editor's bridge (editor/bridge) and the tool shell
// (editor/toolshell, tools/wpix-editor) build on it. It imports
// only the standard library, so a tool links neither the bridge nor the
// level editor. See doc/design/editor-protocol.md#protocol.
package hostlink
