# Editor protocol

The JSON messages between the level editor (`editor/bridge`) and a host.
The design of the editor around it is in [editor.md](editor.md); the tool shell's messages are in [tool-shell.md](tool-shell.md).

## Protocol

The page the game runs in also carries fields that are not messages: `weakpixelHost.stage`, `path`, `assetBase`, `assetList`, `untitled`, `god` (the project's GOD file texts, which name a prefab stage's components without the game's build; see [editor.md](editor.md)) and `gameScript` and `gameConfig` ([script-games.md](script-games.md#the-editor-files)); they stay outside the version.

JSON objects with a `"type"`, version 3 (`bridge.Version`, sent in `ready`; it changes with no compatibility code until the first release).
Components are named by their key, `Name` or `group.Name` ([identity](../guide/god/game-object-definition.md#identity)), everywhere: in documents, `edit.component`, the first element of a `field` path and error texts.
The bridge queues incoming messages and handles them at the start of the next tick, on the game goroutine, because a JavaScript callback can run while the game goroutine is blocked mid-frame.

| Direction | Type | Fields | Meaning |
| --- | --- | --- | --- |
| game → host | `ready` | `version`, `components`, `assetKinds`, `fieldFiles`, `features`, `presets`, `capabilities` | First tick. `components` is every registered component type, `{group?, name, doc?, goType?, internal?, schema}` sorted by key (`group` is left out when there is none, here and in every message): an object holds any of them and none is required ([extra components](../guide/god/game-object-definition.md#extra-components)). `internal: true` marks run-time state the inspector hides. `assetKinds` and `fieldFiles`: [file kinds](file-kinds.md). `features` and `presets` are the registered [features and presets](../guide/god/features.md), sorted by key, as the GOD lists them (`[]` when the build has none). `capabilities` lists what the game supports, sorted ([capabilities](#capabilities)). |
| game → host | `applied` | `error` | Answer to each `document` and `open`; `error` is `""` when it was applied. A document waiting for prefabs is answered once they loaded; a saved prefab that re-applied the document sends one unasked. |
| game → host | `objects` | `objects: [{id, prefab?, part?, layer?, parent?, components?}]` | The document's objects after an open or apply, for the outline. `prefab`: an instance's prefab key. `part`: a non-root object's id in its instance (`id` is `<root id>/<part>`, after its root). `layer`: its room record's layer (a part's root's). `parent`: the object its `Parent` points at. `components`: its applied keys, instances expanded, sorted. |
| game → host | `selection` | `ids` | The selection changed in the viewport (or objects disappeared). |
| game → host | `edit` | `id`, `component`, `json`, `override?`, `part?` | A drag ended: replace the value of that component (its key, `Transform`). With `override` (a prefab instance) `json` is the component's override; `{}` drops it. With `part`, `id` is the instance root and `json` the override of that part, for `children.<part>` of the entry. |
| game → host | `mode` | `play`, `paused?` | Play or Stop happened, or a `pause` paused or resumed Play (`paused` is set while Play is paused). |
| game → host | `entities` | `entities: [{entity, id?, components, errors?}]`, `truncated`, `missing?` | Answer to `inspect`: the live values. `entity` is `"<index>.<generation>"`, `id` the document id (none for an entity a system spawned), `components` every component the types registry knows that the entity has, encoded as the document holds them (asset keys, ids; a reference to an entity that is no level object is written `"#<index>.<generation>"`), `errors` those that failed to encode. Components registered only with `ecs` are not listed: the ecs API cannot name them. `truncated` says the limit cut the list; `missing` lists asked ids with no live object. |
| game → host | `status` | `tick`, `play`, `paused`, `scenes`, `tps`, `draws` | Answer to `status`: the bridge's tick count (this tick included), the mode, the names of the engine's scene stack, bottom first, the tick rate of the current [pacing](../guide/engine/editor.md#pacing) state (not the active rate a wake runs the answering tick at) and the frames drawn so far. |
| game → host | `create` | `object` | Append this object (fresh id) to the document. In a prefab stage the object is attached to the root (`Parent`, see [editor.md](editor.md)). |
| game → host | `choose` | `path`, `x`, `y`, `options` | A drop fits several features (or components); ask the user, then resend the `drop` with the chosen one as `option`. |
| game → host | `camera` | `x`, `y`, `zoom` | The editor camera stopped moving (about 250 ms after a pan, zoom or frame). |
| game → host | `screenshot` | `id`, `png` (base64), `width`, `height`, `tick`, `error?` | A capture: the answer to a host `screenshot` (its `id` echoed), or a capture the game took itself (hotkey, environment variables) with `id` `""`. The game never writes a file: the host decides where the PNG goes. On failure `png` is empty and `error` says why (bad target or scale, image too large). Same shape as the tool protocol's, built by `editor/shotproto`. |
| game → host | `error` | `message` | A message could not be handled, an asset failed to load or reload (a `.kage` that no longer compiles), a [script failed](editor-scripts.md), or a GOD file of the page could not be read (`host: GOD file <i>: ...`): the host wraps `Config.OnAssetError` with `Bridge.ReportError`, and the game's own still runs. Errors before the first tick are sent right after `ready`. |
| host → game | `document` | `text` | The document's current text. |
| host → game | `open` | `path`, `text` | Switch to another file: `text` is its document, `path` its asset key (the document's asset scope and `game.Room.Path`). Play stops, the selection is cleared and the view is framed unless a `camera` follows. Answered like `document`; later `document`s apply to this file. |
| host → game | `assetsChanged` | `paths` | Files under the asset root changed (relative paths): `asset.Server.Changed`. |
| host → game | `select` | `ids`, `reveal?` | Select these objects (from the outline). With `reveal` the camera pans to them when they are not in view (`Session.Reveal`): the union of their bounds must lie inside the visible world rectangle shrunk by 10% per side, else the camera centers on it; zoom is unchanged. Without it the camera never moves. The pan is reported as `camera`. |
| host → game | `screenshot` | `id`, `target?`, `scale?`, `keepAlpha?` | Take a capture of the next drawn frame (`Engine.Screenshot`): `target` `"game"` (default, the logical frame, post passes included) or `"window"` (final pass and letterbox), `scale` 1..8 for `game`. Answered by `screenshot`; an unknown `target` is answered at once with `error`. Neither target contains the editor's selection, markers or outlines. |
| host → game | `drop` | `path`, `x`, `y`, `option?` | A file was dropped on the canvas at device pixels `x, y`. A `*.prefab.json` makes an instance. `option` is a feature key or a component key. |
| host → game | `play`, `stop`, `step`, `frame` | none | Mode commands; `frame` centers the camera on the selection or the document and zooms to fit it (`Session.Frame`). `step` runs one tick in edit mode or in a paused Play. |
| host → game | `pause` | `paused` | Pause (`true`) or resume Play (`Session.Pause`): a paused Play is `TickPause` without a reset, so the game keeps drawing and `step` advances it. Answered with `mode` when it changed; ignored in edit mode. |
| host → game | `inspect` | `ids?`, `components?`, `all?`, `limit?` | Read live values: the document's objects (`ids`, else all in document order), and with `all` every other entity in index order, at most `limit` (default 100), only the component keys in `components` when given. Answered by `entities`. Works in both modes. |
| host → game | `status` | none | Answered by `status`. |
| host → game | `input` | `keys?`, `mouse?`, `pad?`, `ticks?` | Hold input in Play for `ticks` game ticks (default 1) on top of the devices (`Session.Inject`): `keys` by `input.Key` name, `mouse` `{x, y, buttons, wheelX, wheelY}` (logical pixels; buttons `left`, `middle`, `right`, `back`, `forward`), `pad` `{buttons, axes, triggers}` (buttons by their bindings name after `pad:`, axes left x, left y, right x, right y). The pad is a virtual gamepad (`editor.InjectedPad`) announced as connected the first time. A new `input` replaces what is left of the last; edit mode ignores it, Stop drops it, and a paused Play holds it until ticks run. Unknown names answer one `error` and nothing is held. |
| host → game | `camera` | `x`, `y`, `zoom` | Restore the editor camera (after a rebuild, before the document); the view is then not framed on open. Not reported back. |
| host → game | `settings` | `snap?`, `grid?`, `band?`, `showGrid?`, `colliders?`, `animate?`, `scripts?`, `post?`, `layerEffects?`, `background?`, `stage?`, `rate?`, `gizmoScale?` | `scripts` (default true) turns behaviors on or off in any stage, also during Play (`Session.SetScripts`). `animate` (default true) lets the view move on its own in edit mode and in a prefab stage; false freezes its sprite clips, animated tiles, particles and shader time there ([pacing](../guide/engine/editor.md#pacing)), and Play always animates. `rate` is `{idle?, active?, hidden?}`, the [pacing](../guide/engine/editor.md#pacing) rates in ticks per second (defaults 10, 60, 0; `.weakpixel.json` `editor.rate`); bad rates answer `error` and change nothing. `gizmoScale` is the size of the selection's gizmos, 1 (default) to 3 ([gizmo size](../guide/engine/editor.md#modes)); another value answers `error` and changes nothing. `snap` is the drag [snap mode](../guide/engine/editor.md#snapping-and-the-grid), `"pixel"` (default), `"grid"` or `"free"`; `grid` the grid (a step, or `{cellSize, origin}` as in [worlds](editor-world-protocol.md#grids); default 16), which `"grid"` mode rounds to and draws; `showGrid` shows or hides the lines (until sent, a prefab stage shows them and a world does not). A bad `snap` or a step of 0 or less answers `error` and changes nothing of that part; the others still apply. `colliders` shows (default) or hides the collider outlines of edit mode, `background` a room's background in edit mode (`#rrggbb`, `""` for the game's own `Config.Background`; Play shows the game's own, Stop the host's again; a prefab stage ignores it), and `stage` the look of a prefab stage, `{background?}` (`#rrggbb`; left out is off). Only the parts present change; a host takes them from `.weakpixel.json` (`editor.snap`, `editor.prefab`, whose `grid` it sends as `grid` when it opens a prefab), and a host may follow its light or dark appearance with `background`. In a web page the editor build's screen is transparent (`editor/host`), so the bars around the letterboxed screen show the page's own background. |
| host → game | `postEffects` | `effects` | The new `post` of `game.json`: [live post effects](script-games.md#live-post-effects). |
| host → game | `visible` | `visible` | The host shows (`true`) or hides the view: hidden, the game ticks at the hidden rate (0: not at all, until the next message) and draws nothing; shown again counts as activity. A host that never sends it is always visible. Without `visible` the message answers `error`. |
| host → game | `create` | `preset?` or `prefab?` | Make a new object at the view center from the preset key (a `Transform`, then the preset's features and start values, `god.FeatureCatalog.Apply`; id `<preset name>-<n>`), with only a `Transform` without either (id `object-<n>`), or an instance of the prefab key; answered with `create`. |
| host → game | `assetField` | `id`, `field`, `path` | A file was dropped on an inspector asset field (`field`: component, then properties); answered with `field` or `error`. |
| host → game | `scriptParams` | `path` | Read the parameters of the behavior script at `path` (an asset key, `*.gs`): answered with `scriptParams` once the script compiled, and again by itself after every reload of that file, so a host asks once per file. |
| game → host | `scriptParams` | `path`, `schema?`, `refs?`, `error?` | The [parameter schema](../guide/engine/scripting.md#in-the-editor) of the script (`script.ParamSchema`): a GOD `TypeSchema` for `Script.Params`, one property per parameter with its `default`, `x-editor` hints (`name`, `min`, `max`, `step`, `order`) and `x-enum`; an asset parameter is a string of format `asset` with its `x-asset` kind. `refs` (`script.RefSchema`) is the schema for `Script.Refs`: one nullable entity reference per `Entity` parameter, with `x-editor` `name` and `order`. `error` says why the script failed to load or compile (no `schema`), or which parameters could not be described (`schema` holds the rest). |
| game → host | `field` | `id`, `field`, `value` | Write `value` (an asset key) at `field` of object `id`. |

How the bridge runs scripts and answers `scriptParams` is in [editor-scripts.md](editor-scripts.md).

Copy, paste and duplicate (`copy`, `copied`, `paste`, `duplicate`, `createAll`) are in [editor-clipboard.md](editor-clipboard.md).

How a drop becomes an object, and which layer it lands on, is in [editor-drops.md](editor-drops.md).

## Capabilities

`ready` lists the features a host may only use, or show UI for, when the game has them, the same way as the tool protocol's [capabilities](tool-protocol.md#capabilities).
A host ignores names it does not know, and the [evolution rules](tool-protocol.md#evolution) of the tool protocol hold here too: a new feature a host must know about is a new capability, and `version` stays.

| Capability | Meaning |
| --- | --- |
| `stage.play` | The build plays its prefab stage: Play, Pause, Step and Stop work there. |
| `edit.clipboard` | [Copy and paste](editor-clipboard.md). |
| `object.parallax-panel` | The component `ParallaxPanel` exists. |
| `screenshot.capture` | The host may send `screenshot` (as in the tool protocol). |
| `game.post` | `post` of `game.json` is read; an older build refuses it. `settings` takes `post` (default false) to show these effects in edit mode too (`Session.SetPostShown`). |
| `layer-effects.toggle` | `settings` takes `layerEffects` (`Session.SetLayerEffects`). |
| `scripts.toggle` | `settings` takes `scripts` to turn script behaviors off and on. |
| `scripts.params` | The host may send `scriptParams`. |
| `world.rooms` | [World messages](editor-world-protocol.md). |
| `world.layer-hidden`, `world.collision-layers`, `world.transitions` | World messages: `worldLayerHidden`, `collisionLayers`, `transitions`, `previewTransition`. |
| `world.tile-tools`, `world.tile-selection` | [Painting](editor-world-protocol.md#painting). |
| `world.room-multi-select` | [Several selected rooms](editor-world-protocol.md#rooms). |
| `world.room-effects` | A room's `effects` are read, `clear` and `params` only; an older build ignores them. |
| `world.room-own-effects` | All of their fields, on every layer. |
| `world.layer-chunks`, `world.layer-glow` | A tile layer's `chunked` is read, and `glow` of a layer's effect draws; an older build ignores them. |
| `world.image-scroll` | An image layer's `scroll` is read; an older build refuses it. |
| `world.effect-from`, `world.one-way-tiles` | A layer's `effectFrom` and a tile layer's `oneWay` are read; an older build refuses them. |
| `world.screen-layers` | `screen` of an objects layer is read and told in `layers`; an older build refuses it. |
| `game.config` | The build reads the text of `game.json` from the page's `gameConfig`. |
| `game.post-live` | The host may send `postEffects`. |
| `game.script` | The build is the level editor of a script game (`wpix-runtime`, tags `editor`): it builds its game from the page's `gameScript`. A host puts `game.gs` on the page only when it is there; a release without it cannot open script games. |
| `game.run-world` | The build is that level editor, and the `wpix-runtime` of the same release takes `--world`, `--room` and `--spawn`. A host offers to run a chosen room only when it is there. |

Every bridge advertises `bridge.Capabilities`; the script runtime adds `game.config`, `game.post-live`, `game.script` and `game.run-world`.
