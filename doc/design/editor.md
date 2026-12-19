# Level editor

How the level editor is built and why.
The API is in the guide: [engine/editor.md](../guide/engine/editor.md).

## Shape

```
VSCode extension (weakpixel-engine-vscode)    webview (Chromium)
  level file = TextDocument  ── postMessage ──>  host script ── weakpixelHost.toGame ──> bridge.Bridge
  undo, save, diff, outline  <── postMessage ──  (media/)     <── weakpixelHost.fromGame ── (game.Tool)
                                                                                        └ editor.Session
                                                                                          └ game.Engine (wasm)
```

- **The game is the viewport.**
  The user's own game, built for js/wasm with `-tags editor`, runs in the editor tab through [`editor/host`](#the-host-and-the-stages).
  Only that binary knows the game's components, systems and scripts, so the extension builds it rather than shipping a generic player.
  An incremental wasm build takes about two seconds.
- **One core, any shell.**
  `editor.Session` is a `game.Tool` with no UI: selection, picking, dragging, the editor camera, applying documents and Play/Stop.
  `bridge.Bridge` puts a JSON protocol in front of it.
  An in-engine shell (Go widgets) or a native process speaking the same protocol over stdin/stdout could drive the same core.
- **The document owns undo.**
  The level file is a VSCode `TextDocument`.
  The viewport never changes the level on its own authority: a drag ends with an `edit` message, the extension turns it into a minimal `WorkspaceEdit`, and the changed text comes back to the game as a `document`, which `Session.Apply` applies by id.
  Typing in the JSON, undo, redo and git checkout all take that same path.
  The session counts the JSON of its own edits as already applied, so the echo changes nothing.
