# Features, presets and base classes

Editors offer friendlier building blocks than raw components: a **feature** is a named bundle of components that an editor turns on and off as one ("Dynamic body"), and a **preset** is a starting point for a new object or prefab ("Physics crate").
Both are editor data only.
No run-time code reads them, and no level or prefab file names one: an object has a feature when it holds the feature's components, so files, saves and entities spawned in code need nothing new.
Any component can still be added to any object (see [Extra components](game-object-definition.md#extra-components)).

This page also covers the two markers that tell editors what to offer: `base` on objects and `internal` on component types.

## Base classes and `Object`

`+game:object:base=true` marks an object as a **base class**: a class an editor offers for new objects and prefabs.
The GOD and the `ready` message carry it as `"base": true`.

The engine's base is `Object` in `gfx`: it holds only a `Transform`.
Editors create new objects as `Object` with features turned on, and keep the typed classes (`Visual`, `Panel`, a game's `Hero`) as code views for Go.
An entity without a prefab tag that holds a `Transform` and none of a more specific class's required components resolves to `Object` (`god.ClassOf`).

## Internal components

`+game:component:internal=true` on a component type marks it as run-time state that users never author: the engine fills it while the game runs.
The GOD and `ready` carry it as `"internal": true`.
It is still a normal component: it is saved, loaded and validated like any other, so files that hold one keep working.
Editors hide internal components by default and show them read only on request.

The engine's internal components:

| Component | Filled by |
|---|---|
| `Contacts` | The physics step, with the bodies touching this one |
| `KinematicTarget` | Code or tweens, every tick, for a kinematic body to follow |
| `ScriptData` | The object's script, for its per-entity state |

## Declaring a feature

A feature is a struct type with `+game:feature` whose fields are components:

```go
// DynamicBody is moved by physics: gravity, collisions and other bodies.
// +game:feature:label="Dynamic body",category=Movement,oneOf=Movement
type DynamicBody struct {
	Collision // requires the Collision feature
	// +game:component
	// +game:init:Kind=physics.Dynamic
	Body *physics.Body
	// +game:component
	Velocity *physics.Velocity
}
```

| Argument | Meaning |
|---|---|
| `label` | Required. The text an editor shows. |
| `category` | Groups features in an editor ("Look", "Physics"). |
| `oneOf` | A group of features of which an object has at most one ("Movement"). Turning one on turns the others off. |
| `name`, `group` | The feature's key, with the naming rule of components; default the Go type name and the package's group. Features have a registry of their own, so a feature may share a key with a component. |

- **Components** are fields with `+game:component`, pointer or value; `+game:optional` is not valid here.
- **Requirements** are embedded feature types (`Collision` above), from the same or another package: turning the feature on turns them on, turning one of them off turns the feature off. The compiler checks that they exist; cycles are reported.
- **Start values** are `+game:init:<path>=<value>` on a component field, with the syntax of [`+game:default`](game-object-definition.md#defaults): a Go constant expression of the field's type, set by dotted path; the marker may repeat. They replace the component's defaults when the feature adds it.

Within a `oneOf` group, fields whose start values differ between features that share a component tell them apart: `PhysicsBody.Kind` separates Kinematic body from Dynamic body.
These **selector** fields are inferred, not written to the GOD.

## Declaring a preset

A preset is a struct type with `+game:preset` that embeds the features it turns on, and may add components or start values:

```go
// Platform is a static sprite that others stand on.
// +game:preset:label="Platform",category=Physics,base=Object
type Platform struct {
	Sprite
	Collision
	// +game:component
	// +game:init:Static=true
	Collider *collision.Collider
}
```

`label`, `category`, `name` and `group` work as for features.
`base` is the key of the class the new object gets, normally `Object`.
A component field of a preset adds that component, or replaces the start values a feature gives it.
A preset is copied into the new object, never linked to it: changing a preset later changes no existing object.

## The engine's features

The engine's features and presets live in one package, `editor/feature`, which only editor builds link (`editor/host` and the js/wasm `wpix-editor`); a shipped game does not.
A game or library declares its own in any package of its own.

| Category | Features |
|---|---|
| Look | Sprite, Animation (requires Sprite), Panel, Text, Screen sprite, Screen panel |
| Physics | Collision, Surface |
| Movement | Mover, Kinematic body, Dynamic body (one of Movement, each requires Collision), Driven by tweens (requires Kinematic body) |
| Sound, Effects | Sound, Particles |
| Speech | Voice, Dialogue |
| Behavior | Script, Camera target, Player controlled, Ignores time scale |
| Rooms | Room exit, Spawn point, Traveler |

Presets: Sprite, Animated sprite, Text, Panel, Particles, Sound, Physics crate, Platform, Moving platform, Character, Talker, Dialogue box, Room exit, Spawn point.
The package's Go doc and `godspecs/feature.god.json` list each one's components.

## GOD file fields

A package's GOD file lists its features and presets next to `components[]` and `objects[]`; both are left out when empty.
`wpix doc` merges them like component types: identical definitions collapse, different ones under one key are an error that names both files.

| Field | Meaning |
|---|---|
| `features[].group`, `.name` | Identity; the key is `name` or `group.name`. |
| `features[].label`, `.category`, `.oneOf` | As the marker arguments; empty ones are left out. |
| `features[].requires` | Keys of the required features, in declaration order. |
| `features[].components[]` | `{"component": key, "init": {...}}` per component, in declaration order; `init` holds the start values as nested objects and is left out when empty. |
| `presets[].base` | Key of the class the new object gets. |
| `presets[].features` | Keys of the features that are on, requirements included. |
| `presets[].components[]` | Extra components and start values, as for features. |
| `doc`, `goType` | Documentation, as for objects; not compared when registering or merging. |

`objects[].base` and `components[].internal` are `true` for base classes and internal components, and left out otherwise.

## Runtime API (`god`)

| Function | Does |
|---|---|
| `RegisterFeature(f)`, `RegisterPreset(p)` | Called by the generated `init`. Registering an identical definition again is a no-op. |
| `Features()`, `Presets()` | Iterate the registered ones, sorted by key. |
| `LookupFeature(key)` | One feature by key. |
| `FeatureStates(class, components)` | Each feature's `On` and `Locked` state for an object, from its components as files hold them. |
| `ToggleFeature(class, components, key, on)` | What turning a feature on or off does, as a `FeatureChange` a host applies as one edit. |
| `FeatureCatalog{Features, Required, Schema}` with `States` and `Toggle` | The same rules over a catalog a host holds itself, such as an editor that reads the game's `ready` message in another process; `RegisteredFeatures()` is the catalog of the registries. |

A feature is **on** when the object holds all its components and its selector fields match.
Of a `oneOf` group at most one is on: the one with the most components, then the first by key.
A feature is **locked** when the object's class requires all its components: it is on and cannot be turned off.

`ToggleFeature` turns on the requirements and turns off the other members of each `oneOf` group.
Turning a feature off turns off the features that require it, then removes the components of every feature turned off, except those the class requires and those a feature that stays on lists.
`FeatureChange` holds `Add` (components with their start values, pruned against defaults), `Set` (merge patches for selector fields of kept components), `Remove`, `Edited` (the removed components whose values differ from their defaults, so an editor can ask first), and the features turned `On` and `Off`.
Mover to Dynamic body adds only the `PhysicsBody` and keeps `Velocity` and `Contacts`.

`RegisterDataOnly` reads features and presets from GOD files too, so the prefab stage offers a game's own ones; a registered definition wins over a data-only one.
`god/testdata/features.json` holds the rules as shared test cases.

## Errors

Generator errors (all reported at once, with `file:line:col`):

| Problem | Message |
|---|---|
| No label | `<pkg>.<Type>: label must not be empty` |
| No components | `<pkg>.<Type>: a feature needs at least one +game:component field` (`a preset needs at least one embedded feature or +game:component field`) |
| Bad start value | `<pkg>.<Type>.<Field>: +game:init:<path>: ...` (unknown field, wrong type, undefined constant) |
| Bare `+game:init` | `<pkg>.<Type>.<Field>: +game:init: set fields by path (+game:init:Field=value)` |
| `+game:init` elsewhere | `+game:init is only valid on a component field of a +game:feature or +game:preset` |
| A component twice | `<pkg>.<Type>.<Field>: component <key> is listed twice` |
| Cycle | `<pkg>.<A>.<B>: feature cycle A -> B -> A` |
| Both markers | `<pkg>.<Type>: a type cannot be both +game:feature and +game:preset` |
| Bad base | `<pkg>.<Type>: +game:preset base "<value>": ...` |
| Two features with one key | `<pkg>.<Type>: feature key <key> is already used by <Type>` |
| `+game:optional` | `+game:optional is not valid in a feature or preset` |

Runtime panics and errors:

| Problem | Message |
|---|---|
| Invalid feature | `god: feature "<key>": <problem>` (bad key, no label, no components, bad component key) |
| Different definition under one key | `god: feature "<key>" is already registered with a different definition` (same for `preset`) |
| Bad entry in a data-only GOD file | `god: data-only feature "<key>": <problem>` (skipped, joined into the returned error) |
| Unknown feature in `ToggleFeature` | `god: feature "<key>" is not registered` |
| Turning off a locked feature | `god: feature "<key>" is required by class <class> and cannot be turned off` |
