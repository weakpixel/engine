---
name: weakpixel-mcp
description: Use the weakpixel MCP server (tools such as project_info, read_document, place_object, game_start, screenshot, tool_open, tool_set, tool_screenshot) to inspect and edit this game's worlds, prefabs, particle effects and animations, run the game, and see the result. Use it whenever a task changes a level, a prefab, an effect or an animation, or needs to check how something looks or behaves in the running game.
---

# Working on the game through the weakpixel MCP server

`.mcp.json` registers the server as `weakpixel`. It reads and edits the project's files, runs the game's editor build, and opens files in the engine's visual editors (the tools). Paths are asset keys: relative to the asset root, such as `start/start.world.json`. The full reference is the engine's guide, `doc/guide/tools.md#mcp`.

## Start every task here

1. `project_info`: the project root, asset root, editor package and warnings. `gameRunning` and `toolRunning` say what is already open.
2. `list_documents` (worlds and prefabs), `list_assets` (with `kind` and `prefix`), `list_components` and `list_presets` to see what exists.
3. `read_document` before you edit a document: it returns the text, its `sha` and its problems.

## Editing worlds and prefabs

- Prefer the edit tools to writing whole files: `place_object`, `set_component`, `set_field`, `add_component`, `remove_component`, `set_override`, `remove_object`, and the world, room and layer tools. They change only the edited bytes, check the result against the components' schemas, and refuse an edit that adds a problem.
- Pass the `sha` from `read_document` as `expect`, so an edit is refused if the file changed since you read it.
- In a world every object edit needs `room` (or `path` as `<world>#<room>`). Positions are local to the room.
- `describe_component` gives a component's schema and the value an editor writes for a new one. A field equal to its default is left out of the JSON.
- `write_asset_document` replaces a whole `*.prefab.json`, `*.world.json`, `*.anim.json` or `*.fx.json` after the engine's decoder accepts it. Use it for new effects and animation definitions, and when a change is too large for the edit tools.
- There is no undo in the server. Git is the undo: look at `git diff` after a series of edits.

## Running the game (Go projects)

- `game_start` with `path` (a world or prefab) and optional `room` starts the game's editor build (a script game downloads it once with its engine version) and opens a window the developer can watch. Edits you make show in it at once; drags in the window are written to the file.
- `play`, `pause`, `step` (`count` ticks of a paused game), `send_input` (keys, mouse, a virtual gamepad for a number of ticks) and `stop` (back to the document's state).
- `inspect_entities` reads live component values, `list_live_objects` lists the objects, `read_logs` reads the game's output and errors.
- `screenshot` returns a PNG you can look at. Use it to check what you changed. For a repeatable picture pause first and `step`, instead of capturing a running game.
- After a change to Go code, or to `game.gs` or `game.json` of a script game, call `game_rebuild`; an error comes back and the old game keeps running. Script libraries reload by themselves.
- `headless: true` shows no window (CI). Screenshots then need a display: on a Linux machine without one the server must run as `xvfb-run -a wpix mcp`.
- `max_size` of `screenshot` and `tool_screenshot` returns a smaller picture: about 800 is enough for a layout, take the full size for small text.
- One game runs at a time. `game_stop` when you are done.

## Effects, animations and previews (Go projects)

- `tool_open` with `path` opens an existing file in the tool of its kind: a `*.fx.json` in the fx editor, a `*.anim.json` in the animation editor, any other asset in its preview. Create a new effect or definition with `write_asset_document` first.
- `tool_state` lists the tool's groups of controls (id, kind, value, limits) and its `capabilities`. Use `group` to read one group. `notes` reports what the tool said since the last call.
- `tool_set` changes a control (`id`, `value`) and returns the accepted value; a collection takes an item id to select it. `tool_invoke` runs an action (`fx.restart`, `emitter.add`, `playback.play`) or an item command (`emitter.list.duplicate` with `{"item": id}`).
- Every edit the tool makes is written to the file; edits of the file by other tools reach the tool.
- `tool_screenshot` returns the tool's content as a PNG. For a picture at a known moment: pause with `playback.play`, set `playback.scrub` (seconds) or invoke `playback.step`, then take the screenshot. Use `scale` 1: the content is as large as the window, and a high-resolution window at scale 2 is over the size limit.
- A typical loop for an effect: `tool_open`, read the emitter controls with `tool_state`, change values with `tool_set`, `fx.restart`, scrub, `tool_screenshot`, look, repeat. `tool_close` when done.
- One tool is open at a time; it can run next to the game.

## Script games

A script game (`game.gs`, no `go.mod`) has no editor package and no Go module, so `game_*` and `tool_*` are not available. The project, document and edit tools work; run the game with `wpix run`.

`run_tests` runs the game's tests and returns each failure with its file and line. Call it after a change to a script or a world, and write a test (`assets/tests/<name>_test.gs`) for what you add: it starts the game, presses its controls by action name and checks objects.

## Rules

- Change files through the server or the editor, never generated files (`zz__gen.go`, `build/god/`).
- When a tool call fails, its message says what to change: follow it rather than retrying the same call.
- Show the developer the screenshots that matter, and say what you changed in which file.
