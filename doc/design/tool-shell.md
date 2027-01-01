# Tool shell

How the `wpix-editor` tools are built on one shell.
The tools themselves are in [editor-tools.md](editor-tools.md) and [previewers.md](previewers.md); the level editor is in [editor.md](editor.md).

## Tools

`wpix-editor` (`tools/wpix-editor`) is a second binary that opens one file in the tool of its kind on a shared shell, `editor/toolshell`: `wpix-editor <file>`, with no tool names and no modes.
Its js/wasm body is `editor/app`, which a game may call from its own main to add to the prefab stage ([editor.md](editor.md)).
It is built from the user's module, like the level editor's game, and runs natively in a window or, built for js/wasm, in an editor host's web view.

- **One kind table.**
  `editor/filekind` (standard library only) lists every file kind once: its suffixes (the engine's own formats `.anim.json`, `.fx.json` and the Aseprite exports in lower case only, the rest in any case), whether it is edited and whether it has sound.
  The file name is the only rule; the content is never looked at, as for the engine's loaders.
  `editorapp.Kinds` adds the tool of each kind, its help line and its starter.
  A kind with `Stage` (the prefab) opens in the level editor's stage over the editor protocol, not in a tool: `editorapp.Kinds` and the tool contract tests skip it, `KindOf` refuses it, and `editorapp.Table` prints it with a `stage` marker.
  An edited kind (anim, fx) has its own editor; every other kind opens in the preview router of `viewer`.
  The suffix list lives in its own package because `viewer` routes by it and `editorapp` imports `viewer`.
  `editorapp.Table` prints the table in the form an editor host's file lists are compared with.
- **The tool contract is tested, not only documented.**
  The shell finds a tool's optional interfaces (`Syncer`, `Initializer`, `Closer`, `Checker`, `DocumentTool`) with type assertions (`Checker.Check(fsys, key)` gets the asset root, so a tool that looks at content, the viewer, can read the file before a window opens), so a method with a wrong signature would silently drop the behavior; every tool asserts the interfaces it implements at compile time (`var _ toolshell.Syncer = (*Tool)(nil)`), and the viewer does the same for its previewers.
  `TestToolContract` (`internal/editorapp`) opens a sample file of every kind of `editorapp.Kinds` in its tool the way the page build does (host transport, host document for an edited kind), sends every editable control back with its own value and invokes every visible, enabled action; any `error` or failed `result` fails, so a control without its case in `Set` or `Invoke`, or one they always refuse, fails in tests instead of on the first click.
  `TestToolCapabilities` checks that an edited kind's tool is a `DocumentTool` and that only the `view` tool can switch files (a `Closer` without a document, so the shell advertises `document.open`), which a host checks before it sends `open`.
  A new kind needs a sample in `contract_test.go`, or the test fails.
- **Missing files start from a starter.**
  A file of an edited kind that does not exist opens as an unsaved document from its kind's starter (`--sheet` for a definition, the default effect for an effect); without the flag a missing definition is an error naming the flag.
  A starter can name files the first save writes with the document (`FileDocument.AddPending`, served by the overlay until then): a new effect copies its built-in sprite next to it, as Save as does, so a saved effect never names a built-in file.
- **The shell is a `game.Tool` on an engine with no game systems**, like the prefab stage.
  Assets load through the engine's asset server and real loaders, the content is drawn by the engine's renderer (the texture and atlas previewers spawn one sprite entity; the font previewer draws its samples itself in `Draw`, because a `gfx.Label` lives in screen space and could not pan or zoom), the shell's camera is `Engine.Camera`, and the grid and a tool's overlays are drawn in `DrawFinal` in window pixels.
  The tick mode is always `TickPause`, so only the engine's own stages run.
  The engine is configured with `IntegerScale` and a logical size larger than any window, which makes the logical screen the window itself: viewport, mouse and overlays share one pixel space.
- **A tool that installs engine packages does it in `Init`.**
  `toolshell.Initializer` (optional) is called from the shell's `game.Tool.Init`, before the schedule is built, because `AddRunner` panics after the first update.
  Its systems still do not run under `TickPause`; the tool steps them itself (the voice previewer calls `Speech.Step` in `Sync`).
- **Tools describe their controls; they do not draw them.**
  `Tool.State` returns semantic controls in groups, `Tool.Set` takes a value and `Tool.Invoke` runs an action; the kinds, messages and capabilities are in [tool-protocol.md](tool-protocol.md).
  The shell validates every value and command against the current state before the tool sees it, so a tool only gets values of the right shape inside their bounds.
  Natively `debugpanel` draws the state with debugui; under a host the shell sends the same JSON and the host draws its own UI, so the native build looks like a debug tool and Studio like Studio.
  The shell compares the marshalled state every tick and sends it when it changed; a change of readouts only (a mouse position) at most every 100 ms, the answer to a `set` or `invoke` at once (even unchanged, so an input shows the value the tool accepted).
  Per-control diffs were rejected: states are small and a host rebuilds a group by control ID and keeps focus.
  A tool adds a control kind in the shell, the debug panel and the protocol page in the same change.
- **Two panels over a full-window viewport.**
  The state says nothing about layout; where a group goes is the renderer's policy ([tool-protocol.md](tool-protocol.md#native-debug-panel) for the debug panel).
  The panels are overlays: the camera draws the whole window, and `Renderer.Insets()` (the left and right widths in window pixels, 0 for a panel not shown) only define `Shell.FreeRect()`, the area between them.
  Fit and auto-fit center the content in that area and zoom from its size (auto-fit refits when it changes); zoom at the cursor, hit tests, gizmos and the grid keep window coordinates, and content may sit under a panel.
  `debugpanel` builds both debugui windows in one update (so its captured flag covers both) with fixed widths, since debugui windows restart on resize: left `min(w/5, 220)`, right `min(w/4, 280)` UI pixels times the UI scale.
  The left panel is hidden when the window is under 800 UI pixels (its groups join the right one) or no group goes left; the problems and the status line are at the bottom of the right panel, or of the left one when nothing goes right.
  A color is a swatch whose Edit button opens a picker with a saturation and brightness square, hue and alpha bars and a hex field, since debugui has none.
  The `wpix-editor` tools turn on the screenshot hotkey ([`game.DevScreenshotKey`](../guide/engine/dev-tools.md#hotkey-and-environment-variables): F12, F9 in a browser) next to the Screenshot action of the view group.
  Tab (a shell shortcut, which tools must not bind) hides both: the renderer is neither updated nor drawn and the insets count as 0.
- **Three document backends.**
  A `DocumentTool` edits a text file through `Shell.Edit(text)` with the bytes of its format's encoder; the shell never diffs.
  `FileDocument` (native) keeps its own undo stack, saves with Ctrl/Cmd+S, marks the title dirty, reloads a file changed on disk when it has no unsaved edits and reports the conflict in the status line when it has.
  `HostDocument` (a host) sends `edit` and gets `document` back, ignoring the echo of its last edit, as `Session` does; the host owns undo and save.
  `MemoryDocument` is an untitled document with the undo stack of `FileDocument` (shared code), no file and no host; it is dirty from the start and `Shell.Create` turns it into a `FileDocument`.
- **A native host drives the same shell.**
  With `WPIX_BRIDGE` the native `wpix-editor` (`tools/wpix-editor/internal/native`) dials the host with `hostlink.Dial` and gives the connection to the shell as `Config.Transport`, with an `Inbox` the connection pushes into: the same wiring as the page build, so a tool cannot tell the two apart.
  A document tool gets a `HostDocument`, and a missing file is an error, because the host owns the files and the starters are for a person at the standalone editor.
  The debug panel and the window stay, so a developer watches the host work; with `WPIX_HEADLESS=1` there is no panel, no visible window and no sound, and [`editor/headless.Run`](editor.md) runs the engine.
  An optional `Gone() bool` on the transport tells the shell the host closed the connection, and the shell quits the engine at its next tick, as the level editor's bridge does.
  The line transport lives in `editor/hostlink` (standard library only), because the native `wpix-editor` must not link the bridge.
  `wpix mcp` is the first such host ([tools.md](../guide/tools.md#tools)).
- **One document model.**
  `toolshell.Model[F]` is the model of a tool whose state is one decoded file: `File`, an `Encode` func and `Emit` (the tool passes `Shell.Edit`).
  `Model.Do(edit)` runs a change on `File`, encodes it and emits the text, so one change is one document edit.
  Its `toolshell.DocStatus` (`Loaded`, `Stale`, `ReadOnly`) refuses edits with `ErrReadOnly`, `ErrStale` or `ErrNoDocument` through `Editable`.
  Decoding stays with the tool, because it also loads what the file names.
  The anim tool embeds `Model`; the fx tool embeds only `DocStatus`, since its model is the emitter list and a copy of the selected emitter.
- **Shared texture drawing.**
  `editor/viewkit` holds what the tools that show a texture share: `Texture` (one sprite entity with its top-left corner at world (0, 0), pinned at the center of its visible part, since a pivot exactly at the corner would mean the default one), `Frames` (frame outlines, label modes, hover, click selection and the Frames group with the frame collection, item ID the frame's position) and `Labels` (overlay text).
  The texture, atlas and shader previewers use `Texture`; the atlas previewer uses `Frames` (ids `atlas.labels`, `atlas.frame`); every previewer that writes overlay text uses `Labels`.
- **debugui stays out of the wasm build.** debugui is imported only by `toolshell/debugpanel` and `tools/wpix-editor/internal/native`, and Cobra, which the command line uses, only by `tools/wpix-editor/cmd`.
  A game module that builds `wpix-editor` for js/wasm (an editor host does) then needs no new `go.sum` entries (neither for debugui nor for Cobra), because Go only asks for modules of packages it loads.
  The native build needs debugui in the game module's `go.sum`: the module runs it as a Go tool (`tool` directive, `go get -tool`), which adds debugui to `go.mod` and `go.sum`.
  `internal/deps` enforces both.

**Page adapter (js/wasm only).**
The tool protocol ([tool-protocol.md](tool-protocol.md)) runs over the same page transport as the level editor (`weakpixelHost.fromGame` and `toGame`).
The page connection, the host's settings and the protocol version are in the leaf package `editor/hostlink` (`hostlink.ConnectPage`, `hostlink.Version`), which the bridge uses too, so a tool links neither the bridge nor the level editor.
The page fields are `path` (the file's asset key), `untitled` (bool), `assetBase`, `assetList` and `initial` (initial control values, `hostlink.Initial`); there is no tool field: the wasm build picks the tool from the file name in `path` through the kind table (`hostlink.Path`). The level editor's page has one more field next to them, `gameScript`, the text of a script game's `game.gs` (`hostlink.GameScript`), which no tool reads.
With `untitled` true the file has no name on disk yet and opens as an untitled document from its kind's untitled text; only a particle effect can be untitled (`path` `untitled.fx.json`), and its `ready` has `path` `""`.
These are page fields, not messages, so they need no new protocol version.
A level editor page and a tool page never share a game, so message types may repeat.

**The listing endpoint.**
`assetList` is the URL of an endpoint the host serves, because HTTP cannot list directories.
`GET <assetList>?dir=<key>&depth=1|all` answers `{"dirs": [...], "files": [...]}`: the keys (asset-root-relative, slash-separated, sorted) of the folders and files in the folder `dir` (`.` for the root), its direct children with `depth=1` (the default) or everything below it with `depth=all`.
Folders named `.*` or `node_modules` are left out with what is below them; files starting with `.` (an `.assetignore`) are listed.
It answers `404` when `dir` is not a folder and `400` when it is not a valid path.
The client is `editor/internal/assetlist`: it asks for one folder at a time, when something looks into it, so a page never pays for folders it does not use.
A walk of a whole tree calls `ListTree` first, which is one `depth=all` request (`library.ListTree` passes it through wrapped file systems).
`assetsChanged` makes it ask again for the top folders the changed keys are in (`Shell.HostNotifies` tells a tool the host does this, so it need not poll; `AssetsListener` hears the keys).
`assetlist.Handler` is the reference implementation over an `fs.FS`; a host that reads the disk serves the same answers.

The view group every tool shows (grid, cell and offset, background, zoom, Fit, 1:1 and Screenshot) comes from `Shell.ViewGroup`, and the shell handles its `set`s (`Shell.SetView`) and actions (`Shell.InvokeView`) before the tool. A checker background is a world layer, since the grid and overlays are drawn after the world: the `fx` tool adds a generated checker sprite on the lowest layer (the `anim` tool does not: the Dark, Black, Gray and Light backgrounds are enough for pixel art).
A tool that reads a file as raw bytes (not through a loader) uses `Shell.FS`, the asset filesystem the command passes in `Config.FS`.
