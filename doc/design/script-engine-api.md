# The engine API in scripts: scenes, rooms, effects, speech, collision and physics

How scripts reach the engine beyond the first namespaces of [scripting.md](scripting.md#engine-api), and why it is built this way.
The calls are listed in the guide: [engine namespaces](../guide/engine/scripting.md#engine-namespaces).

## Shape

Most namespaces are thin Go functions in `script/api`, marked `+script:export` like the first ones, each taking the script call's `game.Context` and calling the subsystem the way a Go system does.
What needs the runtime's own state is hand-written in package `script`: room handles, the ranged collision queries and the speech event constants.

## Decisions

- **Scenes by name.**
  Scripts cannot build a `game.Scene` (its systems are Go), so they name one.
  `Engine.AddScene` keeps a registry by name, and `scene.Push`, `Replace` and `Pop` queue the same changes as the Go calls.
  Go games build scenes in Go; a script-only game describes them in `game.gs` ([script-games.md](script-games.md)).
- **Rooms are handles, not references.**
  A `Room` value of `room.Load` is an inline slot and generation into a table of the runtime.
  A room can go away without the script (the pop of its scene), so every use checks `Room.Unloaded` and a stale handle reads as not loaded instead of reaching an unloaded room.
- **Rooms through a resource.**
  `room.Install` sets the director as a World resource, so the exports find it from the context without a global.
  `room.JustEntered` polls `Rooms.EnteredTick` instead of reading the `Entered` event, because an event reader would consume the event for every other script; it is true in the tick of the swap and the next, the window in which events are readable.
  The behavior hook `RoomEnter` compares the director's count instead (`Rooms.LastEntered`), because a transition holds the simulate stage longer than an event lives.
  `RoomLeave` cannot wait for the next Run: a transition unloads the room before it. The runtime calls it from the director's `Rooms.BeforeLeave`, while the room's entities still live.
  A `Room` keeps its slot, so two values of one loaded room are equal, and `room.Unload` refuses a room of the director.
- **Another world has its own call.**
  `room.GoToWorld(world, id, spawn)` names the world of the next room; `room.GoTo` stays as it is.
  An optional fourth argument would make `GoTo` harder to type-check and to document, and a world change is rare enough to name.
  A game opens in a room with `engine.StartWorld` in `game.gs`.
- **One-shot effects despawn themselves.**
  `particles.Play` spawns an entity with `ParticleEmitter.DespawnOnDone`, a field the particles system honors for Go games too, so nothing in the script runtime has to watch the effect.
- **Optional fields are scriptable.**
  Pointer fields to scalars, `Vec2` and `Color` read as `nil` or the value.
  An assignment points the field at a new value instead of writing through the pointer, because copies of a component (prefab spawns) share their pointers.
- **Collision queries run to the end at the call.**
  The Space's queries are Go iterators; pulling them one item at a time from the VM would need `iter.Pull`, which allocates.
  A query fills a list owned by the running call instead (one per open loop, reused like query cursors), so a loop allocates nothing once the lists have grown.
  The Space only changes when the collision system runs, so the snapshot is what a Go loop would see.
- **Raycasts return four results, not a struct.**
  A struct result allocates its copy, and raycasts run every tick.
  The zero entity of a tile hit is `nil`: exported functions now return the zero `ecs.Entity` as `nil`, matching arguments, where `nil` is the zero entity.
- **Move options live on the entity.**
  `MoveAndSlide` options would be a struct argument, which allocates per call, and the pixel remainder needs a home between calls anyway.
  `physics.Mover` holds both; `physics.MoveAndSlideMover` reads it, and the editor's Mover feature authors it.
- **Gravity and time are functions, not resources.**
  The values belong to the physics system and the engine, which check them, so `physics.SetGravity` and `time.SetScale` are calls like those of `camera`.
  `physics.NewSystem` puts the system into the World as a resource (`physics.Of`), so the exports and the editor find it.
- **A freeze ends by itself.**
  `time.Freeze` counts down in the engine, because the entity that would set the scale back can be deleted during the freeze.
- **`Impact` takes as many arguments as the script declares.**
  The runner passes the speed and the normal only to a function with parameters for them (`Func.NumParams`), so scripts that only need `self` and `other` stay short.
- **Speech events reach behaviors.**
  A behavior gets `Speech(self, kind, line)` for the events of its entity, read like the collision events, with the kinds as constants `speech.Started` to `speech.DialogueFinished`.
- **Debug drawing is immediate.**
  `gfx.DebugDraw` collects outlines for one tick and the debug overlay draws and clears them.
  It collects only while the overlay is on, so debug calls left in a game cost a branch.
- **Errors, not panics.**
  Subsystem calls panic for programmer errors (a dead entity, a missing component, `Speech.Say` without a voice).
  The exports check those cases first and return script errors naming the call, and a subsystem that is not installed (rooms, speech) fails every call with a message saying so.
  Collision is always there: `collision.SpaceOf` makes the Space on first use, so queries without a collision system find nothing.

## Ebiten in scripts

The `ebiten` namespace gives scripts the window, the cursor, raw input and timing.
The calls are listed in the guide: [Ebiten in scripts](../guide/engine/ebiten.md).

- **One namespace with Ebiten's names.**
  A script author finds the call in Ebiten's documentation and writes it unchanged (`ebiten.SetWindowPosition`, `ebiten.IsKeyPressed(ebiten.KeySpace)`).
  The edge helpers of `inpututil` (`IsKeyJustPressed`, `KeyPressDuration`) are in the same namespace, because scripts have no second import to reach them.
- **No deprecated Ebiten API.**
  A name that Ebiten marks `Deprecated` is not offered, and the replacement it names is.
  A test reads Ebiten's sources from the module cache and fails when a script name is missing from Ebiten or is deprecated there, so an Ebiten upgrade cannot leave one behind.
  `Quit` is the one name that Ebiten does not have.
- **Written by hand, not exported.**
  The arguments are enum types that `bind` has no kind for, so the calls live in `script/ebiten*.go` instead of `script/api`.
- **Each Ebiten enum is a script type.**
  `ebiten.Key`, `MouseButton`, `StandardGamepadButton`, `StandardGamepadAxis`, `CursorModeType`, `CursorShapeType` and `WindowResizingModeType` are inline host types, so the compiler rejects a mouse button where a key goes and `print` shows the name.
  Their bits are the engine's own values (`input.Key`, `input.PadButton`, `game.CursorMode`), which keeps Ebiten out of `script`; tests pin every table to Ebiten's constants.
  `KeyShift`, `KeyControl`, `KeyAlt` and `KeyMeta` stand for the left or the right key.
- **Raw reads come from the router's frame.**
  They see what actions see: an editor's input filter, a blurred window and a replay apply, and every system of a tick reads the same state.
  The router counts consecutive ticks per key, mouse button, pad button and touch, so durations are exact in replays, and it keeps the previous frame for the edges.
  The counters of a pad follow its device id, not its slot, because a disconnect shifts the slots.
- **The window is an interface.**
  `game.Window` is what scripts and the runtime change; the default is Ebiten's window, and an engine with a `Tool` gets a `game.MemoryWindow` that only remembers.
  An editor keeps its own window, `ebiten.Quit` does not end it, and a game that goes fullscreen still runs in it.
  `script`, `script/api` and `scriptgame` import no Ebiten.
- **`game.gs` records the setters.**
  A setter in `main` becomes a `script.WindowOp`, a comparable value, one per kind with the last call winning.
  `wpix-runtime` applies the ops before the window opens, and after a restart only the ones whose call changed, so a window the player moved stays.
  `ebiten.SetWindowTitle` and `ebiten.SetWindowSize` write the fields of `engine.Title` and `engine.Window`.
  Calls that need a running game are registered in `main` too and fail with a message that says so, which beats `undefined`.
- **Gamepads use the engine's device ids**, numbers from 16, and only the standard layout.
  `VibrateGamepad` takes flat arguments, because Ebiten's options struct would allocate.
- **Lists are appended to, not reused.**
  The `Append...` calls append to the list a script passes, like Ebiten's.
  A goscript list cannot be emptied without a new one, so a call every tick costs the list and nothing more.
- **Left out.**
  Drawing, because the renderer owns the frame.
  `RunGame`, `SetMonitor`, `SetScreenTransparent`, window icons and mouse passthrough, because they are startup or host concerns.
  `SetTPS`, `SetMaxTPS` and `SetFPSMode`, because the fixed step, the router's tick counts and recordings assume one rate (`engine.TPS` sets it).
  Text input and dropped files.
  Raw gamepad buttons and axes, which a bindings file's `padraw:` controls cover.

## The API for tools

An editor's completion lists the script API from the registration itself, so it keeps no second list that could drift from what a running game offers.

- **The environment lists itself.**
  `goscript.Env.Symbols()` returns every host function, global and named type with the fields and methods of their types, and `Env.Doc` gives a name its doc.
  Signatures and types are derived from the registered `Signature`, `Field.Type` and `MethodTypes`, never written twice.
- **`script.Symbols()` is the engine's whole API.**
  It builds a scratch runtime's environment once (no engine, nothing runs) and leaves out the fields of `Entity`, which are the components again.
  Built-ins come from `goscript.Builtins()`.
- **Every name has a doc.**
  Exported functions carry the first paragraph of their Go doc comment, which `wpix gen` writes into `bind.Func.Doc`.
  The `ebiten` calls get theirs at registration, the other hand-written names from one table in `script/api-docs.go`.
  A member of a global is documented on its type (`World.Query` documents `world.Query`).
  A test fails for a name without a doc and for a doc of a name that is gone; components and resources are exempt, because tools read them, docs included, from the game's GOD files.
- **What a tool cannot see.**
  The process only knows the components and resources it links, and not the functions a game adds through `script.Config.Env` or its own exports.

## Namespace imports

`import eb "ebiten"` names an engine namespace under a name of the script's choice.
A path without a slash is a namespace and a library path always has a slash, so the two never mix up, and the loader that reads a script's imports skips the namespaces.
The compiler resolves `eb.X` to the namespace's function, constant or type, so the alias costs nothing at run time.
The namespaces stay predeclared, because libraries and old scripts use them bare; an import that is written must be used, like a library import.
The rule covers every engine namespace and the `engine` namespace of `game.gs`.

## Not built yet

- A general event API for scripts (a game's own events).
- Debug text, physics impulses, tile queries by cell.
