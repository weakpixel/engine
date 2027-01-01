---
name: mcp
description: Use to see an engine change working in a real game through the weakpixel MCP server (render, particles, animation, rooms, the level editor or the wpix-editor tools, with screenshots). Also use when changing the MCP server (tools/internal/mcpserver), the editor or tool protocol, or the starter's MCP skill, to try the change end to end.
---

# Trying engine changes through the MCP server

The MCP server (`wpix mcp`, code in `tools/internal/mcpserver`, guide `doc/guide/tools.md#mcp`) runs a game's editor build and the engine's `wpix-editor` tools, and returns screenshots. In this repository `.mcp.json` runs it from source (`go run ./tools/wpix mcp`) against a sandbox game in `build/mcp-sandbox`, which uses this checkout through a `replace` directive. So every tool call sees the engine as it is in the working tree.

Tests stay the proof: a change is done when its tests and the [final checks](../../../CLAUDE.md#final-checks) pass. Use the server to look at what tests cannot show (how an effect, a shader or a layout looks) and to try a change end to end before writing the test for it.

## Setup

1. `make mcp-sandbox` once. It writes `build/mcp-sandbox` (a game from `wpix new --go --replace <this checkout>`). It is build output and never committed. Delete the folder and run the target again for a fresh game.
2. Connect the server: `/mcp` in Claude Code, and reconnect `weakpixel` if it failed because the sandbox did not exist yet.
3. Call `project_info`: the root must be `build/mcp-sandbox` and `godError` empty.

## What picks up a change, and when

| Changed | Picked up by |
| --- | --- |
| Engine code the game links (render, particles, editor core, ...) | `game_rebuild`, or the next `game_start` |
| Engine code of the tools (`editor/fxedit`, `editor/animedit`, `editor/viewer`, `editor/toolshell`, `tools/wpix-editor`) | The next `tool_open`: it builds `wpix-editor` every time |
| The server itself (`tools/internal/mcpserver`, `tools/internal/mcp`) | Reconnecting the server with `/mcp`: `go run` builds it at start |
| The starter (`tools/internal/newgame`) | A new sandbox: delete `build/mcp-sandbox`, `make mcp-sandbox` |
| Assets of the sandbox | At once: the server reports changed files to the game and the tool |

## Looking at a change

- **In a room:** `game_start` with `path` `start/start.world.json` and `room` `start`; change the document with the edit tools (`place_object`, `set_component`, `set_field`), then `screenshot`. For a moving scene: `play`, `pause`, `step` a known number of ticks, then `screenshot`, so two captures compare.
- **An effect or animation:** write it with `write_asset_document` into the sandbox (an effect's sprite must exist in the asset root), `tool_open` it, read `tool_state`, change controls with `tool_set`, `tool_invoke` `fx.restart`, pause with `playback.play`, set `playback.scrub`, then `tool_screenshot` with `scale` 1 (a HiDPI window at scale 2 is over the 4096 pixel limit).
- **Without a display** (CI, a remote machine): `headless: true` on `game_start` or `tool_open`; state, edits and commands work. Screenshots need a display: start the server with `xvfb-run -a`.
- **A script game:** `WPIX_ENGINE_DIR=<this checkout> wpix mcp` in its folder builds its editors from the working tree.
- `read_logs` shows the output of the game (`stdout`, `stderr`), the tool (`tool-stdout`, `tool-stderr`) and their protocol errors (`bridge`, `tool`).
- `game_stop` and `tool_close` when done.

## Rules

- Nothing from the sandbox goes into tests or docs: tests use `testdata/assets` and their own fixtures, docs use neutral names (`TestDocsDoNotNameExamples`). Rebuild what a test needs in its own fixture.
- Show the user the screenshots that matter and say what they show.
- A change to a tool's name, arguments or answers changes `doc/guide/tools.md#mcp`, the tool count in `tools/wpix/cmd/mcp_test.go`, and the starter's skill (`tools/internal/newgame/sharedtemplate/.claude/skills/weakpixel-mcp/SKILL.md`, then `go test ./tools/internal/newgame -run TestGolden -update`) in the same change.
- A change to the tool protocol changes `doc/design/tool-protocol.md` and stays add-only (its Evolution section), because Weakpixel Studio speaks it too.
