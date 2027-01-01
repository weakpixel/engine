# goscript static types

goscript is dynamically typed, with a gradual type checker on top: the compiler checks what it knows about types and leaves the rest to the VM.
This page covers the checker, the type assertions it relies on and dict keys read as fields; the language itself is in [goscript.md](goscript.md), and what scripts see is in the [scripting guide](../guide/engine/scripting.md#types).

```go
type Enemy struct{ HP int }

func Update(self, dt) {
	self.Transfrom.Pos.X += 1 // compile error: Entity has no field Transfrom
	boss := Enemy{HP: 10}
	boss.HP = "lots"                       // compile error: cannot use string as int in assignment
	st := self.ScriptData["state"].(Enemy) // checked when it runs, typed after
	st.Hp = 1                              // compile error: Enemy has no field Hp
}
```

## Decisions

- **The checker is a pass of its own** (`goscript/typecheck*.go`).
  It runs after the declarations are collected and before code is generated, and reports errors only.
  The code it lets through is generated exactly as without it, so the checker changes no speed and no allocation.
  Keeping it apart from code generation keeps the compiler readable and lets a later language server reuse it.
- **Every expression has a static type, any by default.**
  A type is a scalar (`int`, `float`, `bool`, `string`), `list`, `dict`, a function signature, a script struct or a host type, or any.
  A check runs only when both sides are known; anything involving any is checked by the VM at run time, as before.
  There are no generics, interfaces or union types.
- **Where types come from.**
  Annotations (parameters, results, `var x T`, struct fields), literals, `x := expr` (the type of `expr`), field reads, the declared results of a call, host globals, typed host fields and signatures, hook parameters, range loops and type assertions.
  An unannotated top-level var stays any: the exported ones are parameters whose values come from the editor.
  An unannotated parameter of an ordinary function stays any; it is not inferred from callers.
- **Locals keep the type they start with, as in Go**.
  `x := 1; x = "a"` is a compile error; `var x any = 1` stays dynamic.
  `x := 1; x = 1.5` is an error too: an untyped integer constant fits a float (`speed := 0.0; speed = 1`), a float never fits an int.
  An int fits a float slot, because the VM converts it when it stores into an annotated slot.
- **What the checker reports** (the texts follow the VM's run-time messages where both exist):
  a field or method a known type does not have (`Enemy has no field Hp`), a value that does not fit a typed variable, field, argument, result or range variable (`cannot use string as int in assignment`), argument and result counts of known signatures, operands an operator does not support, non-bool conditions, ranging over a scalar, and bad arguments of `len`, `int` and `float`.
  Messages name script structs and host types by name.
- **Unknown field names on unknown types.**
  A selector on a receiver of unknown type keeps the older rule: the name must be a field or method of some struct or host type, so a misspelled name is still caught.
  The checker records the selectors whose receiver it knows, and the compiler skips the older rule for them, so each problem is reported once.
- **The host declares its types.**
  A `goscript.Field` has a `Type`, a host type has `MethodTypes` and `RangeKey`/`RangeValue`, `Env.TypedFunc` registers a function with a `Signature`, and `Env.Hook` gives the parameters of a package's named functions their types.
  All of it is optional: a member without a type is any.
- **The engine declares** the types of component and resource fields (from reflect: ints, floats, bools, strings, `Vec2`, `Color`, `Rect` and nested structs), the entity's component fields, `ScriptData` as dict, the world's and a query's methods, `for e := range query` as Entity, `vec2` and `rgba`, and the exported Go functions (the `+script:export` glue writes `bind.Type`s for each parameter and result).
  Entity fields inside components, asset handles (which also take keys) and optional fields stay any.
  Behavior hooks are typed: `Spawn(self)`, `Update(self, dt)` with `dt` a float, `Despawn(self)`, `Enter`, `Stay` and `Exit(self, other)`, `Impact(self, other, speed, normal)`, `Speech(self, kind, line)`.
  A hook parameter written with another type is a compile error.
- **Value types start at zero.**
  A host type with `ZeroValue` starts a declared var at its zero, as in Go, because `var v Vec2; v.X` would otherwise compile and then fail on nil.
  `Vec2`, `Color` and `Rect` set it; `Entity` and asset handles read their zero as nil anyway.
  A `Rect` has 16 bytes and a script value holds 8, so it is a reference: copying it on every assignment would allocate and need a rule of its own in the VM.
  It therefore follows script structs: a var gets a new one, a struct field starts as nil.
- **Only `Rect` has a name among the nested structs.**
  Functions take and return it, so scripts need to annotate it.
  `Insets`, `Pose`, `Local` and `ParallaxLook` are only reached as fields of their component.
- **Type assertions narrow.**
  `v.(T)` checks when it runs that `v` has exactly type `T`: no int to float conversion, and nil never fits, as in Go.
  A miss stops the script with `cannot use int as Enemy in type assertion`.
  `v, ok := v.(T)` gives the zero of `T` and false instead.
  Two opcodes, `ASSERT` and `ASSERTOK`, do it without allocating.
  Type switches are not supported yet.

## Dict keys as fields

```go
cfg := dict{"hello": dict{"world": 1}}
x := cfg.hello.world                // 1, same as cfg["hello"]["world"]
cfg.a.b.c = 3                       // creates the missing dicts a and a.b
y := maybe(cfg.hello.missing.world) // nil instead of "field world of nil"
z := cfg["max-speed"]               // keys that are not identifiers keep the brackets
```

- **`d.name` on a dict is `d["name"]`.**
  It is decided at run time, so it works on a value of unknown type that holds a dict, and the checker accepts any name on a receiver typed `dict` or any.
  On a known struct, entity or host type a missing name is still a compile error.
  The name wraps the program's interned string, so a dot read allocates nothing and costs the same as the bracket read (`BenchmarkDictRead`).
- **Dicts never get methods.**
  Dict operations stay builtins (`len`, `delete`), so a dot on a dict always means an entry and never changes meaning when a method is added.
- **Writes create missing dicts.**
  In an assignment, each intermediate dot step (`GETFIELDINIT`) on a dict whose entry is missing or nil stores a new empty dict: `d.a.b.c = 1` creates `d.a` and `d.a.b`.
  A step that holds something else (an int, a struct) still fails, bracket steps keep Go's behavior (`d["a"]["b"] = 1` fails on a missing parent), and reads never create anything.
  The point is nested script data without setup code, such as `self.ScriptData.quest.stage = 2`; the price is that a misspelled key on a write makes a new branch instead of failing.
- **`maybe(chain)` reads a chain that may break.**
  A trailing `?` (`a.b.c?`) is not Go syntax: `go/parser`, `wpix script fmt`, Studio's syntax check and Go editors would all reject it, so the optional chain is a builtin that the compiler expands.
  The chain is selectors and index expressions on any root; after each step but the last, `JMPIFNIL` jumps to the end with the nil as the result, so it costs one test per step and no call.
  It catches nil only: a missing entry, an absent component (`maybe(self.Health.HP)`), a nil field or struct; a wrong type, an index out of range or a stale entity still fails.
  Its static type is the chain's for reference types and any for scalars, which the nil would contradict.
  Without `maybe`, a field of nil fails as before.
- **Component groups inside a dict path.**
  `d.g.N` with `g` a component group compiles to one joined field `g.N`; on a dict the VM splits it again into two steps, so `d.combat.hits` works even when a library declares a group `combat`.

## Not built yet

- Type switches (`switch x := v.(type)`).
- Types for library imports: a call into an imported library is any.
- Faster opcodes from known types (direct struct slots).
- Editor tooling on top of the checker: Studio's check is syntax only.
