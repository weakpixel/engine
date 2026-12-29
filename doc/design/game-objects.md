# Game Object generator and GOD design

How `+game:*` markers become typed Go views and a JSON definition, and how `god` uses that definition at run time.
The user-facing behavior is in the guide: [Game Object API](../guide/god/api-game-object.md) and [GOD](../guide/god/game-object-definition.md).

## Goals

- **No new storage model.**
  A Game Object is an ordinary entity holding ordinary components.
  The generated view is sugar over `ViewN` and the low-level `World`, so objects mix freely with hand-written systems.
- **One declaration, three consumers.**
  The same Go struct drives the typed Go API, JSON loading and saving (worlds, prefabs, saves), and tools that never compile the game (`wpix doc`, editors).
- **Generated code works from any module.**
  It uses exported `ecs` and `god` API only.

## Pipeline (`wpix gen`)

```
load.go      packages.Load; an existing zz__gen.go is blanked through an overlay so stale output can't break loading
markers.go   marker definitions on a marker.Registry (internal/marker collects and parses them, see its package doc)
parse.go     walk the package, flatten embeds into each view's component list
validate.go  numbered rules; every problem becomes a diagnostic; all are collected and sorted
schema.go    component group/name resolution; Go type → TypeSchema following encoding/json rules
doc.go       doc comments → descriptions (without +game:* lines)
render.go    template data; generator.go.tpl → zz__gen.go; JSON → the package's GOD file
main.go      settings (.weakpixel.json via project); writes <specs>/<group>.god.json (specs: god.specs, default build/god)
```

`generate(dir, patterns)` is pure (returns outputs, writes nothing), which is what the golden and diagnostic tests call.
`write` skips unchanged files and removes stale files the generator wrote, recognized by their header and the `"generator": "wpix gen"` field.
In the specs folder a file also carries `"package"`: `write` refuses to overwrite another package's file (two packages with one group) and removes only its own package's files under an old name.
One folder of `<group>.god.json` instead of a file per package directory gives tools one place to look; naming by group keeps the names readable and stable across package moves.

## What the template generates

- `CID_<Type>` for every component type the package uses, registered at package init.
  Foreign types get their import alias as prefix (`CID_ExtHitbox`).
- `<Object>View`/`New<Object>View` per `+game:view`, a value type with the same method set as `ViewN`.
- **Views with 1..16 required components** use one `ecs.ViewN` over the required components for `Each`, `Get`, `Has`, and for `NewEntity`/`Set` when there are no optionals.
  With 0 or more than 16 required components the view falls back to `world.Query(...)` with `[]any` assertions.
