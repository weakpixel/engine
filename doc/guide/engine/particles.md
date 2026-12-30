# Particles

`particles` simulates and draws particle effects: sparks, dust, embers, smoke. An effect is an asset, a `*.fx.json` file ([the format](#the-effect-file)), and an entity plays it with a `gfx.ParticleEmitter` component that holds the effect's handle, as `gfx.Animator` holds a clip. An entity with a `Transform` and a `ParticleEmitter` spawns, moves, fades and removes particles every tick, and they are drawn as ordinary batched sprites ([batching](rendering.md#batching)). `game.Engine` runs it; there is nothing to wire.

```go
sparks := particles.LoadEffect(sc, "global/fx/sparks.fx.json")
ecs.NewView2[gfx.Transform, gfx.ParticleEmitter](w).NewEntity(
	gfx.Transform{Pos: pos},
	gfx.ParticleEmitter{Effect: sparks, Layer: 5},
)
```

`LoadEffect` never blocks: an entity whose effect is still loading (or failed, or is the zero handle) has no particles and starts when the effect is ready. `particles.LoadEffectSync` waits, for boot code and tests; `particles.EffectStoreOf(srv)` resolves handles. See [asset kinds](asset-kinds.md#effect).

## What a particle is

Particles are **not entities**. They live in pools owned by `particles.System`, one pool per `ParticleEmitter` entity, so thousands of short-lived particles cost no archetype moves and no deferred deletes. The component stores only a runtime pool id (`Pool`) and counters. A pool is released in the tick after its entity is deleted or loses the component, and its memory is reused by the next effect. A cloned entity (copied `Pool` id) gets a pool of its own.

Each tick, in the `anim` stage after the `AnimationSystem`, the system moves the live particles (explicit Euler on the tick delta), removes the dead ones, and spawns new ones. The delta is the scaled tick of the game [clock](engine.md#time), or the unscaled tick for an entity with the `gfx.UnscaledTime` marker; at a zero delta particles stay where they are and nothing spawns. The `anim` stage runs while a [Tool](editor.md) pauses the game, so effects play live in the editor. `particles.Extract` runs in `render-prepare` right after the `SpriteExtract` and queues one `KindSprite` item per live particle. Particles keep their previous position, so drawing is interpolated like sprites. World particles entirely outside the camera bounds are culled and counted in `Stats.Culled`.

Add [`ScreenSpace`](components.md#screenspace) to the entity that holds `ParticleEmitter` to play an effect on the HUD. The emitter and its particles use logical screen pixels. Moving or zooming the camera leaves them in place, and the camera never culls them. A local particle follows the emitter as it moves across the screen.

## The component

`ParticleEmitter` is a [Game Object component](game-objects.md); a `Transform` and a `ParticleEmitter` are all a room needs to place a bare effect (the Particles preset). Dropping a `*.fx.json` file on a room creates one. The component holds what differs per placed instance, and nothing else:

| Field | Meaning | Zero means |
| --- | --- | --- |
| `Effect` | The effect (asset key in GOD, kind `effect`) | nothing plays |
| `Layer` | Draw order, as `Sprite.Layer`; give additive effects a layer of their own | layer 0 |
| `Stop` | Stop spawning; live particles finish | keep spawning |
| `DespawnOnDone` | Delete the entity once `Done` is set, for one-shot effects spawned as entities of their own (a hit spark); the System queues the deletion on its context's `Commands` | the entity stays |
| `Seed` | Random seed | derived from the entity |
| `Overrides` | Per-emitter [overrides](#overrides) of single effect values; hidden in the Inspector | the file's values |
| `Pool`, `Time`, `Live`, `Done` | Runtime state, never serialized: pool id, seconds into the cycle, live particle count, finished | |

Two torches that differ in more than `Layer`, `Stop`, `DespawnOnDone`, `Seed` and a few [overrides](#overrides) use two effect files. `Layer` is not part of the effect because the same effect sits on different layers in different levels.

### Overrides

A placed effect can override single values of single emitters of its file. `ParticleEmitter.Overrides` is a list with one entry per emitter, matched by position: entry `i` overrides emitter `i` of the file (the first emitter is entry 0). An entry has an optional field for every emitter value, named like the `Emitter` field in Go (`Rate`, `Color`, `LifeMin`, `Angle`, `Shape`, ...). A room lists only what it overrides, and the list is only as long as the last emitter that has an override:

```json
"ParticleEmitter": {
  "Effect": "fx/campfire.fx.json",
  "Layer": 5,
  "Overrides": [{}, { "Rate": 30 }]
}
```

The first emitter plays as the file says, and the second spawns 30 per second. Every value an entry does not override still follows the file, hot reloads included: recoloring the file recolors it, a new `rate` in the file does not change the overridden one. Removing the key returns to the file's value at once.

- Values are in the component's units, like every component in a room: radians, `"#rrggbbaa"` colors, enum numbers (`Blend`, `Shape`). The file keeps its readable units.
- **By position:** an entry past the file's emitters is ignored, and an emitter past the entries plays as the file says. Reordering or deleting emitters in the file therefore moves the overrides with the positions, not with the emitters.
- **Image and shader:** an instance cannot override them, because asset handles are supported only as direct component fields ([asset fields](../god/game-object-definition.md#asset-fields)). A different image or shader is a different effect file.
- **Prefab instances:** an instance that sets `Overrides` replaces the prefab's whole list (arrays replace when an instance is merged), so it lists every emitter it overrides.
- **Editing:** the Inspector hides `Overrides`. Studio edits them in its particle effect editor, with the effect's own controls, and writes the differences from the file. The file itself is not changed.
- In Go the fields are pointers, nil meaning "from the effect": `c.Overrides = []gfx.EmitterOverride{{}, {Rate: gfx.Override(float32(30))}}`. The slice and the pointees are immutable because clones share them: replace the slice or a pointer, never write through it.
- `particles.Resolve(e, c, i)` returns the emitter an entity plays for the effect emitter `e` at position `i`. The system resolves it every tick (a copy, no allocation), so overriding one of the cycle keys listed under [Hot reload](#hot-reload) restarts the pool like a file edit does. Tools that have no Ebiten use `fxfile.Apply` and `fxfile.OverrideOf` (package `particles/fxfile`) to apply an entry to an emitter and to compute the entry that turns one emitter into an edited one.

`Done` is set when a non-looping effect (or one with `Stop` set) has no live particle left. A one-shot effect deletes its entity then. Replay a finished effect by zeroing `Time` and `Done`.

The random numbers come from a PCG per pool, seeded from `Seed` or the entity, so the same room and inputs give the same particles. That keeps frame-log comparisons meaningful.

## The effect file

`*.fx.json` is JSON with readable units. Unknown keys and bad values are load errors, all reported together with the path of each value (`emitters[0].blend: unknown name "glow", use one of ...`). The fx tool writes the whole file in this canonical form.

```json
{
  "version": 0,
  "emitters": [
    {
      "sprite": "global/fx/spark.png",
      "blend": "additive",
      "color": "#fff0a0",
      "endColor": "#ff5014",
      "scale": 1.2,
      "endScale": 0.3,
      "fadeOut": 0.4,
      "burst": 12,
      "duration": 0.05,
      "max": 16,
      "life": [0.2, 0.45],
      "spread": 91.673,
      "speed": [40, 120],
      "drag": 3
    }
  ]
}
```

`emitters` holds one to eight emitters. They play together on the entity that places the effect, each with its own cycle, burst and pool: a fire can be embers, smoke and a glow in one file. `Layer`, `Stop` and `Seed` of the component apply to every emitter, and its [overrides](#overrides) to one each; `Live` counts the particles of all of them and `Done` is set when all are done. `version` is optional and must be 0. Units are world units (logical pixels for screen effects) and seconds; angles are degrees; a pair is `[min, max]`; a vector is `[x, y]`. Every key is optional, and every zero value is sensible, so an emitter with only `sprite` and `rate` shows white, one-second particles that spawn at the entity and stay there.

| Key | Meaning | Absent means |
| --- | --- | --- |
| `name` | Label for tools; the engine ignores it | none |
| `layer` | Added to the component's `Layer` when this emitter's particles draw, so smoke can sit behind sparks. Equal layers draw in file order, the first below | 0 |
| `sprite` | Particle image (asset key from the asset root) | the placeholder |
| `shader`, `params` | Kage shader for every particle and its `Params` vec4 (an array of 4 numbers): see [shaders](shaders.md#particles) | none |
| `blend` | `normal`, `additive`, `multiply`, `screen`, `subtract`, `lighten` or `erase` (see [kinds](kinds.md#blend-modes-renderblend)) | `normal` |
| `color`, `endColor` | Tint at birth and at death, `#rrggbb` or `#rrggbbaa`, blended linearly. `#00000000` is refused: the zero color means white | white; no `endColor` keeps `color` |
| `scale`, `endScale` | Size at birth and at death | 1; no `endScale` keeps `scale` |
| `fadeIn`, `fadeOut` | Fractions (0 to 1) of the life over which alpha ramps up and down | no fade |
| `rate` | Particles per second (a fractional rest carries to the next tick) | none |
| `burst` | Particles spawned at the start of each cycle | none |
| `duration` | Length of a cycle in seconds | forever |
| `loop` | Restart after `duration` (and burst again) | the effect ends |
| `max` | Pool capacity (up to 65535); spawns beyond it are dropped | 256 |
| `shape`, `shapeSize` | `point`, `circle` (radius is `shapeSize[0]`) or `rect` (width, height), centered on the entity | a point |
| `life` | Random lifetime `[min, max]`; a max below the min means the min | both zero: 1 s |
| `angle`, `spread` | Direction in degrees (clockwise on screen from +X, added to `Transform.Rot`) and full cone width (0 to 360) | along the entity's +X, no spread |
| `speed` | Random initial speed `[min, max]` | at rest |
| `gravity` | Constant acceleration `[x, y]`, units/s² | none |
| `drag` | Slows particles by this factor per second | none |
| `spin`, `randomRotation` | Rotation speed `[min, max]` in degrees per second and random start rotation | no rotation |
| `local` | Particles move with the entity | they stay where they spawned |

In Go, `fxfile.Decode` and `fxfile.Encode` (package `particles/fxfile`, no Ebiten) read and write the file, `fxfile.Emitter` holds one emitter in the units the simulation uses (radians, `gfx.Color`), and a loaded `particles.Effect` lists its emitters with their sprite and shader handles. The effect holds its image and shader in a scope of its own, so they live as long as the effect does. A shader that is loading or failed draws the particles normally.

### Hot reload

Editing an `*.fx.json` file (in the fx tool or a text editor) reloads the effect, and the entities that play it follow at once: a changed color, rate, speed or gravity applies to the live particles. A change that live particles cannot follow (`duration`, `loop`, `burst`, `max`, `shape`, `shapeSize`) restarts the pools that play the effect, and so does an [override](#overrides) of one of them.

## Rotation and scale

The emitter's `Transform` places each particle when it spawns:

- `Rot` turns the emission direction (`Angle` is relative to it), the spawn shape and the particle's start rotation (`RandomRotation` adds a random angle on top). A thruster or torch entity can be rotated without editing `Angle`.
- `Scale` stretches the spawn shape per axis and multiplies the particle size (`Scale`, `EndScale`). Zero means (1, 1), as for sprites. Speed, gravity and drag are not scaled.

Both apply at spawn only. A live particle keeps its direction and size when the emitter turns or scales later; with `Local`, it keeps following the emitter's position, not its rotation. `Gravity` uses the axes of the world or screen, independent of the emitter's rotation, so smoke rises from a tilted emitter.

## Authoring

`wpix-editor <file>.fx.json` makes and edits effect files (a file that does not exist yet starts from the default effect) with presets, pickers and a live preview ([the fx tool](editor.md#the-fx-tool)); Weakpixel Studio opens a `*.fx.json` in the same tool. A file is also easy to write by hand. Place an effect in a room by dropping the file on it or by giving an object a `Transform` and a `ParticleEmitter` (the Particles preset). Effects of a game live in `global/fx/` (or the package of the room that uses them): an effect nothing references is an entry of its [asset library](asset-library.md) package, and its image and shader are loaded with it.

## From scripts

`particles.Play(effect, pos)` spawns a one-shot emitter with `DespawnOnDone`, `particles.Restart(e)` and `particles.Stop(e)` control an entity's emitter, and scripts cannot read or change the [overrides](#overrides) (a list is not reachable from scripts): [scripting](scripting.md#engine-namespaces).

## Performance

- Put additive particles on a layer of their own (`ParticleEmitter.Layer`): the renderer batches consecutive quads with the same texture and blend mode, and a normal sprite in between breaks the run.
- A shaded emitter draws every particle with its own call (they do not batch): keep `max` small, see [shaders](shaders.md#particles).
- Set `max` to what the effect needs. It sizes the pool and caps the work.
- A simulation tick and the extract allocate nothing once the pools exist; the system looks the effect up once per entity per tick.
- Measured numbers: [engine README](README.md#performance).
- Not built: flipbook particles, curves and gradients, collisions, sub-emitters, trails. The design decisions are in [simulation.md](../../design/simulation.md#particles).
