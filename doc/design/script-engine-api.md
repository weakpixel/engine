# The engine API in scripts: scenes, levels, rooms, effects, speech, collision and physics

How scripts reach the engine beyond the first namespaces of [scripting.md](scripting.md#engine-api), and why it is built this way.
The calls are listed in the guide: [engine namespaces](../guide/engine/scripting.md#engine-namespaces).

## Shape

Most namespaces are thin Go functions in `script/api`, marked `+script:export` like the first ones, each taking the script call's `game.Context` and calling the subsystem the way a Go system does.
What needs the runtime's own state is hand-written in package `script`: level handles, the ranged collision queries and the speech event constants.

## Decisions

- **Scenes by name.**
  Scripts cannot build a `game.Scene` (its systems are Go), so they name one.
  `Engine.AddScene` keeps a registry by name, and `scene.Push`, `Replace` and `Pop` queue the same changes as the Go calls.
  Scenes are still built in Go; describing them from a script belongs to the script-only games work.
- **Levels are handles, not references.**
  A `Level` value is an inline slot and generation into a table of the runtime.
  A level can go away without the script (the pop of its scene), so every use checks `Level.Unloaded` and a stale handle reads as not loaded instead of reaching an unloaded level.
- **Rooms through a resource.**
  `room.Install` sets the director as a World resource, so the exports find it from the context without a global.
  `room.JustEntered` polls `Rooms.EnteredTick` instead of reading the `Entered` event, because an event reader would consume the event for every other script; it is true in the tick of the swap and the next, the window in which events are readable.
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
- **Speech events reach behaviors.**
  A behavior gets `Speech(self, kind, line)` for the events of its entity, read like the collision events, with the kinds as constants `speech.Started` to `speech.DialogueFinished`.
- **Debug drawing is immediate.**
  `gfx.DebugDraw` collects outlines for one tick and the debug overlay draws and clears them.
  It collects only while the overlay is on, so debug calls left in a game cost a branch.
- **Errors, not panics.**
  Subsystem calls panic for programmer errors (a dead entity, a missing component, `Speech.Say` without a voice).
  The exports check those cases first and return script errors naming the call, and a subsystem that is not installed (rooms, speech) fails every call with a message saying so.
  Collision is always there: `collision.SpaceOf` makes the Space on first use, so queries without a collision system find nothing.

## Not built yet

- Scenes and their systems described from a script.
- A general event API for scripts (room changes beyond `JustEntered`, a game's own events).
- Debug text, physics impulses, tile queries by cell, time scale from scripts.
