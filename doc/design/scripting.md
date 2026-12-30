# Scripting in the engine

How package `script` runs [goscript](goscript.md) inside a `game.Engine`, and why it is built this way.
The API and behavior are in the guide: [scripting.md](../guide/engine/scripting.md).

## Shape

`script` is an opt-in root package: it imports `game`, `god`, `goscript`, the ECS and the asset module, and `game` imports none of them (`internal/deps` checks it).
`script.Install` builds one `Runtime` per Engine and stores it as an ECS resource, so `script.System(lib, typeName)` needs no runtime argument and finds it in `Init` through `ctx.World`.
Every script of an Engine runs on the runtime's one VM, which shares one register file and frame stack.

## Decisions

- **Script systems are game runners.**
  A `script.System` is a `game.Runner` and `game.Initializer` on `game.Context`, never wrapped with `game.Wrap`, so it obeys the scene stack, `Hold`, edit mode and the time scale like a Go system.
  The runtime keeps the `*game.Context` only while a script call runs, as the context's contract requires; host functions read it from there.
- **Engine names are host names with dots.**
  The Entity type has a field per component, named by its key (`Transform`, or `mylib.Health` with a group), so `e.mylib.Health` compiles to one field access through goscript's reserved groups ([goscript.md](goscript.md#host-bindings)).
  The compiler checks component names when the script loads, so a typo is a compile error.
