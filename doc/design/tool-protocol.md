# Tool protocol

The contract between a `wpix-editor` tool and the host that shows it: semantic controls, capabilities, messages and how they evolve.
The shell that runs the tools is in [tool-shell.md](tool-shell.md); the level editor has its own protocol ([editor-protocol.md](editor-protocol.md)).

## Why controls, not panels

A tool describes what it can change and do, never where or how a host draws it.
Studio shows playback in a toolbar and the emitters as a layer list, the native debug panel shows the same state as debugui sections, and a future host may show neither.
So the state has no sides, no collapse flags, no widget names and no role hints.
The only hints allowed describe the value: bounds, step, digits, unit, options, asset kind and a free-text hint.

## State

`Tool.State()` returns a `toolshell.State`, called every tick, so it must be cheap.

| Field | Meaning |
| --- | --- |
| `title` | The window or tab title. |
| `status` | One line of status text, `""` for none. |
| `problems` | `[{level, message}]`, `level` `error`, `warning` or `info`; a host shows an unknown level as `info`. Empty when there are none. |
| `groups` | `[{id, label, controls}]`: a semantic grouping, never a layout. |

Problems are not controls: they cannot change and have no ID.
The fx and anim tools put their findings here.

## Controls

A control has an `id`, a `label`, a `kind`, a `value` and optional constraints.

| Kind | Value | Constraints |
| --- | --- | --- |
| `number` | number | `min`, `max`, `step`, `digits` (0 rounds to a whole number), `unit` |
| `boolean` | `true` or `false` | |
| `enum` | the option ID, a string | `options` `[{id, label}]` |
| `text` | string | |
| `range` | `[lo, hi]`, never crossed | `min`, `max`, `step`, `digits`, `unit` |
| `color` | `"#rrggbbaa"` | |
| `asset` | an asset key from `options`, or `""` | `assetKind` `image` or `shader`; an option may carry a `preview` data URI for an entry the host cannot load |
| `action` | none: it is invoked, not set | |
| `readout` | string or number, read-only | `unit` |
| `collection` | the selected item's ID, or `""` | `items`, `itemFields`, `itemCommands`, `reorderable` |

`readonly` (the value shows but cannot change), `disabled` (not allowed now) and `hidden` (not relevant now) are separate flags.
All three are left out when false, so a missing flag means read-write, enabled and visible, and each state has exactly one encoding (the shell compares encoded states byte for byte).
An enum option ID is stable: reordering or adding options never changes what a stored value means, which keeps host preferences and initial values valid.
`OptionsOf` makes IDs from labels (lower case, letters, digits and dots, `-` between words), so `0.5×` becomes `0.5` and `Dark` becomes `dark`.
`State.Check` catches programmer errors: duplicate IDs, a missing label, an unknown kind, a unit on a kind without one, items on a non-collection, option previews on a non-asset, a bad problem level or a malformed collection.

### Collections

A collection is an ordered, selectable set of things from the document or the project: emitters, clips, boxes, maps, frames.
An enum is a fixed set of choices the engine defines: the playback speed, the background, the animation tool.
`""` means no selection, so no list has a "(none)" entry and no value is shifted by one.

An item is `{id, label, preview?, color?, values?}`.
Its ID is stable for the tool session and never a position, so a command sent just before a reorder cannot hit the wrong item.
`itemFields` are controls (any kind but `action` and `collection`) with one value per item in `values`; a missing value is the kind's zero value.
`itemCommands` are `[{id, label}]`; `move` is reserved and offered exactly when `reorderable` is true.
A collection without fields and commands is a plain selectable list, the common case.

## Messages

JSON objects with a `type`.
The page adapter carries them over `weakpixelHost.fromGame` and `toGame`, the same page transport as the level editor, or as JSON lines over loopback TCP for a native host ([tool-shell.md](tool-shell.md)); the messages themselves do not depend on it.

