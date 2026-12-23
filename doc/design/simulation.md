# Particles, tweens and hierarchy

Design of the runtime packages `particles`, `tween` and `hierarchy`.
The renderer they feed is in [engine-renderer.md](engine-renderer.md).

## Particles

`gfx.ParticleEmitter` (a handle to a `*.fx.json` effect) is drawn through the batched quad path, so the renderer needed nothing new ([guide](../guide/engine/particles.md)).
Decisions:

- **Particles are not entities.**
  Thousands of short-lived entities would churn archetypes and need deferred deletes.
  A pool is a reused slice with swap-remove, owned by `particles.System` (one pool per emitter entity); the component stores only a runtime pool id.
- **Plain `KindSprite` items, no new kind.**
  `particles.Extract` pushes one item per live particle and the batcher merges them.
  If profiles show the 120-byte item copy matters (see [Items and sorting](engine-renderer.md#items-and-sorting)), a span item that carries many quads is the follow-up.
- **Deterministic randomness.**
  Each pool owns a `math/rand/v2` PCG seeded from `Seed` or the entity, so frame-log and replay comparisons stay meaningful.
- **Pool lifecycle without hooks.**
  The system marks the pools it sees in a tick and releases the unseen ones (deleted entity, removed component).
  A pool records its owner entity, so a copied `Pool` id (a cloned entity) gets its own pool instead of sharing one.
  Released pools go to a free list and keep their buffers.
- **Schedule slot.**
  The system runs in the `anim` stage after the `AnimationSystem`, which keeps running under `TickPause`, so effects play live in the editor; the extract runs in `render-prepare` right after the `SpriteExtract`.
  It advances by the game clock's delta and keeps its pools without spawning at a zero delta ([time.md](time.md)).
- **The effect is an asset.**
  A `*.fx.json` file (kind `effect`) holds one to eight emitters, so effects are shared, hot-reloaded and edited as files; the component keeps only per-instance state (layer, seed, stop).
  **Several emitters, one entity:** the system keeps one pool per entity with a lane (buffer, cycle time, burst, rate carry, random stream) per emitter, so stopping, moving and overriding an effect is one operation.
  Instance overrides apply to every emitter; per-emitter overrides are not built.
  `Live` is the sum and `Done` the conjunction over the lanes, `Time` is the first lane's. Emitter `i` seeds with a value derived from the seed and `i`, so equal emitters do not spawn identical particles.
  A hot reload restarts a lane when its cycle key changed and the whole pool when the emitter count changed.
  Extract queues each lane at the component's `Layer` plus the emitter's `layer`.
  A cap of eight bounds the pool memory (each lane has its own `max`).
  Editing a file restarts a pool only when a key that shapes the cycle changed (duration, loop, burst, max, shape, shapeSize); other keys apply in place so live particles survive a drag in the tool.
  The file is not a prefab, so it has no variants.
- **The file format is its own package.**
  `particles/fxfile` holds `Emitter`, `Spec`, `Decode` and `Encode` and imports only `gfx` and `xmath`, so the `fx` tool and `wpix mcp` check effects exactly as the loader does without linking Ebiten (as `anim/animfile` does for animations).
  It sits under `particles` because the format belongs to that runtime package.
  It keeps the `gfx` blend, shape, color and vector types instead of its own, so the `gfx.ParticleEmitter` overrides and the emitter share one type; a stdlib-only copy would make `gfx` import the format package.
  Defaults stay where they are applied: the simulation reads a zero value as its default, `fxfile` only documents them.
- **Rate is accumulated, not rounded**; spawns beyond `Max` are dropped, not queued.
- **Per-instance overrides are flat optional fields.**
  `gfx.ParticleEmitter` has one pointer field (`omitzero`, `nullable` in the GOD) per `Emitter` value, nil meaning "from the effect", so a file lists only what it overrides.
  A nested `Overrides` struct would add a JSON level for nothing, and a bitmask beside value fields would list every value in every file.
  `Sprite` and `Shader` are handles (the asset marker needs a non-pointer), so the zero handle means "from the effect".
  `particles.System` resolves the emitter every tick instead of caching (about 30 nil checks and a copy, 0 allocs): a base or override change of a cycle key then restarts the pool through the existing `cycleKey` comparison, and every other value applies at once.
  Pointees are immutable because clones share them.
  The fx tool edits the file, not instances.
- **The Transform applies at spawn.**
  `Rot` and `Scale` place each new particle (direction, shape, start rotation, size); live particles don't follow later turns or scaling, and `Local` follows position only.
  Following rotation would need emitter-frame offsets and blended rotation in the interpolation, which no effect has needed yet.

Not built: flipbook particles, curves and gradients, collisions, sub-emitters, trails, prewarm, editor gizmos for the spawn shape.

## Tweens

Package `tween` animates component fields ([guide](../guide/engine/tweens.md)).
It follows the particles' "state owned by a system, outside the World" pattern.
Decisions:

- **Tweens are not components.**
  A `Tweens` resource owns every running tween, so there is no archetype churn per tween, no slot limit per entity and nothing in the GOD, the files or the inspector.
  Tweens are runtime behavior started by code or by the `TweenMotion` component, which is data that describes one tween and is started once.
- **Authored motion is data plus one system.**
  `motion.Tween` names a field by component key and path, an end value in JSON, an ease and a loop, so the Inspector shows plain fields and the file stays readable.
  `motion.System` resolves the field once through `motion.TargetOf`, which hands out the engine's own lens for the fields that have one and one shared field lens for the rest, so scripts, Go code and files overwrite each other.
  It runs in the camera stage right before `tween.System`: physics has run once, so a `KinematicTarget` already holds its body's position.
  An empty `Field` means the position, chosen from what the object has, and an empty `Value` of a position is a 96 unit move, so a new motion is visible and its editor handle has a length.
  A tween that cannot start is reported once and never retried.
  A kinematic body on a child the hierarchy places is refused, because physics and the hierarchy both place it; carrying riders on such a body would need physics to compute its target from the parent's world transform and write `Local` back.
- **Typed lenses, one pool per lens.**
  A `Lens[C, V]` holds a getter and a lerp; each lens gets a `pool[C, V]` of value rows with swap-remove, behind a small interface so `Tweens` runs all pools in one loop.
  Per row and tick: a component lookup through a `View1[C]` the pool holds (`GetOrNil`; the generic `ecs.GetCompOrNil[C]` would look the type up on every call), the ease, the lerp, a write through the getter.
  Typed lenses use no strings, reflection or `unsafe`, and the value type is checked at compile time.
  The pool is generic over the value type only and asks its lens for the field of an entity, so typed lenses and field lenses share it; a typed lens pays one indirect call per row for it, within the benchmark noise.
- **Field lenses for data.**
  Scripts, and later authored tweens and keyframe tracks, name a field by data (a component and a path), which a typed lens cannot express because Go cannot instantiate a generic type at run time.
  A `FieldLens` lives in package `tween` next to the typed lenses (decided 2026-12-10, plan 069): `internal/fieldpath` resolves the path once with reflect to a byte offset, and each access is `GetCompOrNil` by component ID plus a pointer add.
  The row's dynamic type is compared with the resolved type on every access, so a wrong component ID panics instead of writing into another type's memory.
  `script` uses the same resolver for its field access.
- **Cost of a field lens** (`BenchmarkLensKinds`, best of 18 runs on a shared 4-core Xeon 2.3 GHz, 2026-12-10, runs varied by up to 50 %):

  | Work | Typed lens | Field lens |
  | --- | --- | --- |
  | One tick of 10,000 `Vec2` tweens | 225 µs | 241 µs |
  | One tick of 10,000 `float32` tweens | 128 µs | 154 µs |
  | Start, options, `Complete` of one tween | 102 ns | 104 ns |

  Both allocate nothing per tick and per start (`TestLensKindsNoAllocs`).
  The difference per row is the component lookup by ID and the type check, a few nanoseconds; it shows more on cheap `float32` rows than on `Vec2` rows.
  Lens ids are process-wide, so a `Tweens` finds a pool by slice index; `Param(i)` returns prebuilt lenses.
- **Generational IDs.**
  An `ID` indexes a slot table that points to (pool, row); swap-remove updates the slot of the row it moves.
  Freeing a slot bumps its generation, so every call on a finished or killed tween is a no-op.
  Kill and finish only mark a row dead and free its ID; the pool removes dead rows in its next run, so nothing moves while a pool iterates.
- **Overwrite at start.**
  A map from (entity, lens) to ID, touched only when tweens start and end, kills the older tween on the same field.
  Additive tweens skip it.
- **Relative and Additive through the lerp.**
  A lens has no add function.
  For vector-like values `a + b - c` is an affine combination, so two lerps compute it (`lerp(c, lerp(a, b, 0.5), 2)`); relative targets and additive steps both use it.
  It is why lerps must extrapolate, and why both options are meant for numeric values, not colors.
- **Callbacks after the pools.**
  `OnDone`, sequence release and `DespawnOnDone` are queued in a reused slice and run after every pool has run, so a callback can start and kill tweens safely.
- **Schedule slot.**
  `tween.System` runs first in the camera stage: tweens started in `simulate` run in the same tick, the follow camera sees the result, `Transform.Prev` was recorded before, and the gated stage stops tweens under `TickPause`.
  The editor's Stop clears them.
  Tweens advance by the game clock's delta, unscaled ones by the real tick ([time.md](time.md)).

Not built: edit-mode preview of a motion, several motions or steps per object, saving running tweens, lenses over resources (the camera), keyframe tracks and path following.
Field lenses are the base for the others.

## Hierarchy

`hierarchy.Parent` attaches an entity to a parent ([guide](../guide/engine/hierarchy.md)).
Decisions:

- **`gfx.Transform` stays world space.**
  Extract, collision, physics and the camera read it unchanged; the child's `Transform` is derived data that a system overwrites.
  The cost is that a tween or a physics write on a child's `Transform` does not stick, and that colliders on children are a tick late.
- **Walk up, never order.**
  For each child the system collects the chain to the root in a fixed array and composes the `Local`s onto the root's `Transform`.
  It reads no intermediate `Transform`, so there is no depth tag, no sort and no child list to keep in sync with deletions: O(children x depth) with a depth cap of 32, 0 allocs.
  A cycle shows up as a chain that does not end and panics; documents are checked on load (`CheckCycles`) so data cannot cause it.
- **Layers walk too.**
  A relative ancestor's own layer is derived, so reading it would depend on visiting order; the walk adds its `LayerOffset` and goes on to the nearest ancestor whose layer is authored (absolute or root).
- **Y-sort by the root.**
  A child's `SortY` is the root's Y plus or minus 1/1024, stored by the system in `Parent` (`RootY`) and read by the sprite and nine-slice extracts through a second view, while the plain view excludes `Parent` so its loop is unchanged.
  A group of parts therefore sorts as one against other actors.
- **A stage of its own, ungated.**
  It sits between `post` and `anim`, so the placement sees the tick's movement, and runs in edit mode so the editor moves children with their parent.
  After a document spawns, the assets stage runs it once early (only when something spawned), so children are placed before the snapshot.
- **Absolute placement is a mode, not a missing component.**
  `Local.PlaceMode` (`PlaceAbsolute`) keeps `Local` inside `Parent`, so the mode toggles in place without an archetype move or a file migration, and it is an enum like `LayerMode` so an upright mode can be added later.
  A child without `Transform` cannot be the absolute case (everything that draws or collides reads `Transform`), and splitting `Local` into its own component was declined for the migration and archetype moves it costs.
- **Absolute children are placed once, and `Local` is never written.**
  The first placement composes `Local` as for a relative child, which is what makes prefab parts and placed instances start in the right place without the prefab code knowing about the hierarchy (`god` does not import it).
  After that the `Transform` is authored, so the walk reads it as a root and the visiting order stays irrelevant.
  Mirroring `Local` from the `Transform` each tick was declined: `Local` would have two meanings, and `SetPlace(..., keepWorld)` gives the no-jump switch back to relative on demand.
- **Orphans are deleted by the system**, from the chain walk, after the loop, so a whole subtree goes in one pass without child lists.

Not built: running the propagation inside physics substeps, a physics warning for bodies on children, inheriting `FlipX`, ordered children, named paths, relationship pairs, re-parenting in the editor.