- **The MCP server is a second document backend.**
  `wpix mcp` ([tools.md](../guide/tools.md#mcp)) edits the same files without VSCode: its edit tools compute minimal splices with `jsonedit`, check the result offline against the merged GOD, and write the file.
  The file stays the single source of truth, so a game or an editor that has it open takes the change as any other edit of the text.
- **Ids are identity.**
  Every object in an editor document has an `"id"`.
  Entities change across Play/Stop and prefab changes; ids do not.
  The extension can rename an id and then rewrites the fields of the level that refer to it, as a best effort (see its [README](https://github.com/weakpixel/weakpixel-engine-vscode#readme)); the engine only sees the changed document.

## The host and the stages

**The engine owns the entry.**
Running the game's own `main` in the editor was brittle: it ran whatever `main` did (flags, window calls, `log.Fatal` on a missing file), every game copied the same bridge, `httpfs` and FS layering code, and the game hard-coded which level the editor owned.
`editor/host` is the entry of an editor build instead.
The game describes itself (`host.Game`: config, systems) and the host connects the bridge, builds the FS, creates the engine and opens the file.
A second `main` behind the `editor` build tag keeps the game's own `main` out of the wasm; both share the game's config and setup functions, so no package split is needed.
Rejected: generating a main with `go build -overlay` (hides what runs), and a generic player shipped by the engine (it would not know the game's components, systems or scripts).

**Stages, one wasm.**
A level is edited among the game: its systems run in edit mode if they opt in ([`game.EditRunner`](../guide/engine/dev-tools.md#the-tool-hook)) and its map is its backdrop.
A prefab used to open the same way, so it sat at (0, 0) in the middle of a world, with the hero, the camera rig's bounds and a Play that ran the whole game around it.
The prefab stage starts none of the game's systems and no levels, resets the camera rig, paints a neutral background and draws a grid and the origin over the picture (`editor.Stage`, drawn in `DrawFinal`).
It plays as a level does (prefab Play under [modes](#modes)).

**The page names the stage.**
The extension sets `weakpixelHost.stage` (`level`, `prefab` or [`world`](editor-world.md), by file suffix) and `weakpixelHost.path` (the first file's asset key) beside `assetBase`.
Ebiten runs one game per process, so a change of stage reloads the page; switching between two files of the same stage uses `open`.
These page fields are not protocol messages.

**The prefab stage needs no game build.**
Everything the stage does is generic: no `Game.Setup` runs, so there are no custom extract systems, the host owns the file text and edits it with splices, and the game only sends per-component `edit`s.
A `*.prefab.json` therefore opens in `wpix-editor`'s wasm, the binary every host already builds for the tools (`filekind` kind `prefab` with `Stage` set: it runs `editor/host` with the built-in `host.PrefabGame()`, not a tool of the shell).
The binary depends on the engine version only, so a host caches it and a change in the game's Go code never rebuilds it.
Native `wpix-editor x.prefab.json` refuses, because a native window has no inspector.
Levels keep the game's `-tags editor` build, which runs its systems.

**A game may supply its own build of the prefab stage.**
The wasm's main is `editor/app`; a game that needs its code there builds a main that links it and passes an `Extension` ([guide](../guide/engine/editor.md#a-games-own-wpix-editor)), named in `.weakpixel.json` as `editor.tools`.
`Extension.Prefab` is `host.Game.Prefab`, so a game's level build and its `wpix-editor` share one function.
It is opt-in; the tools ignore the extension and the protocol is unchanged.

**Components the build does not know are built from their schemas.**
The wasm links every engine package with Game Object components (blank imports in `editor/app`, checked by `internal/deps`), so engine components are always known.
It does not link the game's packages, so a prefab may hold components only a GOD file names.
The page lists the project's GOD files in `weakpixelHost.god` and `host.Build` passes them to `god.RegisterSchemaComponents`, or to `god.RegisterDataOnly` with `Game.DataOnly` ([game-objects.md](game-objects.md)).
A schema component is in the world, so `motion`, scripts and `Has` checks see it, but no game code runs on it; a data-only one is not.
Either way the text stays the host's: the inspector edits it from its schema, which also answers `assetField`.
A key no package and no GOD file names is still "not registered", so typos stay errors.
The problems of a GOD file (a bad entry is skipped; a schema with no Go form stays data only) reach the host as `error` messages, held by the bridge until it has sent `ready`, since a host may drop earlier ones.
There is no fallback to the game's build: a game gets editor features through its own engine pin.

**Listing.**
HTTP cannot list directories, so the page also sets `weakpixelHost.files`: the asset keys of every file under the asset root, read when the page is made.
The host lists directories from that index (plus `Game.FS`'s files) and reads the files themselves over HTTP, so the editor build needs no embedded copy of the assets and the library scans the real folder.
A file created while the editor runs is read at once but joins the library's listing on the next page load.

**Backdrop.**
`Session.OpenAt` calls `Config.OnOpen` before it opens the document; the host uses it to unload the previous backdrop and load the next one's when the target changes: per file, the sibling `<name>.tmj` (`NoDocuments`), else the sibling `<name>.world` or the package's own level `<pkg>/<pkg>` (`LoadLevelBase`, `SkipDocuments` with the edited file), since the session spawns the edited document itself.
A custom `Game.Backdrop` is still called per package.

**The native transport.**
A native host reaches the game the same way, over loopback TCP instead of the page's script (`bridge.DialHost`).
The host listens on `127.0.0.1:0` and starts the editor build with `WPIX_BRIDGE` (the address), `WPIX_BRIDGE_TOKEN`, `WPIX_STAGE`, `WPIX_PATH` and optionally `WPIX_HEADLESS=1` ([variables](../guide/engine/dev-tools.md#host-variables)); `host.PageFromHost` and `bridge.ConnectHost` read them where the browser build reads `globalThis.weakpixelHost`.
The game sends the token as the first line, then each message is one JSON object per line (a JSON text holds no raw newline).
Stdin and stdout were rejected because games print to stdout, and extra file descriptors because `exec.Cmd.ExtraFiles` does not exist on Windows.
When the host closes the connection the bridge quits the engine at its next tick.
A headless run (`host.RunHeadless`) calls `Engine.Update` on a ticker without `ebiten.RunGame`, with no sound and a manual input source; since nothing is drawn, a `screenshot` is never answered, which the host must know.
This is a transport only: the messages are the same.
The first user is `wpix mcp` ([tools.md](../guide/tools.md#the-game)), whose host side is `tools/internal/mcpserver`.
It cannot import `bridge` (Ebiten), so it repeats the message shapes and a test checks the constants.

**A round trip is a `status`.**
The bridge handles queued messages at the start of a tick and answers them in order, so the `status` answer to a `status` sent after a request says that the game handled the request and that every answer to it arrived.
The MCP server sends one after each request (and twice, to know that a `step` ran).

## Attached objects in the viewport

A part's `Transform`, and that of any object with `Parent`, is derived by the hierarchy stage, so the handles edit its `Local` instead.
A gesture sets the live `Transform` as for any object (so the art follows the cursor), then `syncLocal` converts the field it changes (`Pos` for a move, `Rot` for a rotate, `Scale` for a scale) with `hierarchy.LocalOf(parent's Transform, world)`; the other `Local` fields and `Entity` are untouched.
The finished gesture is one `Edit` with component `Parent` and the whole component (the entity as an id), instead of `Transform`; for a prefab instance or one of its parts it is the override against the prefab (`Part` set for a part), so the file gets `children.<part>["Parent"]` with only the changed fields.
A click selects the part under the cursor; Alt+click selects its instance root.
When a selected object has a selected ancestor, a move skips it (it follows the ancestor).
A selected attached object gets a dotted line to its parent.
A multi-object `*.prefab.json` opens in the prefab stage like any prefab: its document has several objects, the hierarchy stage runs, and the same handles edit the `Local` in the prefab document.
An object created in a prefab stage (from a preset, a dropped file or a dropped prefab) gets a `Parent` on the stage's root, with its `Local` at its offset from the root, because every part of a prefab must reach the root (`object "<id>" is not attached to the root`).
A document that detaches one is refused, and the root does not move ([stages](../guide/engine/editor.md#stages)).
Esc does not cancel a drag.

## Applying a document

`Session.Apply` decides per object whether its entity is kept (same id, prefab and part), created (new id, prefab or part) or deleted (id gone), and per component whether to set it (compact JSON changed), remove it (component gone) or leave it alone.
Leaving unchanged components alone keeps runtime state (animation frames, values a paused game system wrote) and avoids archetype moves.
Entities for new objects are created before any component is decoded, so references to them resolve; if any component fails, those entities are deleted and the World is as before.
When objects were created or deleted, components with entity references are decoded again even if their text is unchanged, because the entity behind an id may be new.

**Prefab instances are expanded first.**
`types.Prefab.ExpandInstance` turns an instance entry into plain objects: its overrides (`components`, and `children` for the other objects of a [multi-object prefab](../guide/god/game-object-definition.md#multi-object-prefabs)) merged over the prefab's objects, the parts with ids `<id>/<part>`.
Everything after compares merged components, so a saved prefab is just another document version: the session keeps a stamp (`Version`, state) of every prefab it used and re-applies the current document when one changes.
Prefabs load asynchronously and `Apply` must stay synchronous for a shell that answers every document, so a document with a loading prefab is kept as pending and finished in an edit tick; the bridge answers its `document` then.
Drags of instances are reduced to overrides in Go (`types.Prefab.PartOverrides`, against the prefab's object expanded for that instance), where the schema is known, so the extension never diffs; it only merges, to show values.
Without `WatchInterval` the asset server keeps no Decode results, so a dependent of a changed asset (a variant of a saved base) is read from its file again instead of re-finished.

## Modes

Edit mode is `game.TickPause` every tick: the engine's own stages run (assets, snapshot, animation, extract, audio), game systems and the input stage do not.
The editor polls the device source itself because the paused input stage does not; pad connects it consumes are handed to the game's next poll.
Play is `TickRun`, and `TickPause` while a `pause` holds it (no reset; `step` returns `TickStep` once, as in edit mode).
Stop deletes the entities that did not exist when Play started (everything the game spawned), re-applies the document with every component forced and clears every tween, so no tween started during Play keeps animating the restored objects.
Game state outside the level is the game's business (`Config.OnReset`).

**Pacing** picks the tick rate and skips unchanged frames; it has its own page, [editor-pacing.md](editor-pacing.md).

**Prefab Play.**
Play, Pause, Step and Stop work in the prefab stage as in a level, so a `TweenMotion`, a behavior or a system of `Game.Prefab` can be tried on the prefab alone.
What runs: the engine's gated stages (input, `motion.System`, tweens, the follow camera over an empty rig), the systems of `Game.Prefab`, and script behaviors.
No physics runs unless `Game.Prefab` adds it, so nothing falls without a ground.
The host installs the script runtime with the default `script.Config` and the behaviors runner after `Game.Prefab`, and only when `Game.Prefab` installed none, because `script.Install` panics on a second call and a game with its own bindings installs its own.
A stage has no game camera, so Play does not swap cameras: the editor view stays and its pan and zoom keep working, read from the frame the game polls (and polled by the session while Play is paused).
Script execution has a switch for levels and stages alike: `Session.SetScripts` sets `script.Runtime.SetEnabled`, which every `script.Behaviors` runner checks, so a game's own runner obeys it too.
Hosts learn that a build plays its stage from the `stage.play` capability of `ready` ([protocol](editor-protocol.md#capabilities)).

**Switching files.**
One game shows one file at a time.
`Session.OpenAt(path, text)` replaces the level with another file's document: it stops Play as Stop does, clears the selection, takes `path` as the level's path and asset scope, and frames the new level unless the shell restores a camera with `SetCamera` afterwards (a camera restored before `Open` survives it; one restored before `OpenAt` does not).
A document that does not parse changes nothing.
The bridge's `open` message calls it, so a shell switches files without reloading the game.

## Not built yet

- A start zoom for the prefab stage, and a prefab shown in the context of a level.
- Re-scanning the asset library on `assetsChanged`, so that a file created in VSCode joins the library's listing without a page reload.
- Re-parenting an object in the viewport.
- Snapping in the inspector, label and anim-box picking, per-axis scale handles, rotating or scaling several objects at once.
- Editing several selected objects at once in the inspector.
- Running the extension's own tests inside VSCode (`@vscode/test-electron`): only the VSCode-free parts and the webview page are tested automatically.