| Direction | Type | Fields | Meaning |
| --- | --- | --- | --- |
| tool → host | `ready` | `version`, `tool`, `path`, `document`, `capabilities`, `state` | First tick, and after every `open`. `tool` is `anim`, `fx`, or `view` for every previewed kind. `path` is `""` for an untitled document. `document` says the tool wants the file's text, to edit it or, for a tileset preview, to show it. The state already holds the accepted initial values. |
| tool → host | `state` | `state` | The state changed: a complete snapshot. |
| tool → host | `result` | `id`, `status`, `value?`, `error?`, `code?` | The answer to one `invoke`. |
| tool → host | `edit` | `text` | Replace the document with this text (document tools). |
| tool → host | `create` | `path`, `text`, `files` (`[{path, data}]`, data base64) | Write a new document and the files it names, asking before overwriting, then open it and close the untitled one. |
| tool → host | `open` | `path` | Ask the host to open the file at an asset key; the host decides how. Natively the status line says "Open <key> in your editor". |
| tool → host | `screenshot` | `id`, `png`, `width`, `height`, `tick`, `error?` | The answer to a host `screenshot`, or (`id` `""`) a capture the tool took itself. The content only, never the grid, overlays or panels. |
| tool → host | `error` | `message` | A message failed, or a file or asset failed to load. |
| host → tool | `set` | `id`, `value`, `request?` | Change a value; answered by `state`, or `error` and `state`, with a `request` also by a `result` of that ID before the `state`. |
| host → tool | `invoke` | `id`, `command`, `arguments` | Run an action or item command; answered by exactly one `result` in the tick that handled it. |
| host → tool | `document` | `text` | The document's current text, after `ready` and after every change. |
| host → tool | `assetsChanged` | `paths` | As for the level editor. |
| host → tool | `screenshot` | `id`, `target?`, `scale?`, `keepAlpha?`, `maxSize?` | As for the level editor; answered by `screenshot`. |
| host → tool | `open` | `path` | Show another file in the same game; answered by `ready`. Only a tool that advertises `document.open` switches files; others answer `error`. |

`hostlink.Version` (3) is sent in `ready` and shared with the editor bridge.
It is not raised for this protocol: before a public release every host is rebuilt with the engine, and features are found through capabilities instead.

### Set

A `set` is not optimistic: the host waits for the `state` that shows the accepted, possibly normalized value.
The shell validates the value against the control in the current state before the tool sees it:

- An unknown control, an action, a readout, a read-only or a disabled control is rejected.
- A number is checked against its bounds (`-3 is below the minimum 1`), rounded when `digits` is 0, and a crossed range is rejected.
- An enum value must be one of its option IDs; the shell hands the tool the option's index.
- A collection takes an item ID or `""` to select, or `{item, field, value}` to change one item's field, validated like that field's control.

A rejected value is an `error` that starts with `toolshell: <id>: `, and the next `state` shows the unchanged value.
A host that sends a `request` ID also gets a `result` of that ID (`failed` with the same error, or `succeeded`), so it can tell its rejection from any other `error` the tool reports meanwhile.

### Invoke and result

An action is not a value change, so it has its own request and answer.

```json
{"type": "invoke", "id": "r1", "command": "playback.play", "arguments": null}
{"type": "result", "id": "r1", "status": "succeeded"}
{"type": "invoke", "id": "r2", "command": "emitter.list.move", "arguments": {"item": "e2", "to": 0}}
{"type": "invoke", "id": "r3", "command": "playback.loop", "arguments": null}
{"type": "result", "id": "r3", "status": "failed", "code": "unknown-command", "error": "toolshell: unknown command playback.loop"}
```

`status` is `succeeded` or `failed`; a failure carries `error`, and `code` where a host may react differently.
`unknown-command` means this engine does not provide the command, so the host may hide it.
The shell answers a command that no enabled action and no item command offers with `unknown-command` before the tool sees it; a disabled action, an item command for a missing item or a `move` outside the items fails without a code.
Item commands are `<collection ID>.<command ID>` with `{item}`, and `{item, to}` for `move`.
Every command is synchronous, and the state it changes arrives in the next `state`, not in the result.
`view.screenshot` succeeds when the capture is requested; the PNG follows in a `screenshot` with `id` `""` on the next drawn frame.
A host that wants a correlated capture sends its own `screenshot` request.

## Capabilities

`ready` lists what the running engine and tool support, sorted.
A host uses them for UI that has no control behind it in the current state, such as a menu entry or a toolbar slot.
A control's presence is enough for everything else, so controls carry no capability requirements.
A capability with controls documents their well-known IDs, which a host may promote into native affordances; a control outside them is tool-specific and goes in the host's generic area.

