# Scenes, rooms and the startup screen

Design of the scene stack (`game`), room transitions (`room`) and the startup screen.
The API is in the [engine guide](../guide/engine/engine.md#scenes) and [rooms.md](../guide/engine/rooms.md).

## Startup screen

The startup screen ([guide](../guide/engine/dev-tools.md#startup-screen)) lives in `game` because it draws with Ebiten.
Its timing is a small Ebiten-free state machine (`startupSeq`) tested on its own: a screen starts leaving once its `Duration` minus the fade has passed (or on a skip), and the last one only once the initial load is done, so a fast load ends exactly at `Duration`.

While it is up, the stage runners (see [Scenes](#scenes)) run only the engine's input system, so device state stays current for the skip press.
The press is read from the router's raw frame as the change from nothing held to something held.
The screen is drawn in `DrawFinalScreen` at window resolution, so a large image stays sharp in a small logical resolution, and `Draw` skips the half-loaded game.
Time is the fixed tick, unscaled ([time.md](time.md)), which keeps tests deterministic.
Everything is dropped when the last screen ends, so the steady-state tick stays 0 allocs; the readiness check walks scope closures and may allocate, only while the screen is up.

The default image is a JPEG re-encode of the original artwork (720x720, quality 85, about 50 KB; `images/weakpixel-screen.png` is a 640x640 palette PNG of about 165 KB for the README); `game/startup/README.md` says how to redo it.

## Rooms

Package `room` moves the game between the rooms of its [worlds](worlds.md) through exits ([guide](../guide/engine/rooms.md)).
It sits on top of `game` and is opt-in.
Decisions:

- **Exits and spawns are GOD components**, so the editor validates and places them with prefabs and overrides.
- **The entering edge comes from the start-of-tick position.**
  The engine records `Transform.Prev` before the game's systems, and the director runs in `StagePost`, so `Contains(Pos) && !Contains(PrevPose().Pos)` is "walked in this tick" with no per-traveler state.
  A traveler created or teleported during the tick has no previous position, so it has not walked in and does not fire.
  Placing sets both, so a spawn inside an exit does not fire it.
- **Load once covered.**
  The target room loads when `Out` ends, not during it: it spawns at its world position and would show through a half-covered old room.
  The swap (take the travelers out with `Room.TakeObjects`, unload, `OnEnter`) happens as soon as the room is ready.
- **A traveler leaves with what hangs on it.**
  An object of the old room stays alive when its `Parent` chain reaches a traveler, so the parts of a hero's prefab come along.
  Its assets come along too: before the unload, the director walks the components of those entities, loads every handle whose kind the component schema names (`x-asset`, through `assetkind`) into a fresh director scope, and releases the previous one.
  Loading a loaded key only adds an owner, so this costs nothing at run time and needs no list of handle types.
- **A room does not spawn a living traveler again.**
  `Room.TakeObjects` notes the record of each object that leaves, with the traveler as its owner, and a later load leaves those records out while the owner lives.
  Filtering before the spawn means that no system ever sees a second hero, which deleting it afterwards could not promise.
  References to a left-out object go through `god.DeserializeWith` to the entity that is alive.
- **Rooms side by side do not share names.**
  Several rooms can be loaded at once, so a spawn point is looked up among the target room's objects and not in the whole World.
- **Bounds before `OnEnter`.**
  The engine sets the camera bounds when the new room spawns, and `OnEnter` runs after that, so bounds a game sets win.
- **Four moments, two of them events.**
  Load, leave, enter and unload are the same for a transition and for open borders, only spread out in time.
  `OnLoad` and `OnUnload` are callbacks alone, because state has to be read before the unload and written before the first tick.
  `Left` and `Entered` are sent as events after their callbacks, so music, the HUD and saving each listen on their own.
  A held stage misses events, so the director also keeps the last ones with a count, which the behaviors read.
- **Hold only simulate, in every scene.**
  `Engine.Hold` skips `StageSimulate` alone, so tweens, the follow camera and input keep running and transitions can animate with them.
  It holds every scene, a menu pushed during a fade included; no game needs a menu that simulates during a fade, and a per-scene hold would be one more case in the stage runner.
  A covered director stops with its scene, so a transition waits under a pause menu.
- **Shader transitions borrow a post pass** that the director appends at `Begin` and removes at `End`, and find again by shader handle if game code changed the chain.
- **Exits choose a transition, files define it.**
  `game.json` lists transitions once and exits name them; there is no default per room or per world.
  A transition has its own durations because a dissolve and a fade need different ones, and exits have none, since a second entry with the same shader does the same.
- **The editor previews with the director's own transitions** (`Rooms.Preview`), so a preview cannot differ from the game.
  It moves the camera to another room at the swap, because a dissolve from a room to itself shows nothing.
- **The timing is a separate state machine** (`seq`, one event per tick), tested without an engine.

Rooms remember objects that carry `Remember` ([guide](../guide/engine/rooms.md#rooms-that-remember), `runtime/room/memory.go`).

- **Opt-in per object.**
  Remembering everything would bring back half-dead enemies at odd places.
- **Deleted or not, and the script's parameters.**
  Parameters are the typed state of one entity and plain data already, so a chest needs one var and no save call.
- **The state is merged into the record before the objects are read** (`tilemap.SpawnOptions.Saved`), so nothing shows for a tick that should be gone, and `Spawn` of a script sees the values.
- **The director keeps it, not the engine.**
  `LoadRoom` is also what the editor uses, and there a room must be as in its file.
- **`Forget` also keeps the loaded rooms from saving.**
  Otherwise a new game that starts from inside a room would bring that room's old state back at the unload.

Open borders ([guide](../guide/engine/rooms.md#open-borders)) have the same director move the hero without a transition.
Decisions:

- **A setting of the world file, not of the game.**
  Which rooms connect is level design, so `borders` sits on the world with a room override, like the camera block, and the editor can show it.
- **The layout is a pure function of the world document.**
  It holds the rectangles, the links and the groups that links join, is made once per world version, and is tested without an engine.
- **Load by distance to the view, not to the hero.**
  What must never show is a room that is not there, and the view decides that, zoom included.
  One room loads at a time, and the engine reads its objects a little in every tick (`tilemap.SpawnOptions.Gradual`, `Config.CommitBudget`), because reading their JSON is nearly all of what a spawn costs.
  The entities still appear in one tick, so no system ever sees half a room; `god.Decoder` holds the read components until then, and resolves entity references only at the spawn.
  A room the hero reaches early, and one behind a transition, is read at once (`Room.Hurry`).
  In Chromium the slowest tick went from 11 to 2.6 ms for 32x32 cells with 20 objects, and from 42 to 5 ms with 100.
- **A late room holds the game** instead of letting the hero fall through a floor that is not there yet.
- **Neighbors run.**
  A pause per room would need every system to know rooms; a script or system that cares compares two rooms.
- **An object keeps its own room loaded while it is near the view.**
  Moving a chasing enemy to another room would need a second owner for its record and assets, as a traveler has.
- **The view's limits are a rectangle of their own**, `Rig.Reach`, so the zoom modes and the static mode keep the room's `Bounds`.
  It goes two views past the hero, so an edge near the view does not move at the moment the current room changes.
  Changes that do show are eased per edge and only inside the area near the hero, so a very tall room does not pull the camera up at once.
- **Only the current room draws backdrops**, since each covers the screen, and they count their copies from the world's origin, so the same sky lines up.

- **A slide is an open border whose camera waits.**
  `"slide"` is a value of `borders`, not a transition of an exit, because nothing is covered, the rooms are the neighbors that are loaded anyway, and the hero is not placed.
  The view limits stop at such a border, the crossing holds the game, and `camera.Rig.Glide` moves the camera to its place in the new room.
  The glide is part of the camera, not of the director, so it ends exactly where the follow mode, the limits and the zoom of the new room put the view.

Not built: a crossfade between skies, preloading during `Out`, an editor gizmo beyond the debug shape.

## Scenes

`game.Scene` stacks the top-level screens of a game ([guide](../guide/engine/engine.md#scenes)).
Decisions:

- **One World, scene-owned systems and entities.**
  Resources (camera, tweens, input router, assets) stay shared, and moving the hero between scenes needs nothing.
  Isolation comes from ownership and from which systems run, not from separate storage.
- **The root scene is the Engine's own systems.**
  `Engine.AddSystem` fills the root, which is always the bottom of the stack, so a game without scenes changes nothing.
  It follows the same rules as any scene below the top: a pause scene with `UpdateBelow: false` freezes it.
- **Applied between ticks.**
  `Push`, `Pop` and `Replace` queue; `Update` applies the queue at its start, after the Tool tick and before the schedule runs.
  A scene's runners are initialized outside the schedule (which can only append, and initializes what it was built with), with a context built for that call, so the first push of a scene before the very first tick runs `Init` before the root's.
- **One runner per game stage.**
  The schedule is built once, so each of the four game stage slots holds one stage runner: the slot's engine runners (the input system; tweens and the follow camera), then a list rebuilt when the stack changes: the root's runners, then the active scenes', and for the input stage only those allowed by `InputBelow`.
  Active and editing lists (for a Tool's pause, split once per rebuild by `EditRunner`) are precomputed, so a tick allocates nothing.
  A pure function of the stage, the Tool pause, the startup screen and `Hold` picks what the runner runs (all, the `EditRunner`s, the engine's input system, or nothing), so the rules have one home in the code; its test mirrors the guide's [what runs when](../guide/engine/engine.md#what-runs-when) table row for row.
  It is read when the stage runs, so a `Hold` taken in `StageInput` holds the same tick's `simulate`; a tick costs one switch per stage.
  Earlier the Tool pause, the startup screen and `Hold` were three nested wrappers, two of them installed only on demand; adding a stage or a control meant another wrapper.
- **Which scene owns an entity is a map.**
  `Engine.SceneOf` serves systems that run per scene, such as script behaviors.
  The Engine maps the entities of pushed scenes to their scene, filled by `Scene.Own`, `ctx.Spawn` and the objects and map layers of the rooms a scene loads, and emptied when a room unloads or the scene pops.
  The root's entities are not in it, so a game that never pushes a scene with entities pays one length check per lookup; an owner component would have cost every scene entity an archetype move.
- **Engine stages are not per scene.**
  Assets, snapshot, tweens, camera follow, animation, particles, extraction and audio run once, as under `Engine.Hold`.
  A pause scene stops them through the one game clock (`SceneOptions.PauseTime`), not per scene; see [time.md](time.md).
- **Drawing below by a layer floor.**
  Everything draws into one queue and an entity does not know its scene, so `DrawBelow: false` uses the scene's `Layer`: `Queue.Sort` drops the items below the floor of the topmost such scene (counted as culled), one compare per item and no change to the extract systems.
  The cost is the layer-band convention in the guide.
- **Rooms** take an optional scene (`room.Config.Scene`): the director is added to it and rooms load through it, so replacing the gameplay scene unloads the room.
  Editor and Tool need nothing: the editor opens documents in the Engine (root-owned) and scenes keep their stack while a Tool pauses.

Not built: one World per scene and scene-local resources, scene transitions (use `PostChain.Fade` or rooms), a clock per scene ([time.md](time.md)), saving a popped scene's state, scenes in GOD files.