- **Optional components** always go through the low-level `World` methods (`GetCompOrNil`, `SetComp(e, values ...any)`, `RemoveComp`).
  `Set` writes all present values with one `SetComp` and removes absent optionals with one `RemoveComp`; that is why no-op structural calls must not bump the world revision ([ECS design](https://github.com/weakpixel/ecs/blob/main/doc/design.md#structural-changes)).
- `init()` calls `god.RegisterComponent` for every component type the package declares or uses (each schema parsed once into a local, descriptions stripped, `TypeSchema.WithoutDescriptions`, so docs never bloat the binary), then `RegisterFeature` and `RegisterPreset`.
  Several packages register the same foreign component; identical registrations are no-ops.

Required component order in the template follows the field names, sorted.

## Why the markers are shaped this way

- **Markers are comments**, so view and component structs stay plain Go structs with no tags or base types.
- **`+game:asset` and `+game:runtime` only on direct `json:"-"` fields of a component struct.**
  The schema is derived with `encoding/json` rules; marking a field that `encoding/json` would also serialize would give it two meanings.
  Handles are opaque at generation time: the generator can't import the engine, so it accepts any non-pointer struct and leaves the type check to the resolver.
- **Components are global types with one key.**
  Earlier, a component was named by its Go field name, local to its object; the same type then had as many names as fields, the GOD repeated its schema in every object, and docs and the editor had to guess which `Transform` was meant.
  Now the identity belongs to the type, declared once by the package that owns it (`+game:component:group,name` or the package group), so a foreign component has the same key in every package and file.
  The cost: data breaks when a type is renamed or regrouped (set `name=`/`group=` to keep the old key), no longer when a field is renamed.
  The field name stays as Go sugar of the view.
- **No group by default.**
  A key is the bare name (`Transform`) unless the type's marker or its package's `+game:group:name` sets a group, for the engine, games and libraries alike; it is then `group.Name`.
  World and prefab files and scripts read `Transform` and `e.Transform`, not a package prefix the reader has to know.
  The cost is that two bare names can clash: the generator, `wpix doc` and `RegisterComponent` report it loudly, naming both Go types, and the fix is a group on one side.
  So a library meant to be shared sets a package group, and a game may leave its own types bare.
  Some engine types were renamed so their bare names say what they are (`PhysicsBody`, `Contacts`, `KinematicTarget`, `ParticleEmitter`, `UnscaledTime`, `SpawnPoint`, `RoomExit`, `SpeechVoice`, `ScriptData`, `Script`); `name=` keeps a Go name short where the clear key would stutter (`physics.Body` is `PhysicsBody`).
- **Keys use `.`, the same everywhere.**
  GOD files, world and prefab files, the editor protocol, error paths and scripts all write `mylib.Health`, so a field path reads `mylib.Health.Pos.X` as in a script.
  A group is a lower-case word like a Go package name (`[a-z][a-z0-9]*`) and a name starts upper case, so a key has at most one `.`, a group can never be confused with a component (`e.Transform` against `e.mylib.Health`), and upper-case bare keys sort before grouped ones.
  Nothing is released, so keys changed from `group:Name` without compatibility code.
- **Identity is `Name` or `group.Name` for components** (and for features and presets, in registries of their own), defaulting to the package group (else none) and the type name, overridable per type or per package, so moving a type between packages does not have to break saved data.

## GOD versions

A GOD file carries `version`.
Nothing is released yet, so the format, like the editor protocol, is at version `0` and changes without a version bump or compatibility code; `wpix doc` reads only version 0 and asks to regenerate anything else.
The version starts counting at the first release.

## One GOD per project

`go generate` stays per package; `wpix doc` merges.
Components, features and presets merge by key; identical definitions (docs ignored, as in `RegisterComponent`) collapse, so the self-contained package files (which repeat the foreign components they use) merge cleanly, and a different definition under one key is an error naming both files.
`wpix doc --format god` writes the result (`god.out`), marked `"generator": "wpix doc"` so directory walks skip it instead of reading stale definitions back.

## `god` runtime

- **Registries** of `ComponentSchema`s, features and presets keyed by their keys.
  Registering the identical definition twice is a no-op; a different definition under the same key panics.
  Every instance-key path (`CheckComponents`, the codec errors, `Deserialize`/`Serialize`, prefab `Expand`/`Overrides`) uses `ComponentSchema.Key()`.
- **`TypeSchema.Validate` reports every violation** with a `$.path`, so an editor or a room loader can show all problems at once.
- **`Deserialize` is all-or-nothing**: it validates, decodes and resolves assets per object, and deletes the entities it already created if a later object fails.
  It returns `[]Object` in document order so the result goes straight back into `Serialize`.
- **`Serialize` builds the whole document before writing**, so a failure (for example a stale asset handle) never leaves half a file.
- **Objects have no class.**
  An object is an entity and the set of components it holds; files, the GOD, editors and the protocol never name a type for it.
  Classes used to be in the GOD as a minimum set of components, with an `ObjectClass` tag and inference by component set; they could not cover every combination, let a prefab name a class the editor did not know, and duplicated what features express better.
  Typed views (`+game:view`) stay for Go code, where they are worth having, and cost files nothing.
  `Objects` yields every entity with a registered component that is not internal, so tools can save a world without a tag.
- **Entity references are rewritten on the JSON, driven by the schema.**
  `encoding/json` reads `{"ID":n,"Generation":g}` into an `ecs.Entity`, so `DecodeComponent` swaps document ids for that form before `Decode`, and `EncodeComponent` swaps it back after `Marshal`; no reflection over component types.
  A cached per-schema flag skips the walk for components without references, so their output is byte-identical to before.
  `Deserialize` is two-phase (check and collect ids, then create every entity before decoding any component) because references can point forward.
  One codec (`DecodeComponent`/`EncodeComponent`) serves `Deserialize`, `Serialize` and editors.
- **Data-only components** let an editor open a document without the game's code.
  `RegisterDataOnly` reads a GOD file and records the components no package registered, with no ECS type, so storage, views and hot paths never see them.
  `CheckComponents` accepts such a key and checks its value against the GOD schema; `ObjectComponents`, `Bind`, decoding and `Serialize` skip it as they skip any unregistered key.
  A registered type always wins over a GOD entry, and a key neither registered nor in a GOD file stays an error.
  A bad entry is skipped and reported, not the whole file, because one stale or broken entry should not hide every other component of the game from the editor.
  A game never calls it; an editor with `host.Game.DataOnly` does ([editor.md](editor.md)).
- **Schema components** are the editor's default instead: `RegisterSchemaComponents` builds a Go type from each GOD schema with `reflect.StructOf`, registers it with `ecs.RegisterCompType` and `RegisterComponent`, and the codec handles it like a generated type.
  The mapping is the generator's in reverse, so `encoding/json` round-trips the schema's values (a test builds every `godspecs` schema and compares with the engine's types).
  Engine value types (`gfx.Vec2`, `Rect`, `Color`) are registered with their schemas (`RegisterValueType`), so a matching property gets the engine type and tweens and scripts accept it.
  Each type starts with an embedded zero-size `SchemaComponent` whose tag holds the key, because `StructOf` returns one type for equal field lists and two components must not share an ECS id.
  A top-level asset property of a linked kind is the kind's handle (`god.SetAssetHandleTypes`, from `resolver`), resolved like a generated field; other asset properties stay key strings, entity properties are `ecs.Entity`.
  Equal schemas build one type, so a script library and an editor reading its GOD file share it.
  A schema with no Go form (a top-level `x-go-type`, a property name that is not an identifier) falls back to data only, with the reason in the error.
- **Prefabs are documents too.**
  A prefab file is a one-object GOD document, so everything that reads documents reads prefabs.
  An instance is expanded into a plain object *before* `Deserialize`'s two phases (a JSON merge patch per component, objects merged key by key, `null` setting null rather than deleting), so ids, references, validation, rollback and error texts need no prefab-specific code.
  Any registered component type may be added to an instance, and none is required.
  Encoding walks the component registry with one `HasComp` per registered type; `Serialize` is a tool path, not a per-tick one.
  `Serialize` runs the inverse (`diffPatch` of the filled prefab and entity values) so instances round-trip as overrides.
- **Missing fields take their defaults.**
  A file may leave out any field: `DecodeComponent` fills it from the schema (`TypeSchema.Fill`: the `+game:default`, else zero), and writing leaves out what equals it (`TypeSchema.Prune`).
  The generator therefore emits no `required` list, so adding a field to a component never breaks existing worlds and prefabs, and files stay short enough to read and write by hand.
  The trade, the same as in scene formats that store only non-default values, is that changing a default changes every file that leaves the field out; the regenerated GOD file shows it in review.
  Fill works on JSON, not on Go values, so Weakpixel Studio and the MCP server apply the same rule to text, pinned by the shared fixture `runtime/god/testdata/defaults.json`.
  Arrays and maps are values: a present one is used whole, never merged with its default.
  Unknown properties, wrong types and runtime properties stay errors, because `Validate` runs before `Fill`, so typos are still caught.
  `EncodeComponent` stays complete, since the editor bridge sends its output to the hosts as the value to show; only what is written to a file is pruned.
  There is no `+game:required` marker, because no engine field needs one; `TypeSchema.Required` stays for hand-written schemas.
  Runtime state has a zero value that is correct for a freshly decoded object (`gfx.Transform.Prev` zero means "no previous pose"), so it never needs to be in a file.
  Runtime spawning takes another path: `Bind` decodes the expanded components once, and `BoundPrefab.Spawn` copies the boxed values into `NewEntity` through a reused scratch slice (0 allocs), matching overrides by `reflect.Type` (an override of a registered type outside the prefab is looked up once and cached).
  `PrefabInstance` is an interned 4-byte tag, so the column holds no strings and no GC pointers.
  Prefabs are found through a `PrefabSource` world resource; the engine's (`prefab`) serves prefab assets, whose base (for variants) is an asset dependency and whose art is held by a scope the prefab owns.
- **Features and presets are editor data.**
  A feature is a named bundle of components an editor toggles as one; a preset is a starting point for a new object ([features.md](../guide/god/features.md)).
  Neither is stored in a room or prefab: an object has a feature when it holds the feature's components, so files, saves, entities spawned in code and prefab overrides need nothing new, and a component added by hand turns a feature on.
  Selector fields (`PhysicsBody.Kind`) are inferred from start values that differ inside a `oneOf` group instead of declared, so a feature author writes only components and values.
  Requirements are embedded feature types rather than a marker argument, so the compiler checks them across packages.
  The rules (`FeatureStates`, `ToggleFeature`) live in `god` and work on JSON, so every host applies the same rules, pinned by the shared fixture `runtime/god/testdata/features.json`.
  The engine's features live in one package, `editor/feature`, which only editor builds link, so they are easy to find and cost a shipped game nothing.
- **New objects start with a `Transform`.**
  Editors and the MCP server create an object as a `Transform` plus a preset's features and start values (`FeatureCatalog.Apply`), so every host builds the same object, pinned by the bridge's `create-golden.json`.
- **Internal components stay in files.**
  `Contacts`, `KinematicTarget` and `ScriptData` are run-time state; `internal` only tells editors to hide them.
  They are still saved and loaded, so a snapshot of a running room round-trips and old files keep working.
- **Assets** are resolved through a `god.AssetResolver` world resource.
  `god` defines only the interface; the engine's `resolver` package implements it ([asset-system.md](asset-system.md#authored-data)).