| Capability | From | Well-known controls |
| --- | --- | --- |
| `view.grid` | shell | `view.grid` (boolean), `view.cell` (number, px), `view.offset-x`, `view.offset-y` (number, px) |
| `view.background` | shell | `view.background` (enum: `dark`, `black`, `gray`, `light`) |
| `view.fit` | shell | `view.fit` (action), `view.zoom` (readout) |
| `view.zoom-one` | shell | `view.zoom-one` (action) |
| `view.gizmo-scale` | shell | `view.gizmo-scale` (number, 1 to 3): the size of the tool's gizmos, as the level editor's `gizmoScale` setting. A tool multiplies its gizmo sizes and grab distances by `Shell.GizmoPx` (display scale times this value). |
| `screenshot.capture` | shell | `view.screenshot` (action) |
| `preview.playback` | fx, anim, audio | `playback.play` (action, Play or Pause), `playback.time` (readout, s) |
| `preview.stepping` | fx | `playback.step` (action) |
| `preview.speed` | fx | `playback.speed` (enum of speeds, IDs such as `0.5` and `1`) |
| `preview.scrubbing` | fx, audio | `playback.scrub` (number, s) |
| `fx.preview` | fx | `preview.overlays`, `preview.checker` (boolean), `preview.background` (asset image) |
| `fx.emitters` | fx | `emitter.list` (collection; item fields `muted` and `solo`, item commands `duplicate`, `delete`, `move`), `emitter.add`, `emitter.reset` (action), `emitter.name` (text), `emitter.layer` (number) |
| `fx.presets` | fx | `fx.preset` (enum of presets), `fx.apply` (action, applies the selected preset), `fx.keep` (boolean, keep the image and shader on apply) |
| `fx.restart` | fx | `fx.restart` (action, play from the start), `fx.live` (readout, live particles and pool size) |
| `fx.save-as` | fx | `save.to` (hidden action, arguments `{path}`: saves at once and sends `create`), `save.path` (text) and `save.go` (action), the tool's own Save as form |
| `anim.timeline` | anim | `anim.clip` (collection; item ID the tag name, `#<index>` for a repeated name), `anim.frame` (number), `anim.flip` (boolean), `anim.tool` (enum `select`, `pivot`, `hit`, `hurt`, `body`; left out for a read-only file) |

| `tileset.collision-category` | view (tileset) | No control: the engine reads the reserved tile property `collisionCategory` (`tiled.ReservedTileProperties`), so a host can offer a field for it |
| `tileset.tiles` | view (tileset) | `tile.id` (hidden readout: the local id of the selected tile, `""` for none), `tile.prop.<n>` (readout per custom property of the shown tile). The host owns the text and edits it with `tiled/tilesetedit` ([editor-edits.md](editor-edits.md)); `document` shows it unsaved |
| `map.layers` | view (map) | `objects.names` (boolean), `layer.<n>` (boolean per layer in draw order; label indented two spaces per group depth, hint the layer kind) |
| `world.maps` | view (world) | `world.map` (collection; item ID the map's asset key, `""` for none) |
| `document.open` | shell | none: the tool takes the host's `open` and switches files in place |

A tool advertises its own with the optional `Capable` interface; the shell adds its `view.*` and `screenshot.capture`, and `document.open` for a tool that can switch files (a `Closer` without a document), and sends the union.
The viewer forwards those of the previewer that shows the open file, so an Aseprite export advertises `preview.playback` and `anim.timeline`, an audio file `preview.playback` and `preview.scrubbing` (with the tool-specific `audio.loop` boolean and `audio.volume` number, 0 to 1) and a Tiled map `map.layers`.
A host recognizes a tool by its capabilities, never by its `tool` name, a file suffix or an undocumented control ID.

## Start-up and initial values

The engine never waits for the host: it starts, runs and draws without one, so the standalone `wpix-editor` works and a slow or crashed host cannot hang it.
A host that wants the preview to start with its own settings passes initial values in the bootstrap data, on the page as `weakpixelHost.initial`:

```json
{"view.grid": true, "view.cell": 16, "view.background": "light"}
```

The shell runs `Tool.Open` and the engine-side document load, then applies each value in key order through the same validation as `set`, then sends `ready` and draws the first frame.
An unknown ID, an action or a rejected value is skipped and reported once as an `error` (`toolshell: initial value <id>: ...`), and the other values still apply, so an older engine starts with a newer host's preferences.
A document the host sends after `ready` cannot be part of start-up; the host shows its own loading state until the next `state`.

## Evolution

Hosts and engines meet at different versions, so the protocol grows only by addition.

- An existing message, field, kind, capability or well-known ID never changes its meaning or shape; a new meaning gets a new name.
- New fields are optional, and leaving one out keeps the old behavior.
- A feature the host must know about is a capability.
- The engine ignores message types and fields it does not know; decoding never rejects unknown fields.
- A host ignores capabilities, message types and fields it does not know, shows a control of an unknown kind read-only with its raw value and never sets it, and invokes a newer command only when its capability is advertised.
- A host treats `unknown-command` as "not supported here", not as an error for the user.

## Native debug panel

`debugpanel` is a host like Studio, with its own layout policy keyed on group IDs.
The left panel holds `view`, `playback`, `preview`, `frames`, `info`, `show`, `layers`, `objects` and every group with a collection; every other group, an unknown one included, goes right.
The groups `advanced`, `save` and `about` start collapsed; a header then keeps what the user chose.
A collection is a scrollable list of item buttons (the selected one marked `> `, a click on it clears the selection) with a checkbox per boolean item field, and buttons for the item commands of the selected item under it (`move` as Up and Down).
Problems are a group of their own above the status line.
The panel invokes through the shell without a request ID; a failure goes to the status line like a rejected `set`.
