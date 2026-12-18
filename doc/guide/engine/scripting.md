# Scripting

Package `script` runs [goscript](../../design/goscript.md) files inside a `game.Engine`. goscript is a small, dynamically typed language with Go syntax: a script is a valid Go file whose package clause says what it is (`package behavior` or a library's name), whose imports name [script libraries](#script-libraries), and whose types are optional annotations. Scripts read and write the same components and resources as Go systems, and the common paths allocate nothing.

The [generated `.gs` API reference](goscript-api.md) lists the language built-ins and engine namespace calls as scripts use them. This is not the Go embedder API.

Scripting is opt-in: `game` never imports `script`. A game can also be written in goscript only, see [script-games.md](script-games.md).

## Running a script system

A script system is a struct type of a [script library](#script-libraries), with an `Init` and an `Update` method, like a Go `game.Runner` type:

```go
e := game.New(cfg)
script.Install(e, script.Config{})
e.AddRunner(game.StageSimulate, "movement", script.System("global/lib/moves", "Movement"))
```

`script.Install` builds the script environment from every Game Object component registered at that point and every resource type registered with `script.RegisterResource`, so call it after the game's packages are imported, like the other `Install` functions. It registers the script asset type, the asset kind `script` (component fields marked `+game:asset:kind=script` hold a `gfx.ScriptHandle`; `script.Load`, `script.StoreOf`) and the library kind `script` (`*.gs`).

**The package clause says what a file is.** `package behavior` is a behavior, and any other name a script library, which lives in a library folder of that name. Loading a file checks the clause against where it is, and using it checks it against how: a `Script` component naming a library file reports `<file> is a script library, not a behavior`. A file without a clause fails to compile with `a script starts with a package clause`. `package system` is not a script kind any more: such a file reports `<file>: package system: script systems are struct types in a library, see script.System`.

`script.System(lib, typeName)` returns a `game.Runner` (and `game.Initializer`) for the struct type `typeName` of the library at import path `lib` (the library's folder, as in an `import`):

```go
// global/lib/moves/movement.gs
package moves

var speed = 60.0

type Movement struct {
	moved int
}

func (m *Movement) Init() {
	world.Spawn(comp.Transform{Pos: vec2(10, 20)}, comp.game.Velocity{V: vec2(1, 0)})
}

func (m *Movement) Update(dt) {
	for e := range world.Query(comp.Transform, comp.game.Velocity) {
		e.Transform.Pos += e.game.Velocity.V * dt * speed
		m.moved++
	}
}
```

- The system makes one value of the type, with its fields at their zero values, and keeps it for as long as the library stays loaded. Two systems of one type, say in two scenes, have a value each and share the library's functions and top-level vars. The type need not be exported, and a library can hold several systems.
- `Init()` runs once when the system starts (for the root before the first tick, for a scene when it is first pushed), after the library's top-level vars and `init` functions.
- `Update(dt)` runs every tick of the system's stage with `ctx.Time.Dt` in seconds.
- Both are optional but the type needs one of them. Receivers may be pointers or values; a value receiver works on a copy, as in Go.

The system follows the run controls like any game system: scene covering, `Hold`, the editor's edit mode, time scale.

**Hot reload.** A changed library file loads a new version of the library ([Script libraries](#script-libraries)); the next tick makes a fresh value of the type from it and calls `Init()` again, so field values are not kept. A version that fails to compile is reported and the old one keeps running.

**Loading.** A library loads when its package mounts, so a system added to the root for a library of another package waits until then. If no library of that path was loaded after 120 ticks, the system reports `script: <lib>.<Type>: library <lib> is not loaded` once and goes on waiting. While a library is unloaded (its package unmounted) the system does nothing, and when the library loads again it starts over. The assets that the constant keys in the library's code, and in the libraries it imports, name (`prefab.Spawn("global/prefabs/gem.prefab.json")`) are loaded with the library, and the system starts when they are done.

**Errors.** A missing type (`script: <lib>.<Type>: library <lib> has no struct type <Type>`) or a type with neither method (`script: <lib>.<Type>: has no Init or Update method`) is reported once. A runtime error in `Init` or `Update` goes to `script.Config.OnError` (default: the `log` package) with the script position and call trace; the system runs again next tick. `script.Config.Budget` bounds the loop iterations and calls of one call (default `script.DefaultBudget`, about a million), so a runaway loop stops with an error instead of freezing the game.

## Behaviors

A behavior is a script that runs for one entity. The entity names it with a `Script` component, usually set on a prefab or a level object in the editor:

```json
"Script": {"File": "enemies/bat.gs", "Params": {"Speed": 60}}
```

```go
// enemies/bat.gs
package behavior

var Speed = 40.0 // +script:param min=0 max=200 step=5
var Aggro = 80.0 // +script:param label="Aggro range"

var live = 0 // lowercase: shared by every bat

func Spawn(self) {
	live++
	self.ScriptData["home"] = self.Transform.Pos
}

func Update(self, dt) {
	self.Transform.Pos.X += Speed * dt
}

func Enter(self, other) { // collision.Enter
	if other.game.Sword != nil {
		world.Despawn(self)
	}
}

func Despawn(self) { live-- }
```

`script.Behaviors()` returns the runner that runs them. Add it to `StageSimulate` of the root, and of every scene whose entities have behaviors, where it fits against your other systems:

```go
e.AddRunner(game.StageSimulate, "player input", playerInput)
e.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
e.AddRunner(game.StageSimulate, "physics", game.Wrap(phys))
pause.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
```

A runner runs the behaviors of the entities its scene owns (`Engine.SceneOf`, see [scenes](engine.md#scenes)): the root's runner everything no pushed scene owns, a scene's runner what the scene spawned or loaded. So a pause scene's buttons run while the game below it is frozen. Every Run, in this order:

| Function | Called |
| --- | --- |
| `Enter(self, other)`, `Stay(self, other)`, `Exit(self, other)` | For the tick's `collision.Enter`, `Stay` and `Exit` events whose `Self` is a behavior entity of the scene ([collision events](collision.md#events-and-contacts)). |
| `Impact(self, other)` | For `physics.Impact` events, the same way ([physics events](physics.md#events)). |
| `Speech(self, kind, line)` | For the `speech.Event`s of the behavior entity (a line it says, a dialogue box it is), with the kind compared to `speech.Started`, `speech.Completed`, `speech.Skipped`, `speech.Stopped`, `speech.LineStarted`, `speech.LineDone` or `speech.DialogueFinished`, and the event's line number ([speech events](speech.md#events)). |
| `Spawn(self)` | The first time the runner runs the entity's script, before its first `Update`. |
| `Update(self, dt)` | Every Run, with `ctx.Time.Dt` in seconds. |
| `Despawn(self)` | Once, at the end of a Run, after the entity died or lost its Behavior. A dead `self` fails component access (`world.Alive(self)` tells), so use it for the script's own bookkeeping. |

Every function is optional. Events are readable until the end of the next tick, so a runner before physics sees the previous tick's events and one after it sees this tick's.

- **Shared and per entity.** Every entity running a file shares its module: lowercase top-level vars are one variable for all of them, in every scene. Per-entity state goes into parameters or the entity's bag.
- **Hot reload.** When the file changes, the next Run loads it with fresh top-level vars and rebuilds each entity's parameters from defaults and overrides. `Spawn` does not run again, and bags keep their data.
- **Errors.** A runtime error goes to `script.Config.OnError` with the script, the entity and the position; the entity runs again next tick. A script that is not compiled yet, or fails to, runs nothing until a version compiles.
- **A copied component** (a prefab spawn, `ecs.SetComp` with another entity's `Behavior`) starts a fresh instance with its own `Spawn`.

### Parameters

Exported (capitalized) top-level vars of a behavior are its parameters: each entity has its own values, the script's defaults with the entity's overrides from `Behavior.Params`. A parameter reads and writes like a global, and a write stays with the entity, so parameters are also typed per-entity state.

| Type | From | Override in `Params` |
| --- | --- | --- |
| `int` | `var N = 3`, `var N int` | a whole number, or an enum name |
| `float` | `var Speed = 40.0`, `var Speed float` | a number |
| `bool` | `var On = true`, `var On bool` | `true`, `false` |
| `string` | `var Name = "bat"` | a string |
| `Vec2` | `var Home Vec2`, `var Home = vec2(1, 2)` | `{"X": 1, "Y": 2}` |
| `Color` | `var Tint Color`, `var Tint = rgba(255, 0, 0, 255)` | `"#rrggbbaa"` |
| An asset type (`Sprite`, `Sound`, `Prefab`, ...) | `var Shot Sound` | an asset key, `"sfx/shot.wav"` |
| `Entity` | `var Target Entity` | in `Behavior.Refs`, not `Params` (see below) |

The type is the annotation, or the kind of the default. An asset or entity parameter needs the annotation, and its default is nil.
The runtime loads an asset parameter's key into a scope of its own the first time an entity uses it, and keeps it loaded while the runtime lives; a key of a kind the game does not link (`Voice` without package `speech`) is an error.
An entity parameter is set in `Behavior.Refs`, which maps the parameter's name to another object of the same document by id, like any entity field: `"Refs": {"Target": "boss"}`. It reads as that entity, or nil when it is left out; check `world.Alive(Target)` before using one that may have been despawned. The marker `+script:param`, on the var's line or in its doc comment, gives the editor hints: `min=`, `max=`, `step=` (numbers), `label="..."`, and `enum=idle,chase,flee` (an int parameter whose values the names stand for; an override may use a name). `Runtime.ScriptParams(h)` returns the schema (`script.Param`: name, type, default, hints) once a runner has loaded the script.

Problems with parameters are asset errors: they go to `game.Config.OnAssetError` when the script loads (a parameter without a type or default, an unknown marker key) or when an entity's parameters are built (an override for a parameter the script does not declare, a value of the wrong type, a `Refs` entry for a parameter that is not an `Entity`), and the default is used.

### In the editor

The level editor shows a `Script`'s parameters as fields of `Params`, with the script's defaults and the marker's hints: a slider for a number with `min` and `max`, a list for an enum, a picker for a color, a file field for an asset. Entity parameters show as entity fields of `Refs` (`script.RefSchema`), and renaming an object updates them. A value set back to the default is removed from `Params`, and a prefab instance writes only the parameters it changes. The game computes the schema (`Runtime.ParamsOf`, `script.ParamSchema`), so the editor reads a script as the runtime does; editing the script updates the fields. The editor build installs scripts itself when the game has not ([editor protocol](../../design/editor-protocol.md)), so install them in the game's setup if it uses them.

Behaviors run in the editor's Play, in a level and in the prefab stage, which installs scripts and the behaviors runner itself ([stages](editor.md#stages)). `Runtime.SetEnabled(false)` turns script execution off: every `script.Behaviors()` runner, the game's own too, skips its runs (no `Spawn`, `Update`, `Despawn` or collision handler; the collision events of those ticks are dropped), and `SetEnabled(true)` resumes where it stopped, so an entity that appeared meanwhile gets its `Spawn` and one that went its `Despawn`. Other script calls, such as a tween's `OnDone`, are not affected. `Enabled()` reports the switch. The editor's script switch ([modes](editor.md#modes)) sets it, so a level or a prefab can be played without its scripts.

## Script libraries

A script library is a folder of `.gs` files that share code, state and components between scripts, like a Go package.
It lives in a `lib/` folder of an [asset package](asset-library.md): `<package>/lib/<name>/*.gs`, every file starting with `package <name>`.
A `.gs` file directly in `lib/`, or in a deeper folder, is an error, and `behavior` and `system` are not library names (`system` is reserved so that an old system file gets a message that says what to do).

```
assets/
  global/
    lib/
      combat/
        components.gs    package combat: Health, Armor
        damage.gs        package combat: Damage, Kills, MaxArmor
      loot/
        loot.gs          package loot: Loot, Drop
  forest/
    creatures/golem.gs   package behavior: imports combat and loot
    golem.prefab.json    Transform, Script (golem.gs), Health, Armor, Loot
```

```go
// global/lib/combat/components.gs
package combat

// Health is what an entity can lose before it dies.
// +game:component
type Health struct {
	// +game:default=100
	// +game:editor:min=0
	Value float32
}

// Armor absorbs damage before Health.
// +game:component
type Armor struct {
	Value float32
}
```

```go
// global/lib/combat/damage.gs
package combat

const MaxArmor = 100

// Kills counts the entities Damage killed, for every importer.
var Kills int

// Damage applies d to e, armor first, and reports whether e died.
func Damage(e any, d float) bool {
	if a := e.Armor; a != nil {
		d -= a.Value
	}
	if d <= 0 || e.Health == nil {
		return false
	}
	e.Health.Value -= d
	if e.Health.Value > 0 {
		return false
	}
	Kills++
	return true
}
```

```go
// forest/creatures/golem.gs
package behavior

import (
	"global/lib/combat"
	"global/lib/loot"
)

var Hit = 12.0 // +script:param min=0 max=50

func Update(self, dt) {
	if combat.Damage(self, Hit) {
		loot.Drop(self)
		world.Despawn(self)
	}
}
```

**Imports.** Any script, a library too, imports a library by its folder path from the asset root and uses its exported names: `combat.Damage(self, 3)`, `combat.Kills++`, `combat.MaxArmor`.
The default name is the path's last element; `import c "global/lib/combat"` renames it, and an import named like an engine namespace (`math`, `prefab`, `input`, ...), `comp`, `res` or `world` needs one.
An unknown path or name and an unused import are compile errors (`could not import "<path>": no such script library is loaded (is its package mounted?)`).
Imports reach script libraries, and engine namespaces under a name of your choice: `import eb "ebiten"` lets a script write `eb.IsKeyPressed(eb.KeySpace)`.
A path without a slash names an engine namespace, a library path always has one, and the two never mix up.
The namespaces stay predeclared, so the engine API needs no import, but an import that is written must be used (`"ebiten" imported and not used`), and its name must not be a host name, a blank or dot import, or declared twice.
An unknown path is `could not import "<path>"`.
An import of another package's library makes the importing package use that package, so it mounts first, and `library.json` fences apply ([asset-library.md](asset-library.md#what-a-package-loads)).
Libraries may import each other; a package's libraries load in import order, and a cycle is reported (`import cycle between script libraries: a -> b -> a`) and none of its libraries load.

**Components.** A struct marked `+game:component` is a component like a Go one: the same markers (`name=`, `group=`, `internal=true`, `+game:default=`, `+game:editor:...`), doc comments as descriptions, levels and prefabs place it, and the editor shows it from `scripts.god.json`, which `wpix gen --scripts` writes ([tools.md](../tools.md)).
Scripts name it `comp.Armor` and read it as `e.Armor`, with no import; the loader removes the declaration before compiling, and a bare `Armor{}` fails with `undefined: Armor (did you mean comp.Armor?)`.
Field types are `bool`, `string`, `int` (int64), `int8` to `int64`, `uint8` to `uint64`, `float` (float64), `float32`, `float64`, `Vec2`, `Rect`, `Color`, `Entity` and the asset handle types (`Sprite`, `Font`, `Clip`, `Shader`, `Sound`, `Music`, `Prefab`, `Effect`, `Voice`, `Dialogue`, `Script`); an asset field holds a real handle that loads with the entity's document.
Keys are game-wide: a key that Go code or another library declares with another shape is reported (`<file>: component <key>: component "<key>" is already registered with another type (skipped)`) and the library loads without it.
A component declared in a behavior fails to load: `<file>: components are declared in script libraries: move <Name> to a library in <package>/lib/<name>/`.

**State.** A library has one set of top-level vars, shared by every importer; `init()` runs once per load.
Exported vars are not per-entity parameters: a library has no entity.
State that must outlive a reload belongs in components or `res.ScriptData`.

**Loading.** With an asset library, a package's libraries load when its files become readable, before its entries and levels: `global/` and `boot/` at boot, other packages when they are mounted.
Without one, `Install` lists the asset root (`lib/<name>/` and `<package>/lib/<name>/`); a file system that cannot list folders needs the asset library, which serves a catalog.
A library's initializers run outside a script call: they compute values but cannot change the world.
When a package's pack unmounts, its libraries unbind: a call into one fails with `library "<path>" is not loaded`, its components stay registered, and the next mount loads it again with fresh vars.
A behavior that names a library file fails with `<file> is a script library, not a behavior or system: scripts import it`.

**Hot reload.** A changed library file loads a new version at the start of the next tick that runs a script runner: its functions swap live for every importer, its vars start fresh and `init()` runs again.
A changed exported constant recompiles the scripts and libraries that import it, which folded the old value; other changes recompile nothing.
A version that fails is reported and the last good one keeps running.
A change to a library's components is reported (`<library>: components changed: restart the game to apply`) and the registered types stay.

**When to use what.** A behavior is logic of one entity with per-entity parameters, a system (a struct type in a library) is logic over many entities each tick, and the rest of a library is what several of them share: components, helpers, constants and game-wide counters.

## Data bags

A bag is a dict of script values: `e.ScriptData` holds one entity's, `res.ScriptData` data that scripts share. Use them for data with no component: an AI blackboard that a behavior and a director system both read, a script struct tied to an entity.

```go
self.ScriptData.hits = 0 // adds the bag on first use
bag := self.ScriptData
bag.hits++
self.ScriptData.quest.stage = 2 // creates the quest dict when it is missing
res.ScriptData.quest = 2 // the shared bag: change its dict, never replace it
e.ScriptData = dict{"state": "patrol"} // replaces the dict
stage := maybe(other.ScriptData.quest.stage) // nil when other has no quest
```

- `e.ScriptData` on an entity without a bag creates an empty dict and queues adding the `ScriptData` component; until the stage ends, every `e.ScriptData` of that entity returns the same dict.
- In GOD files a bag is a JSON object of plain data, the initial values: `"ScriptData": {"hits": 0, "path": [1, 2]}`. Whole numbers load as ints, other numbers as floats, arrays as lists, objects as dicts.
- A bag may hold entities: in GOD files `{"$entity": "boss"}`, the id of another object of the same document, mapped like an entity field (renames and prefab ids included). Outside a document (`json.Marshal` of a `script.Data`) an entity is `{"$entity": {"ID": 3, "Generation": 1}}`; the entities of a decoded bag become script values when a script first reads the bag.
- At run time a bag holds any script value. Saving it (`json.Marshal`, `god.Serialize`) fails on a value that is not plain data or an entity (a function, a struct, a `Vec2`), naming its path (`bag.brain.f`); saving an entity that is no object of the document fails too.
- A bag lookup is a dict lookup by string: fine for events and bookkeeping, slower than a component or a parameter in a loop over many entities.

## Values

| Script | Go | Notes |
| --- | --- | --- |
| `int`, `float`, `bool`, `string` | `int64`, `float64`, `bool`, `string` | Component fields of any int or float size read and write as these. |
| `Vec2`, `vec2(x, y)`, `Vec2{X: x, Y: y}` | `xmath.Vec2` | `+` and `-` between vectors, `*` and `/` by a number, unary `-`, fields `X`, `Y`, methods `Len()`, `Norm()`, `Dot(v)`, `Angle()`. |
| `Color`, `rgba(r, g, b, a)` | `gfx.Color` | Channels 0..255 as fields `R`, `G`, `B`, `A`; prints as `#rrggbbaa`. |
| `Entity` | `ecs.Entity` | Compares with `==`; the zero entity reads as `nil`. |
| `Sprite`, `Font`, `Clip`, `Shader`, `Sound`, `Music`, `Prefab`, `Effect`, `Voice`, `Dialogue`, `Script` | `gfx.SpriteHandle`, ... `gfx.ScriptHandle` | Asset handles: read from and assigned to component fields and parameters, compared with `==`; the zero handle reads as `nil`. A function that takes a handle also takes the asset's key ([engine namespaces](#engine-namespaces)). |
| `list{...}`, `dict{...}`, script structs, closures | | The language's own values: [lists and dictionaries](#lists-and-dictionaries), structs and closures are described in [goscript.md](../../design/goscript.md#the-language). |

`Vec2`, `Color`, `Entity` and asset handles live inside the script value itself, so making them and computing with them never allocates.

## Lists and dictionaries

Lists and dictionaries hold script values. Their literals are `list{...}` and `dict{...}`; they are not Go slices or maps.
Both are reference values: assigning one variable to another aliases the same collection.
The [generated `.gs` API reference](goscript-api.md#the-list-type) includes collection examples alongside the built-in functions.

Lists keep their element order and support integer indexing, assignment and `len`.
`append` adds elements and returns the same list, so it also creates a list when given `nil`.
A slice such as `items[1:3]` is a shallow copy; changing the slice does not change the original list.
Ranging over a list yields its index and value, and ranging over a nil list yields no values.

```go
items := list{"key", 2, nil}
items[1] = 3
items = append(items, true)
copy := items[1:3]
for i, value := range items {
	_, _ = i, value
}
```

Dictionaries map keys to values and iterate in insertion order.
Updating a key keeps its position; deleting and adding it again moves it to the end.
Indexing a missing key returns `nil`; use `value, ok := values[key]` to distinguish a missing key from a key whose value is `nil`.
`delete(values, key)` removes a key, and deleting a missing key or deleting from a nil dictionary does nothing.
Nil and NaN are invalid keys. Booleans, numbers, strings, host values and heap objects are valid keys; heap objects compare by identity, and an integral float key is equal to the corresponding int key.
When ranging over a dictionary, keys added during the loop are not visited and deleted entries are skipped.

```go
scores := dict{"red": 2, "blue": 1}
scores["red"]++
value, ok := scores["green"]
delete(scores, "blue")
for key, score := range scores {
	_, _, _ = key, score, value
}
_ = ok
```

Indexing or assigning through a nil list fails. Reading a nil dictionary has length zero, but assigning through one fails; initialize it with `dict{}` before adding entries.

A key that is an identifier can be written like a field: `d.name` is `d["name"]`, so nested data reads like a struct. Other keys (`"max-speed"`, numbers) keep the brackets.
Assigning through a dot path creates the dictionaries that are missing on the way; brackets do not.
Reading a field of a missing entry fails, unless the read is wrapped in `maybe(...)`, which gives `nil` as soon as a step before the last is `nil`:

```go
cfg := dict{"hello": dict{"world": 1}}
x := cfg.hello.world                // 1
cfg.hello.world = 2                 // same as cfg["hello"]["world"] = 2
cfg.a.b.c = 3                       // creates cfg.a and cfg.a.b
y := maybe(cfg.hello.missing.world) // nil
hp := maybe(self.Health.HP)         // nil when the entity has no Health
```

`maybe` only turns a `nil` step into `nil`: a step that holds the wrong kind of value, an index out of range or a despawned entity still fails.

## Types

Scripts need no types, but the compiler checks every type it knows and reports a mistake before the script runs.
It knows the types of literals, of annotated parameters, results, variables and struct fields, of a variable from the value it starts with, of component and resource fields, of a behavior's `self` (an `Entity`) and `dt` (a `float`), of query loop variables, and of the engine functions' arguments and results.

```go
type Enemy struct {
	HP     int
	Target Entity
}

func hit(en Enemy) { en.Hp -= 1 } // compile error: Enemy has no field Hp

func Update(self, dt) {
	self.Transfrom.Pos.X += 1 // compile error: Entity has no field Transfrom
	boss := Enemy{HP: 10}     // boss is an Enemy
	boss.HP = "lots"          // compile error: cannot use string as int in assignment
	hit(3)                    // compile error: cannot use int as Enemy in argument to hit
	n := 0
	n = 1.5 // compile error: a variable keeps the type it starts with; write n := 0.0 for a float
}
```

A list item, a dict entry, an unannotated parameter and a variable declared `any` have no known type: their uses are checked when the script runs.
A type assertion gives such a value a type: `e := v.(Enemy)` stops the script with `cannot use int as Enemy in type assertion` when `v` is not an `Enemy`, and `e, ok := v.(Enemy)` gives the zero value and false instead.
A dict parameter (`func apply(cfg dict)`) checks that callers pass a dict, not which keys it has; use a struct when the compiler should check the fields.
How the checker works: [goscript-types.md](../../design/goscript-types.md).

## Components

An entity has no methods. Its components are `e.Name`, the component's GOD key written as a selector: `e.Transform` for a component without a group, `e.mylib.Health` for one whose package or type sets the group `mylib` ([identity](../god/game-object-definition.md#identity)). Outside an entity, a component type is `comp.Name` (`comp.mylib.Health`): the root `comp` keeps component names and groups, which any package can add, apart from the API namespaces (`input`, `math`, `game.AddScore`) and the script's own names.

```go
t := e.Transform     // a reference into the World: nil when absent
t.Pos.X += 1             // writes the component in place
if e.game.Key != nil { ... }
e.game.Weapon = comp.game.Weapon{Ammo: 30} // adds or replaces, queued
world.Remove(e, comp.game.Frozen)          // removes, queued
```

- Reading `e.Name` returns a reference to the component in ECS memory. Reading and writing its fields is direct: no copy, no allocation. Nested structs are references too (`e.game.Hitbox.Box.Min.X = 2`).
- Assigning a value (`e.g.N = comp.g.N{...}` or another entity's component) copies it now and queues `SetComp` on the stage's commands, like `ctx.Commands`: the change applies after the stage. Assigning `nil` is an error: use `world.Remove`.
- A script struct field named like a component group (`game`, `mylib`, ...) is a compile error, so `x.mylib.Health` always means a component. Variables, parameters and functions may use group names. A component name that does not exist is a compile error, and a type without its root fails with a hint: `undefined: Transform (did you mean comp.Transform?)`.
- A component without a group can be a type annotation (`var t comp.Transform`). Go syntax has no three-part type, so a grouped one cannot (`var h comp.mylib.Health` does not parse): leave such vars unannotated.
- References are valid for the script call that read them. A reference kept in a top-level var and used in a later tick fails with `stale reference to <type>`, because the ECS may have moved the row; keep the entity instead.
- Field types scripts reach: bool, ints, uints, floats, string, `Vec2`, `Color`, `Entity`, asset handles and nested structs. Other fields (slices, maps, pointers to structs) fail with `field T.F (<type>) is not reachable from scripts`.
- Optional fields, pointers to a bool, number, string, `Vec2` or `Color` (the overrides of `ParticleEmitter`), read as `nil` when unset and as the value otherwise. Assigning a value sets it, assigning `nil` clears it: `e.ParticleEmitter.Rate = 40`. Assigning points the field at a new value, so copies of the component (prefab spawns share their pointers) keep theirs; it allocates.

A component literal `comp.g.N{A: 1}` names its fields; omitted fields are zero. It allocates (a literal makes a value).

## Resources

`res.Name` is the ECS resource registered with `script.RegisterResource[T](group, name)` before `Install` (`res.group.Name` when `group` is not empty). Registering makes the type known to scripts; it does not add the resource, which Go sets and removes as it likes.

```go
// Go, before script.Install:
script.RegisterResource[Settings]("", "Settings")
```

```go
// script:
if s := res.Settings; s != nil {
	s.Level++ // writes the resource
}
res.Settings.Lives = 3 // fails at run time when the resource is not set
```

- A resource is read-only for scripts: they read and write its fields, but never create, replace or remove it. `res.Settings = x` is a compile error (`cannot assign to res.Settings (read-only)`), and a script never names a resource's type, so there are no resource literals. To reset one, write its fields or call an exported Go function.
- A missing resource reads as `nil`. References to resources follow the same one-call rule as components.
- `world` has no resources, only the methods below. `Get` and `Set` are reserved resource names.

## World

| Call | Effect |
| --- | --- |
| `world.Spawn(values...)` | Queues a new entity with the given components (literals or references, copied now), makes the system's scene own it, like `ctx.Spawn`, and returns it. The entity exists after the stage: until then its components can be assigned (queued after the spawn) but reading one fails with `entity ... is spawned at the end of the stage`. |
| `world.Despawn(e)` | Queues deleting `e`; a dead entity is ignored when the commands apply. |
| `world.Remove(e, types...)` | Queues removing components: `world.Remove(e, comp.game.Frozen, comp.Sprite)`. |
| `world.Alive(e)` | Reports whether `e` is live; `nil` is not. |
| `world.Query(types...)` | A query over the entities that have every listed component. |

## Queries

```go
for e := range world.Query(comp.Transform, comp.game.Enemy).Without(comp.game.Frozen) {
	e.Transform.Pos.Y += 1
}
```

- The loop yields the entity; read its components with `e.Name`.
- `.With(types...)` adds required components, `.Without(types...)` excludes components. At most 8 of each.
- A query is built once per runtime and cached by its component sets, so writing `world.Query(...)` inline in `Update` costs a map lookup and nothing else after the first tick. The order of the types does not matter.
- Structural changes inside the loop (`Spawn`, `Despawn`, adding or removing components) are queued, so the loop never sees them.
- Loops nest freely, also over the same query.

## Costs

| Never allocates | Allocates (by design) |
| --- | --- |
| Calling `Update`, query loops, component and resource field reads and writes | Component literals, `world.Spawn`, `prefab.Spawn`, assigning a component, `world.Remove`, `world.Despawn` (queued commands) |
| Input reads, `sound.Play` with a key, `camera.AddTrauma`, `math` functions, `collision.Raycast`, collision query loops, `physics.MoveAndSlide`, `anim.Play` of the playing clip, `debug` drawing | The first call with each asset key built at run time (it loads the asset), a `Rect` a function returns (`Level.Bounds` too), `log.Print`, `speech.Say` (it composes the line), `particles.Play`, assigning an optional field |
| Running behaviors (`Update`, parameter reads and writes), bag reads | A behavior entity's first run (its parameter slice), a new bag, a bag gaining a key |
| `Vec2`, `Color` and `Entity` values and math | String concatenation, lists, dicts, closures, script structs |
| `world.Query(...)` after its first call | The first call of each distinct query |

`script/alloc_test.go` and `TestAllocsEngineAPI` check the left column at 0 allocs/op. `BenchmarkMove1000` (a query over 1000 entities, two component reads, a vector multiply-add and a write each) runs at about 0.17 ms per tick against 0.007 ms for the same `ecs.View2` loop in Go; `BenchmarkBehaviors1000`, the same work as 1000 behaviors, at about 0.25 ms.

## Engine namespaces

Scripts call the engine the way Go systems do: each subsystem is a namespace named after its Go package.

```go
package behavior

func Update(self, dt) {
	if input.Player(0).JustPressed("jump") {
		sound.Play("sfx/jump.wav")
		camera.AddTrauma(0.2)
		prefab.Spawn("global/prefabs/dust.prefab.json", comp.Transform{Pos: self.Transform.Pos})
	}
	self.Transform.Pos.X = math.Clamp(self.Transform.Pos.X, 0, 320)
}
```

A mover that animates, looks ahead and reacts to enemies in range uses the collision, physics, animation, particles and debug namespaces the same way (the layers are named with `collision.NameLayers`, and the entity has a `Collider`, `Contacts` and an `Animator`):

```go
package behavior

var Speed = 60.0

func Update(self, dt) {
	moved := physics.MoveAndSlide(self, vec2(Speed*dt, 0))
	if self.Contacts.OnWall != 0 {
		anim.Play(self, "chars/player.aseprite.json#idle")
	} else if moved.X != 0 {
		anim.Play(self, "chars/player.aseprite.json#run")
	}
	_, point, _, ok := collision.Raycast(self.Transform.Pos, self.Transform.Pos+vec2(64, 0), collision.Layer("solid"))
	if ok {
		debug.Line(self.Transform.Pos, point, rgba(255, 0, 0, 255))
	}
	for other := range collision.QueryRect(rect.Centered(self.Transform.Pos, vec2(48, 48)), collision.Layer("enemy")) {
		particles.Play("fx/spark.fx.json", other.Transform.Pos)
	}
}
```

| Namespace | Calls |
| --- | --- |
| `input` | `input.Player(n)` returns player slot `n` ([input](input.md)), `input.Any()` the combined state of every player. Their methods take the action's name: `Down`, `JustPressed`, `JustReleased`, `HeldTicks`, `Strength`, `PressedWithin(name, ticks)`, `Axis` (a float), `Vec2` (a `Vec2`), and `ConsumePress` (not on `input.Any()`). |
| `sound` | `Play(sound)`, `PlayAt(sound, pos)`, `PlayMusic(music, fadeSeconds)`, `StopMusic(fadeSeconds)`, `SetVolume(bus, v)` and `Volume(bus)` with the bus named `"sfx"`, `"music"`, `"ui"`, `"voice"` or `"bus4"` to `"bus7"` ([audio](audio.md)). |
| `camera` | `AddTrauma(t)`, `Snap()`, `SetBounds(rect)`, `Pos()`, `Zoom()`, `SetZoom(z)`, `Follow(e)`: at the end of the stage `e` gets a `camera.Target` and every other entity loses its one ([camera](camera.md)). |
| `prefab` | `Spawn(prefab, overrides...)` queues spawning the prefab with component overrides and returns the root entity, owned by the system's scene like `world.Spawn`; it fails for a prefab that is not ready. `Load(key)` returns the handle of a key and starts loading it, `Ready(prefab)` reports whether it can spawn ([prefabs](game-objects.md#prefabs)). |
| `math` | `Lerp`, `InvLerp`, `Clamp`, `Abs`, `Min`, `Max`, `Sqrt`, `Pow`, `Sin`, `Cos`, `Atan2`, `Floor`, `Ceil`, `Round`, `Sign`, `Deg`, `Rad` on floats; `LerpVec(a, b, t)` and `FromAngle(a)` on `Vec2`; the easings `EaseLinear`, `EaseInQuad` to `EaseOutBounce` of [math](math.md); the constant `math.Pi`; `Seed(n)`, `Rand()`, `RandRange(lo, hi)` and `RandInt(lo, hi)` (both ends included) from a random source per engine, seeded with 1 until `Seed`. |
| `rect` | `XYWH(x, y, w, h)`, `Centered(c, size)`, `Contains(r, p)`, `Overlaps(a, b)`, `Center(r)`, `Size(r)` on `xmath.Rect` values (fields `Min` and `Max`). |
| `log` | `Print(values...)` writes the values with the Go `log` package, prefixed `script: `. |
| `scene` | `Push(name)`, `Replace(name)` and `Pop()` queue a change of the scene stack like the Engine's calls, for scenes the game added with `Engine.AddScene` ([scenes](engine.md#scenes)); `Top()` is the name of the top scene, `Name()` the name of the scene running the script. An unknown name, and `Pop` or `Replace` with only the root on the stack, are script errors. |
| `level` | `Load(path)` loads a level into the running script's scene ([levels](engine.md#scenes)) and returns a `Level`; `Unload(l)` unloads it. A `Level` has `Done()`, `Spawned()`, `Bounds()`, `Name()`, `Path()`, `Err()` (a string, empty when fine) and `Loaded()`. A level that was unloaded, also by the pop of its scene, reads as not loaded and its methods return `nil`. `Load` reads the file during the call; a missing or invalid file is a script error. |
| `room` | `GoTo(id, spawn)`, `GoToWith(id, spawn, transition, out, in)` (`""` for the default transition; both seconds negative keep the default durations), `Room()`, `Busy()`, and `JustEntered()`, true in the tick of a swap and the next one ([rooms](rooms.md)). Without `room.Install` every call fails with `rooms are not installed`. |
| `particles` | `Play(effect, pos)` spawns a one-shot emitter at `pos` that deletes itself when done (`DespawnOnDone`), owned by the script's scene like `world.Spawn`, and returns it; `Restart(e)` and `Stop(e)` act on an entity's `ParticleEmitter` ([particles](particles.md)). |
| `anim` | `Play(e, clip)` plays a clip on the entity's `Animator` and restarts only when the clip changes, so calling it every tick is cheap; `Restart(e)`, `Done(e)`, `Frame(e)` ([animation](animation.md)). |
| `speech` | `Say(e, text)`, `SayWith(e, text, speed, instant)`, `SayAs(e, text, voice)`, `Skip`, `Stop`, `Pause`, `Resume`, `Speaking`, `Revealed` for lines; `Play(box, start)`, `Next`, `StopDialogue`, `PauseDialogue`, `ResumeDialogue`, `Playing` for dialogue boxes; the event kinds `speech.Started` to `speech.DialogueFinished` ([speech](speech.md)). Without `speech.Install` every call fails with `speech is not installed`. |
| `collision` | `Layer(name)` is the mask of a layer named with `collision.NameLayers` (an unnamed layer is `1 << n`; combine masks with `\|`). `Raycast(from, to, mask)` returns the entity hit (`nil` for a tile), the point, the normal and true, or `nil`, two zero vectors and false. `QueryPoint(p, mask)` and `QueryRect(r, mask)` are ranged as `for e := range ...`, `Contacts(e)` as `for other, normal := range ...`; their `Len()` is the number of results ([collision](collision.md#queries)). |
| `physics` | `MoveAndSlide(e, delta)` moves the entity with the options of its `Mover` component, writes its `Contacts` and returns how far it moved ([physics](physics.md#the-mover-component)). |
| `debug` | `Line(a, b, color)`, `Rect(r, color)`, `Circle(center, radius, color)` draw outlines in this tick's frame while the debug overlay is on (`gfx.DebugDraw`, [engine](engine.md)); `Enabled()` reports whether it is. |
| `tween` | `To(e, field, value, seconds)`, `From(...)`, `Kill(t)`, `Complete(t)`, `Pause(t)`, `Resume(t)`, `KillEntity(e)`, `Sequence(t...)`, the eases `tween.Linear` to `tween.Step`: [Tweens](#tweens). |
| `ebiten` | The window, the cursor, raw keys, mouse, gamepads and touches, and timing, with Ebiten's own names: [The ebiten namespace](#the-ebiten-namespace). |

- **Asset keys.** A parameter of an asset handle type takes a handle, `nil` or the asset's key. A key a script passes as a constant (a string literal or a `const`) is loaded with the script: a system or behavior starts a new version of the script only when those assets have loaded (or failed), so `sound.Play("sfx/jump.wav")` never meets a sound that is still loading. A constant key that cannot load (a malformed key, an asset kind the game does not link) fails the script with the key's position. A key built at run time loads on its first use and plays or spawns nothing until it is ready.
- **Collision results.** A query runs to its end when it is called and keeps its results in a list of the running call, so the loop sees what the last collision run found and is not affected by what its body changes. Use the value in the loop it is made for: the list is reused once the loop ends.
- **Entities.** A call on an entity that is not alive (nil, deleted, or spawned in this stage), or that lacks the component the call needs, is a script error naming it, such as `anim.Play: entity 3:1 has no Animator`.
- **Action names.** An unknown action, or one of another kind (`Axis` on a Button), is a script error naming it.
- **Errors.** A call with the wrong number or type of arguments is a script error naming the function and the argument, such as `sound.Play: argument 1: want Sound or a key, got int`.

## The ebiten namespace

The `ebiten` namespace gives scripts the Ebiten fundamentals that are not actions.
The names, arguments and results are Ebiten's, plus the edge helpers of Ebiten's `inpututil` package, so Ebiten's documentation applies.
Ebiten API that Ebiten marks deprecated is not offered: use the call named in its deprecation note.

```go
package behavior

func Update(self, dt) {
	if ebiten.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		self.Transform.Pos = vec2(x, y)
	}
}
```

Gameplay should read [actions](input.md) (`input.Player(0).JustPressed("jump")`): they are rebindable, work per player and show prompts.
Raw reads fit debug keys, "press any key", tools and prototypes.

**Raw input comes from the engine's input frame**, which the router polls once per tick, not from Ebiten itself.
A script sees what actions see: an editor's input filter, an unfocused window (everything up) and recorded replays apply to it, and every script in a tick reads the same state.
The calls allocate nothing.

| Group | Calls |
| --- | --- |
| Window | `SetWindowTitle(s)`, `SetWindowSize(w, h)`, `WindowSize()`, `SetWindowPosition(x, y)`, `WindowPosition()`, `SetWindowSizeLimits(minw, minh, maxw, maxh)` (-1 for none), `WindowSizeLimits()`, `SetWindowResizingMode(m)`, `SetWindowDecorated(on)`, `IsWindowDecorated()`, `SetWindowFloating(on)`, `IsWindowFloating()`, `MaximizeWindow()`, `MinimizeWindow()`, `RestoreWindow()`, `IsWindowMaximized()`, `IsWindowMinimized()`, `SetFullscreen(on)`, `IsFullscreen()`, `SetWindowClosingHandled(on)`, `IsWindowBeingClosed()`, `IsFocused()`, `RequestAttention()`, `Monitor()` with `Name()`, `Size()` and `DeviceScaleFactor()` |
| Cursor | `SetCursorMode(m)`, `CursorMode()`, `SetCursorShape(s)`, `CursorShape()` |
| Timing | `TPS()`, `ActualTPS()`, `ActualFPS()`, `Tick()` (the engine's tick count), `SetVsyncEnabled(on)`, `IsVsyncEnabled()`, `SetRunnableOnUnfocused(on)`, `IsRunnableOnUnfocused()`, `Quit()` |
| Keyboard | `IsKeyPressed(k)`, `IsKeyJustPressed(k)`, `IsKeyJustReleased(k)`, `KeyPressDuration(k)` (ticks), `KeyName(k)` (the label on the current layout), `AppendPressedKeys(keys)`, `AppendJustPressedKeys(keys)`, `AppendJustReleasedKeys(keys)` |
| Mouse | `CursorPosition()` (logical pixels, two ints), `Wheel()` (two floats), `IsMouseButtonPressed(b)`, `IsMouseButtonJustPressed(b)`, `IsMouseButtonJustReleased(b)`, `MouseButtonPressDuration(b)` |
| Gamepads | `AppendGamepadIDs(ids)`, `AppendJustConnectedGamepadIDs(ids)`, `IsGamepadJustDisconnected(id)`, `GamepadName(id)`, `IsStandardGamepadLayoutAvailable(id)`, `IsStandardGamepadButtonPressed(id, b)`, `IsStandardGamepadButtonJustPressed(id, b)`, `IsStandardGamepadButtonJustReleased(id, b)`, `StandardGamepadButtonPressDuration(id, b)`, `StandardGamepadButtonValue(id, b)`, `StandardGamepadAxisValue(id, a)`, `VibrateGamepad(id, strong, weak, seconds)` |
| Touches | `AppendTouchIDs(ids)`, `AppendJustPressedTouchIDs(ids)`, `AppendJustReleasedTouchIDs(ids)`, `IsTouchJustReleased(id)`, `TouchPosition(id)`, `TouchPressDuration(id)` |

**Constants** have Ebiten's names and types, so a mouse button where a key goes is a compile error and `print` shows `ebiten.KeySpace`:

| Type | Constants |
| --- | --- |
| `Key` | `KeyA` to `KeyZ`, `KeyDigit0` to `KeyDigit9`, `KeyF1` to `KeyF24`, `KeyNumpad0` to `KeyNumpad9`, `KeyNumpadAdd`, `KeyNumpadDecimal`, `KeyNumpadDivide`, `KeyNumpadEnter`, `KeyNumpadEqual`, `KeyNumpadMultiply`, `KeyNumpadSubtract`, `KeyArrowUp`, `KeyArrowDown`, `KeyArrowLeft`, `KeyArrowRight`, `KeySpace`, `KeyEnter`, `KeyEscape`, `KeyTab`, `KeyBackspace`, `KeyDelete`, `KeyInsert`, `KeyHome`, `KeyEnd`, `KeyPageUp`, `KeyPageDown`, `KeyShiftLeft`, `KeyShiftRight`, `KeyControlLeft`, `KeyControlRight`, `KeyAltLeft`, `KeyAltRight`, `KeyMetaLeft`, `KeyMetaRight`, `KeyCapsLock`, `KeyNumLock`, `KeyScrollLock`, `KeyPause`, `KeyPrintScreen`, `KeyContextMenu`, `KeyBackquote`, `KeyBackslash`, `KeyIntlBackslash`, `KeyBracketLeft`, `KeyBracketRight`, `KeyComma`, `KeyPeriod`, `KeySlash`, `KeySemicolon`, `KeyQuote`, `KeyMinus`, `KeyEqual`, and `KeyShift`, `KeyControl`, `KeyAlt`, `KeyMeta`, which stand for the left or the right key |
| `MouseButton` | `MouseButtonLeft`, `MouseButtonMiddle`, `MouseButtonRight` (back and forward are only reachable through actions) |
| `StandardGamepadButton` | `StandardGamepadButtonRightBottom`, `RightRight`, `RightLeft`, `RightTop`, `FrontTopLeft`, `FrontTopRight`, `FrontBottomLeft`, `FrontBottomRight`, `CenterLeft`, `CenterRight`, `LeftStick`, `RightStick`, `LeftTop`, `LeftBottom`, `LeftLeft`, `LeftRight`, `CenterCenter` (each after the prefix `StandardGamepadButton`) |
| `StandardGamepadAxis` | `StandardGamepadAxisLeftStickHorizontal`, `LeftStickVertical`, `RightStickHorizontal`, `RightStickVertical` (each after the prefix `StandardGamepadAxis`), from -1 to 1 with down positive |
| `CursorModeType` | `CursorModeVisible`, `CursorModeHidden`, `CursorModeCaptured` |
| `CursorShapeType` | `CursorShapeDefault`, `CursorShapeText`, `CursorShapeCrosshair`, `CursorShapePointer`, `CursorShapeEWResize`, `CursorShapeNSResize`, `CursorShapeNESWResize`, `CursorShapeNWSEResize`, `CursorShapeMove`, `CursorShapeNotAllowed` |
| `WindowResizingModeType` | `WindowResizingModeDisabled`, `WindowResizingModeOnlyFullscreenEnabled`, `WindowResizingModeEnabled` |

- **Lists.** The `Append...` calls append to the list you pass and return it, like Ebiten's: `keys := ebiten.AppendPressedKeys(list{})`. A list cannot be emptied without making a new one (a slice copies), so a call every tick costs the list.
- **Gamepads** are the engine's device ids (numbers from 16), not Ebiten's `GamepadID`s, and only the standard layout is offered; use a bindings file's `padraw:` controls for the rest. A pad that is not connected reads as up and zero. `VibrateGamepad` goes straight to the device: the profile's vibration setting scales only actions' rumble.
- **Quit.** `ebiten.Quit()` ends the game after the tick (Ebiten has no such call: it ends a game by returning `ebiten.Termination`). In the level editor it does nothing.
- **In the editor** the window calls change nothing and the getters return what the script set, so a game that goes fullscreen keeps working; see [the editor](editor.md).
- **In `game.gs`** `main` can call the window and cursor setters (`SetWindowTitle`, `SetWindowSize`, `SetWindowPosition`, `SetWindowSizeLimits`, `SetWindowResizingMode`, `SetWindowDecorated`, `SetWindowFloating`, `SetFullscreen`, `SetWindowClosingHandled`, `SetCursorMode`, `SetCursorShape`, `SetVsyncEnabled`, `SetRunnableOnUnfocused`): see [script games](script-games.md#gamegs). Every other call fails there with `ebiten.<Name>: not available in main: the game is not running yet`.
- **Errors.** An argument of the wrong type is a compile error where the type is known (`ebiten.IsKeyPressed(ebiten.MouseButtonLeft)`) and a script error naming the call and argument otherwise. A window size that is not positive is `ebiten.SetWindowSize: size 0x10: want a positive size`.
- **Not offered:** drawing (`Image`, shaders, the screen filter), `RunGame`, `SetTPS`, `SetMaxTPS`, `SetFPSMode`, `SetMonitor`, window icons, transparency and mouse passthrough, text input (`InputChars`), dropped files, raw gamepad buttons and axes. Why: [the engine API design](../../design/script-engine-api.md#ebiten-in-scripts).

## Tweens

Scripts animate component fields with the engine's [tweens](tweens.md). A field is a selector on a component type, as in a Go method expression: `comp.Transform.Pos`, `comp.Parent.Local.Pos`, `comp.Transform.Pos.X`.

```go
package behavior

func Hit(self) {
	tween.To(self, comp.Transform.Scale, vec2(1.3, 1.3), 0.1).Ease(tween.OutBack).Yoyo().Repeat(1)
	tween.To(self, comp.Sprite.Tint, rgba(255, 80, 80, 255), 0.08).Yoyo().Repeat(1)
}

func Open(door) {
	t := tween.To(door, comp.Parent.Local.Pos, vec2(0, -32), 0.5).Relative().Ease(tween.InOutQuad)
	t.OnDone(func() { log.Print("open") })
}
```

- **Fields.** A tween writes a float, `Vec2` or `Color` field of a component, at any depth inside it. A field the compiler knows to be missing (`comp.Transform.Nope`) is a compile error; any other bad field (`comp.Transform.Pos.Z`, an int field) fails the call with the field's name.
- **`To` and `From`** take the entity, the field, the value and the seconds, and return a `Tween`. Its methods are the options of [tweens](tweens.md#options) and return the tween, so they chain: `Ease(e)`, `Delay(s)`, `Speed(f)`, `Repeat(n)`, `Yoyo()`, `Unscaled()`, `Relative()`, `Additive()`, `DespawnOnDone()`, `OnDone(f)`, `Then(t)`; `Running()` reports whether it still runs. `EaseFunc` is not offered.
- **Control.** `tween.Kill(t)`, `tween.Complete(t)`, `tween.Pause(t)`, `tween.Resume(t)` and `tween.KillEntity(e)` work like their Go [counterparts](tweens.md#control); `tween.Sequence(a, b, c)` returns `a`. A tween value is a handle: on a finished or killed tween every call is a no-op.
- **`OnDone(f)`** runs the script function `f` when the tween finishes, after the tween system's pools, as a script call with the context of the scene that started the tween. An error goes to `Config.OnError`. Inside a script call (`tween.Complete`) it runs at once, as a nested call.
- **Overwrite.** `Transform.Pos`, `Transform.Scale`, `Transform.Rot`, `Sprite.Tint` and `KinematicTarget.Target` use the engine's own lenses (`tween.Pos`, ..., `physics.KinematicTargetPos`), so a script tween and a Go tween on them overwrite each other, and `Scale` counts a zero scale as (1, 1). Every other field gets one [field lens](tweens.md#fields-by-path) shared by all scripts; a game's own Go lens of that field is a separate lens.
- **Cost.** Selecting a field allocates nothing after its first use; starting a tween, its options and the control functions allocate nothing; `OnDone` allocates once.

## Exporting Go functions

A game exports its own Go functions to its scripts with a marker, and `wpix gen` writes the binding:

```go
// Score adds n points to the player's score.
//
// +script:export:ns=game
func AddScore(ctx *game.Context, n int) {
	ecs.GetResource[Score](ctx.World).Points += n
}
```

```go
game.AddScore(10)
```

- The script name is `ns.Name`: `ns` defaults to the package name and `name` to the Go name (`+script:export:ns=game,name=Score`). The function need not be exported in Go.
- `wpix gen` writes `zz__script.go` next to the package's sources; its `init` registers the functions, and `script.Install` adds every registered function, so import the package before `Install`.
- Parameter and result types: bool, ints, floats, string (named types of those too), `xmath.Vec2`, `gfx.Color`, `ecs.Entity`, asset handle types (a parameter also takes a key, as above), struct values (copied in and out), a final `...any` of component values, and `*game.Context`, which the script does not pass: it is the context of the running script call. Up to 4 results, plus a last `error` that becomes a script error. Any other type fails `wpix gen` with the function's position.
- A call allocates nothing unless the Go function does, or it passes a struct, a result struct or `...any`.

`script.Config.Env` still receives the script environment (`*goscript.Env`) before any script compiles, for host functions written by hand: `env.Func("score.Add", func(c *goscript.Call) error { ... })`. The host API is documented in the package doc of `goscript`.

## Panics

| Message | Cause |
| --- | --- |
| `script: Install called twice for this Engine` | A second `Install` on the same Engine. |
| `script: Install was not called for this Engine` | A `script.System` or `script.Behaviors` added to an Engine without a runtime, when the runner is set up. |
| `script: resource <key>: <reason>` | `RegisterResource` with a group that is not a lower-case word or a name that does not start upper case. |
| `script: resource name <name> is reserved` | `RegisterResource` with the name `Get` or `Set`. |
| `script: resource type must be a struct` | `RegisterResource` with a non-struct `T`. |
| `script: resource <key> registered twice with different types` | Two `RegisterResource` calls for the same key with different types. |

## Not built yet

The bag in the editor's inspector, scene scripts, defining scenes from scripts, debug text and the tooling (`wpix script check`, editor support) come in later milestones: [goscript.md](../../design/goscript.md#not-built-yet).
