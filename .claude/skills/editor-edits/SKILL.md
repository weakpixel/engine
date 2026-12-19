---
name: editor-edits
description: Use when adding or changing a way to edit a document in the level editor or its hosts (Studio, MCP tools), or a message of the editor protocol (editor/bridge). Decides whether an edit is a protocol message from the game or a direct text edit by the host, and where the code that changes the text lives.
---

# Editor edits: protocol message or text edit

The host (Studio, the MCP server) owns every document's text and its undo. The game applies whatever text it gets (`document`). This skill decides how a new kind of edit reaches the text.

[doc/design/editor-edits.md](../../../doc/design/editor-edits.md) is the spec (the rule, why, what exists): read it first. Where it and this skill disagree, the page wins; fix this skill.

## The rule

**Where the edit starts decides the path. The change to the text is always engine Go code that hosts call.**

1. **Where does the user start the edit?**
   - In the **viewport** (a drag, a paint stroke, a drop, a click on the canvas): a **protocol message** from the game to the host. Only the game knows the values: the cursor in world space, snapping, picking, prefab overrides, the live preview.
   - In a **panel, menu, inspector or tool** (the values are typed or picked from lists the host has): a **direct text edit** by the host. There is no message, and the game sees the new `document`. Such an edit has to keep working while the game build compiles, fails or reloads.
2. **Does working out the change need the game's live state** (entities, camera, loaded assets, the session's selection or drag)? If not, it is a text edit even when it looks like an editor action.
3. **Either way, write the text change once, in the engine:**
   - a standard-library-only function, text in and text out, through `jsonedit` minimal splices; it never returns an invalid document (for example `worldmap/worldedit`);
   - for a protocol message, its payload maps one to one onto such a function, and the host applies the message with one call (for example `editor/bridge/hostedit.Apply`);
   - the payload types live in that package, and the editor's events reuse them.
4. **One user action is one text change and one undo step.** A gesture that changes several places (a resize that shifts content) is one message with everything in it, never a move followed by edits.
5. **The game counts its own message as applied**, so the echoed `document` changes nothing and spawns nothing again.

## Anti-patterns

- A game-to-host event for a panel action. `objectLayer` (picking an object's band) was one: no host message could trigger it, and it stopped working without a game.
- A host-to-game request whose answer is only new text. Call the text function directly instead.
- Path logic that only a host has (Studio working out where `roomResize` shifts go). Put it in the engine package and test it there.
- A message documented only in prose, with no function a host can call and no round-trip test.

## Checklist

For a **new protocol message**:
- the text function and its payload types in the stdlib package, with tests: the valid result, formatting kept, bad input;
- the `hostedit` case;
- the event, the bridge message and the capability (`editor/bridge/protocol.go`);
- a bridge round-trip test: the game's message, applied by `hostedit`, sent back, emits nothing more;
- the row in the protocol design page (`doc/design/editor-protocol.md` or `editor-world-protocol.md`);
- a check that Studio needs nothing but one call.

For a **new text edit**:
- the function in the stdlib package, with tests;
- an MCP tool when an agent would use it;
- no protocol message;
- a check that the level editor picks up the change from `document` alone (a respawn or re-apply where it caches something, as `syncMaps` does for layer lists).

## Where things are

| What | Where |
| --- | --- |
| JSON splices | `jsonedit` |
| World text edits | `worldmap/worldedit` ([guide](../../../doc/guide/engine/worlds.md#editing-the-text)) |
| Applying world messages in a host | `editor/bridge/hostedit` (`Apply`; `TestWorldRoundTrip` is its test) |
| Protocol messages | `editor/bridge/protocol.go`, `doc/design/editor-protocol.md`, `doc/design/editor-world-protocol.md` |
| MCP edit tools | `tools/internal/mcpserver` |