- **Components, resources and objects have no group unless their package or type sets one, and keys use `.`.**
  A script reads `comp.Transform` and `e.Transform`, a file `"Transform"`; a library that sets a group reads `comp.mylib.Health` and `"mylib.Health"` ([game-objects.md](game-objects.md#why-the-markers-are-shaped-this-way) has the reasons).
- **Component types live under one root, `comp`.**
  Any package can add a component group or a bare name, so `group.Name` or `Name` could one day collide with an API namespace (`input`, `math`, a game's own `game.AddScore`) or a script's names; under a root it never can, at the cost of a longer name in literals and queries.
  Reserving group names instead was rejected: a new third-party group would break scripts that used the name.
  A bare component type fits a Go type annotation (`var t comp.Transform`); a grouped one does not, because Go syntax allows only `T` and `pkg.T`.
- **Resources are reached only under `res`, read-only.**
  `res` is one host global whose fields are the registered resources (`res.Settings`, `res.mylib.Limits`); `world` has only methods.
  A field reads the World's resource on every access, because Go may set or remove it at any time, and is nil when it is not set.
  Scripts write the resource's fields through it but never create, replace or remove a resource: the field has no setter, and the compiler refuses `res.Settings = x` because it knows the global's type.
  So scripts never name a resource type, and there are no resource literals.
  Go owns when a resource exists, so there is no question whether a replace is immediate or queued, and no Go system holds a pointer that a script swapped.
  The cost is the one-line reset: a script resets fields or calls an exported Go function, and keeps its own global state in the shared bag, its top-level vars or components.
  `Get` and `Set` are reserved resource names, kept for functions under `res.`.
- **Component methods are few and written by hand.**
  `e.Transform.Teleport(pos)` is the Go method; `component-methods.go` adds each one, so a new Go method does not silently become script API.
- **Components are references into the ECS.**
  Reading `e.g.N` returns a heap host value whose pointer is the component's row in its column, found with `World.GetCompOrNil` (the pointer comes out of the returned `any` without allocating).
  The fields of each Go struct type are built once with `reflect` (offset and kind) into goscript field hooks; an access is a type check, an epoch check and a load or store through `unsafe`.
  Struct types are process-wide and cached by Go type, because goscript's host types are a process-wide table; the hooks reach the runtime through `VM.Host`.
- **References live for one call.**
  A reference carries the epoch of the outermost call that made it, in the 32 host bits of the value; the runtime numbers its calls, and a reference used in a later call fails with "stale reference".
  Within a call a reference stays valid, because every structural change from a script is queued.
  Literals carry epoch 0 and never go stale.
- **Structural changes are queued.**
  Adding, replacing and removing components, spawning and despawning go through the stage's commands, as for Go systems, so a query loop never sees half-applied changes.
  The value is copied when the script makes the change, because a referenced row may change before the stage ends.
- **Queries run on an ECS pull cursor.**
  A range loop in the VM advances one step per instruction, so it cannot drive the ECS's push iterator (`Query.Each`) without `iter.Pull`, which allocates.
  `ecs.QueryCursor` (`Query.Cursor`, `Next`, `Entity`) was added to the ECS for this, with `Query.Without`.
  The runtime keeps the cursors of the running call's loops in a slice reused from call to call, so a steady-state loop allocates nothing.
  Queries are cached per runtime by their sorted required and excluded component IDs in a fixed-size key, so `world.Query(...)` inline in `Update` is one map lookup.
- **Scripts are assets.**
  Behaviors are `*.gs` files that load through the asset server (type `script.Script`, library kind `script`), compiled on an asset worker against the runtime's environment; a version that fails to compile is kept out by the asset system, which reports it to `OnAssetError`.
  Script systems are not files of their own: they are struct types of libraries ([script-libraries.md](script-libraries.md#systems-in-libraries)).

## Behaviors

A behavior is one script per entity, named by the `Script` component ([guide](../guide/engine/scripting.md#behaviors)).

- **A runner the game places, per scene.**
  `script.Behaviors()` is a `game.Runner` like `script.System`, added by the game where it fits against physics, on the root and on each scene that has behavior entities.
  It runs the entities `ctx.Scene` owns, found with `Engine.SceneOf` ([scenes.md](scenes.md#scenes)), so a pause scene's buttons run while the game below is frozen, through the scene stack's own rules.
  The design proposal had `Install` add one dispatcher per stage; the game knowing where its behaviors run against physics was worth more than one line of setup.
  A script game gets the root's runner without a call, in the stage `game.json` names, `simulate` by default, because forgetting it fails silently and an editor can offer the stage.
  Scenes stay opt-in.
- **One Module per script and runtime.**
  Lowercase top-level vars are shared by every entity running the file, as in Go, so a script can count its bats.
  The runtime caches the module by script handle and checks the asset version once per tick; a new version gets fresh globals and rebuilt parameters, and `Spawn` does not run again, so per-entity state in bags survives an edit.
- **Parameters are swapped globals.**
  Exported top-level vars are parameters ([goscript.md](goscript.md#host-bindings)): each entity holds a value slice (one allocation when it first runs), swapped into the module's global slots around each call.
  A parameter read is a global load, and writes stay with the entity, so parameters double as typed per-entity state.
  The schema (type, default, the `+script:param` hints) is built when the module loads; bad markers and overrides go to `OnAssetError`, once per load, and keep the default.
- **The instance pointer lives in the component, checked against the entity.**
  `Behavior` carries an unexported pointer to the runner's state for the entity, so a dispatch needs no map lookup.
  A component copied to another entity (a prefab spawn, an editor copy) holds a pointer made for a different entity, which the runner ignores and replaces.
- **Despawn without ECS hooks.**
  The ECS has no removal hooks, so the runner keeps its instances in a list and, when the World's structural revision changed, calls `Despawn(self)` for those whose entity died or lost its Behavior.
  The entity may already be dead then, so `Despawn` is for the script's shared bookkeeping.
- **Events before updates.**
  The runner reads `collision.Enter`, `Stay`, `Exit` and `physics.Impact` with its own readers and calls the handlers of `Self`'s script before the `Update`s, so a runner placed before physics sees the previous tick's events and one placed after sees this tick's.
- **A switch on the runtime, not on the runner.**
  `Runtime.SetEnabled(false)` makes every `Behaviors` runner skip its runs and drop the tick's events, so an editor's script switch also stops a game's own runner, wherever it was added.
  The instance list is kept, so turning it on again spawns and despawns what changed meanwhile.
- **Data bags are dicts in a component.**
  `ScriptData` holds a goscript dict; GOD files write it as a JSON object of plain data, and its schema is only its Go type, because its shape is the game's.
  `e.ScriptData` on an entity without one creates the dict and queues adding the component; the runtime remembers it for the rest of the tick, so a second read before the stage ends finds the same dict.
  The shared bag `res.ScriptData` is a resource `Install` creates.

## Entity and asset parameters

- **Entity parameters live in `Behavior.Refs`, not in `Params`.**
  Object ids exist only while a document is decoded, so a free-form `Params` value cannot hold one; `Refs` is a `map[string]ecs.Entity`, whose schema lets `god` map ids on load and save, prefix prefab part ids, and lets editors rename references, all with the code entity fields already use.
- **Asset parameters are keys the runtime loads.**
  The kind of a parameter depends on the script, so the room's resolver, which reads kinds from static schemas, cannot load them; the runner loads each key once into a runtime scope and keeps it while the runtime lives.
  Releasing assets on script reload is left until it matters.
- **Asset handles are inline values.**
  A handle is `struct{ asset.Ref }`, eight bytes, copied into the value as raw memory, because the asset module keeps the fields of `asset.Ref` unexported; the size is checked at start.
- **Entities in bags use a `$entity` wrapper.**
  A bag's shape is the game's, so its schema cannot say where entities are; the type marker `+game:entityrefs` puts `x-entity-refs` in the schema, and the `god` codec rewrites every one-member `{"$entity": ref}` object inside such a value, still driven by the schema.
  Decoding has no runtime, and each runtime has its own `Entity` script type, so a decoded bag holds process-wide placeholders that the runtime swaps for its entities when a script first reads the bag.

## Engine API

The engine namespaces and exported game functions of the [guide](../guide/engine/scripting.md#engine-namespaces).
Scenes, rooms, effects, speech, collision, physics and debug drawing: [script-engine-api.md](script-engine-api.md).

- **Generated glue, not reflection.**
  `wpix gen` has a second pass that reads `+script:export` on package-level functions and writes `zz__script.go`: one typed glue function per export that checks and unpacks the arguments with a `bind.Args`, calls the function and packs the results, and an `init` that registers them with `bind.Register`.
  A call therefore costs what a hand-written host function costs and allocates nothing the Go function does not; `reflect` runs only once per struct type, when `Install` builds its script type.
  The marker follows the generator's syntax (`+script:export:ns=game,name=Score`), not the space-separated form of the design proposal.
- **Package `script/bind` sits between the glue and the runtime.**
  The glue of a game package cannot import `script` without a cycle once `script` imports the engine's own exports, so it calls `bind`, which reaches the running `Runtime` through the VM's host as an interface (entities, handles and keys, struct values).
- **The engine's exports live in `script/api`.**
  Thin functions there take `*game.Context` and call the subsystem, so `sound`, `camera` and `prefab` import neither `game` nor `script`; `script` imports `script/api` for its registration.
  `input.Player` values and `log.Print` are written by hand in `script`: a Player is an inline host type with methods, and `Print` takes values of any type.
- **Keys resolve through one map per runtime.**
  A handle parameter takes a key, looked up in a map keyed by handle type and string, which allocates nothing once loaded.
  The design proposal cached constant keys in the call site's constant slot; the map lookup was enough to reach 0 allocations and needs no change to the VM.
  Action names resolve the same way, through `input.Actions.Lookup`.
- **Constant keys are loaded with the script.**
  The compiler records the constant string arguments of calls to host functions (`Program.HostConsts`).
  The script loader loads those of handle parameters into a scope the `Script` owns, and systems and behaviors start a new version only when that scope is done.
  Asset dependencies of the asset module need a Go type per dependency, which the script cannot name statically, so the scope stands in for them.
- **Spawns return their entity.**
  The Weakpixel ECS can reserve an entity (`World.ReserveEntity`) without touching an archetype, so a running query is unaffected; `ctx.Spawn`, `world.Spawn` and `prefab.Spawn` reserve the handle now and create the entity in the queued command (`World.SpawnReserved`, `prefab.Store.SpawnReserved`).
  Reading a reserved entity fails with its own message; assigning its components queues after the spawn.
- **Tweens name the field with a selector on the component type** (`comp.Parent.Local.Pos`, decided 2026-12-10, plan 069), never with a string, like components themselves.
  The selector is a `goscript.Type.TypeSelect` hook on the component type; deeper steps go through the field value's `Select` hook, because their names are known only at run time.
  The compiler rejects a name that is not a field of the component, so most typos fail when the script compiles.
  Each field value is resolved once and cached per component and path, so selecting it allocates nothing; its lens is built on the first tween and shared by every script.
  Fields that have an engine lens (`Transform.Pos`, `Scale`, `Rot`, `Sprite.Tint`, `KinematicTarget.Target`) use it, so a script tween and a Go tween on them overwrite each other; other fields get a `tween.FieldLens` ([simulation.md](simulation.md#tweens)).
  A tween value is an inline `tween.ID`, and its methods set the options through `Tweens.Builder(id)`, so a chain of options allocates nothing.
  `OnDone` runs the script function as an outermost call with a context the runtime keeps for callbacks (the starting scene, the engine's clock and `Engine.Tick()`), because the tween system runs outside any game system.
  `EaseFunc` is not offered: it would call the VM once per row and tick.
  Starting and completing one tween costs about 100 ns from Go and 340 ns from a script, with an engine lens or a field lens alike (`BenchmarkTweenStart`, best of 8 runs, 2026-12-10); the script call and its argument checks make the difference.

## Measured costs

`script/bench_test.go`, median of 3 to 5 runs, Intel Xeon 2.1 GHz, 2026-12-04:

| Benchmark | Script | Go (`ecs.View2`) | Ratio |
| --- | --- | --- | --- |
| Move 1000 entities: query, two component reads, a vector multiply-add and a write each | 0.17 ms | 0.007 ms | 25x |
| The same as 1000 behaviors: one `Update(self, dt)` call per entity with a parameter swapped in | 0.25 ms | 0.007 ms | 35x |

Neither allocates.
Each component access is one `GetCompOrNil`; the per-archetype column cache of the original design (a component the query names read straight from its column) is the next optimization, worth doing once a behavior-heavy benchmark shows it matters.

## Not built yet

- The bag in the editor's inspector.
- Scene scripts, the per-archetype column cache.
