# goscript

Design of goscript, the scripting language of the Weakpixel engine: a dynamically typed language with Go syntax, compiled to bytecode and run on a register VM.
The host API is in the package doc of [`goscript`](../../goscript/doc.go); there is no guide page yet, because the engine integration (the `script` package) is not built.

## Goals

Scripts run inside a game tick, so the hot path must not allocate.
Calling a script function, its arithmetic, its loops and its recursion allocate nothing once the VM has warmed up (`goscript/alloc_test.go` checks it with `testing.AllocsPerRun`).
Scripts are single-threaded: there are no goroutines, channels or `select`.
The host decides what a script can reach by registering functions and types in an `Env` (see [Host bindings](#host-bindings)); a script imports only script libraries that the host provides (see [Libraries](#libraries)).

## The language

A script file is a valid Go file; its package clause names the file for the host ([Program.Package](../../goscript/compile.go), the engine's kinds are in [scripting.md](scripting.md)).
It holds top-level `var`, `const`, `type T struct` and `func` declarations (methods included), and any number of `func init()`.
Parameters and variables need no types; a type, where given, is an annotation that is checked at run time (see below).

Decisions:

- **The front end is Go's own.**
  `go/parser` parses the file, so a script must be valid Go, editors and `gofmt` work on it, and positions come for free.
  The file is parsed as written, package clause included, so every position, in compile and runtime errors, points into the file as the author wrote it; a file without the clause gets its own error instead of the parser's.
- **A syntax check runs before compiling.**
  `checkSyntax` walks the AST and rejects every construct goscript does not support (blank and dot imports, types other than top-level structs, interfaces, embedding, generics, `go`, `defer`, channels, type switches, `goto`, `fallthrough`, arrays, maps, 3-index slices, `&` on anything but a composite literal), with a message for each.
  When it reports anything, compiling is skipped, so each problem is reported once.
- **Every compile error is collected.**
  `Compile` returns all problems as one `errors.Join` of `*goscript.Error` values (`file:line:col: goscript: message`); the same message at the same position is reported once.
- **Numbers follow Go.**
  `int` is int64 and `float` is float64; `/` on two ints is integer division, mixing an int and a float promotes to float, integer overflow wraps, and shifts by 64 or more give 0 (or -1 for `>>` of a negative number).
  Integer division by zero is a runtime error; float division by zero gives an infinity or NaN.
- **Constants follow Go's untyped-constant rules.**
  `go/constant` folds constant expressions at arbitrary precision (`7/2 == 3`, `7.0/2 == 3.5`, `1 << 70 >> 68 == 4`), with `iota` and implicit repetition.
  A constant that does not fit int64 or float64 is a compile error, also in a const nothing uses.
- **Top-level declarations are order-independent.**
  Top-level vars initialize after the vars they use, directly or through the functions they call, otherwise in declaration order, as in Go; a cycle is a compile error.
  The `init` functions run after all vars, in source order.
- **Results are checked at run time.**
  Without types, the compiler cannot know how many values a call returns, so a mismatch (`x := f()` where `f` returns two values) is a runtime error at the call.
  `f(g())` passes all of `g`'s results and `return g()` returns them all, as in Go.
- **Strings are Go strings.**
  `+` concatenates at run time and allocates, as in Go.
  `s[i]` is the byte as an int, `s[a:b]` shares the bytes, `len(s)` counts bytes and `for i, r := range s` yields runes as ints.
  `string(x)` formats any value the way `print` does, unlike Go's `string(int)`, which scripts would never want.
- **Lists and dicts are references.**
  `list{1, 2}` and `dict{"k": v}` are the literals, because a dynamically typed script has no element types to write in `[]T{}` or `map[K]V{}`.
  `append(l, x)` appends in place and returns `l`, so Go's `l = append(l, x)` works; `l[a:b]` returns a copy.
  A dict iterates in insertion order, so replays and tests are deterministic.
  A missing key reads as nil, `v, ok := d[k]` and `delete(d, k)` work as in Go.
  A float key with an integral value is the same key as the int, consistent with `1 == 1.0`; a nil or NaN key is a runtime error.
  Deleted entries leave tombstones that are compacted when they outnumber the live ones; a compaction while a `range` runs over the dict is a runtime error ("dict changed during range") instead of skipped or repeated keys.
  `==` on lists and dicts compares identity.
- **Closures box only what they capture.**
  A capture pass before code generation finds the locals a function literal uses; only those live in a cell, every other local stays in a register.
  Loop variables are per iteration, as in Go 1.22: a captured loop variable gets a new cell each iteration.
- **Variadic parameters collect a list.**
  `func f(a any, rest ...any)` gets the extra arguments as a new list, or nil when there are none; `f(l...)` spreads a list.
- **Structs are references with Go syntax.**
  `T{A: 1}`, `T{1, 2}` and `&T{...}` all make the same thing: one heap object that assignments share.
  `var p T` starts as a new zero struct, so `p.A = 1` works as in Go; `var p *T` starts nil.
  Methods take pointer or value receivers; a value receiver that writes a field gets a copy at entry, so the caller's struct does not change, as in Go.
  Field and method names are interned to program-wide ids, and each struct type has an id-to-slot table, so `x.f` is two array loads without inline caches.
  A name that no struct or host type declares is a compile error.
  A struct remembers the Module that made it, so another Program reading it looks fields up by name and calls methods in their own Module.
- **Type annotations are checked where written.**
  Parameters are checked at function entry, `var x T = v` at the assignment and struct fields at every write; no annotation, no check and no cost.
  The names are `int` (and sized ints), `float` (`float32`, `float64`), `bool`, `string`, `list`, `dict`, `func(...)`, `any`, script structs and host types.
  An int stored in a float slot converts; nil is accepted for every reference type.
- **`panic(v)` stops the call with a runtime error** ("panic: v"); there is no `defer` and no `recover`.

## Values

A `Value` is two machine words: `{p unsafe.Pointer; u uint64}`.
Scalars (bool, int, float, builtin functions) store a pointer to a static per-kind sentinel in `p` and their bits in `u`.
A string stores its data pointer and its length.
A heap object (function, list, dict, struct, closure cell, heap host value) stores its pointer in `p` and a tag in `u` that names its kind, and for a host value its type index.
An inline host value stores a pointer to its type's sentinel in `p` and its 64 bits in `u`, so a vector is a scalar to the VM.
The pointer gets its own word because a NaN-boxed `uint64` would hide pointers from the garbage collector.

The two-word layout was measured against a plainer three-word one (`{kind, u, p}`) on the VM's hot shape, an add loop over registers (`BenchmarkLayout16`, `BenchmarkLayout24`).
The 16-byte layout was faster (median 168 ns against 214 ns per 64 adds, Intel Xeon 2.1 GHz, 2026-12-04), so it stays.

## Compiler and VM

The VM is a register machine with 32-bit instructions, `op:8 A:8 B:8 C:8` or `op:8 A:8 Bx:16`.
A names a register; in arithmetic and comparisons B and C are RK operands, a register below 128 and a constant from 128 on, so `x = y + 1` is one instruction.
A function has at most 128 registers (parameters, locals and temporaries) and 65536 constants.

Decisions:

- **Registers are allocated like a stack.**
  A local takes the next free register when declared and keeps it until its block ends; temporaries go above the locals and are released after each expression.
  The frame size is the highest register used.
- **Arguments are passed in place.**
  A call puts the callee in a register and the arguments right after it; the callee's frame starts at the first argument, and the results land where the callee was.
  A call copies nothing and needs no allocation.
- **One register file and one frame stack per VM.**
  Every Module loaded into a VM shares them.
  Both grow by doubling, only when a call goes deeper than any call before, so steady-state calls never grow them (`TestRegisterFileSteadyState`).
- **The dispatch loop is one flat switch.**
  It keeps the current frame's code, constants, globals and register window in locals, and handles the int cases of `+`, `-`, `*`, `<` and `<=` inline; every other case calls a slow path that returns an error message.
- **Runtime errors are returned, not panicked.**
  A `*RuntimeError` carries the position of the failing instruction and a trace of the active calls; the VM unwinds the failed call and stays usable.
  Panics are for host programmer errors only, such as calling a nil `*Func`.
- **A Program is immutable; a Module owns the globals.**
  Loading the same Program twice gives two Modules with their own globals and the shared code.
- **Calls are reentrant.**
  A host function may call `Func.Call`; the inner call runs on top of the outer one in the same register file and frame stack.
- **A budget stops runaway scripts.**
  `Options.Budget` counts loop iterations (backward jumps and `range` steps) and calls of one outermost `Func.Call`; running out is a runtime error.
  Counting branches instead of instructions keeps the check off straight-line code.
- **The package is standalone-ready.**
  `goscript` depends on the standard library only (`internal/deps` checks it) and knows nothing about the engine.

## Host bindings

The host registers what scripts may use in an `Env` before compiling, so the compiler resolves every host name and an unknown one is a compile error.
An `Env` only grows and is safe for concurrent use: a compile holds a read lock and sees the names of the moment it started, so a host can add a library's components while asset workers compile.
The API is in the package doc and `goscript/example_test.go`; the decisions:

- **A host function is `func(*goscript.Call) error`.**
  `env.Func("sound.Play", fn)` registers it; a dotted name makes a namespace, which a script uses only as `sound.Play`.
  `Call.Args` is a slice of the VM's registers and `Call.Return` writes results back, so a host call copies no arguments and allocates nothing.
- **A host type is inline or heap.**
  An inline type keeps its value in 64 bits (`Type.Make`, `Type.Bits`), so a two-float32 vector costs what an int costs.
  A heap type wraps a Go pointer (`HostValue`, `HostPointer`), with generics instead of reflection.
  A type has optional fields (get and set), methods, arithmetic operators (`Binary`), equality and formatting, composite literals (`New`, called with the literal's field names and values) and range loops (`Range` and `Next`, with the loop state kept in a VM register).
  `Select` reads fields known only at run time, and `TypeSelect` reads a field of the type value itself (`comp.Transform.Pos`, a field path the engine's tweens take); the compiler accepts `T.f` only when `f` is in the type's `Fields` and the type has `TypeSelect`.
  The type index takes 16 bits of a heap value's tag word (at most 8191 host types, above the ECS's 4096 components), and 32 more bits are the host's own (`Type.Ref`, `Type.Deref`), so a host can check a generation or an epoch on every access without a lookup.
- **Engine-shaped names.**
  A host type, function or global may be named `ns.Name`, which puts it in namespace `ns`, and namespaces nest: `comp.mylib.Health` makes `comp` and `comp.mylib` namespaces and compiles to one constant.
  A host field named `g.Name` makes `g` a reserved group: `x.g.Name` compiles to one field access, and a script struct field named like a group is a compile error, so the selector cannot mean anything else.
  Other script names may equal a group, because `x.g.Name` reads only the field name; that way a host can add groups without breaking scripts.
  Go syntax allows a nested name as a literal type, an argument or a map key, but not as a type annotation, so a type such as `comp.mylib.Health` has no annotation; a two-part `comp.Sprite` has one.
  A host type name used as a value (`comp.Sprite` in `world.Remove(e, comp.Sprite)`) is a constant that `TypeOf` reads back.
  `Env.Global` registers a read-only global (`world`, `res`), and `Env.FieldType` registers a type that is reachable by field access only, such as a struct nested in a component.
  A field without a setter is read-only; the compiler knows a global's type, so assigning such a field of a global (`res.Settings = x`) is a compile error, while a write to one of its fields (`res.Settings.Lives = 3`) goes through the reference with no write-back.
- **Hooks get the VM.**
  Field, `Range` and `Next` hooks receive the running `*VM` and may return an error, which becomes a runtime error at the access; `VM.SetHost` and `VM.Host` carry the host's own state (the engine's runtime) to them.
- **Parameters are exported top-level vars.**
  `Program.Params` lists them with their annotation and comments, and `Module.SwapParams` exchanges their global slots with a host slice, so one Module serves many objects (a behavior's entities) with values per object.
  A script reads a parameter as an ordinary global; a call costs two small copies, and the VM needs no instruction for it.
  Markers in the comments are the host's (`+script:param` in the engine).
- **Writes to inline values write back.**
  `b.Pos.X = 1` sets the field on a copy of the inline vector and stores the copy back into `b.Pos`; for a heap value the store is skipped at run time.
- **The core stays engine-agnostic.**
  Vectors, colors, entities and components are bindings of the engine's `script` package ([scripting.md](scripting.md)), not built into goscript; the tests prove the mechanism with test types.

## Libraries

A library is a script whose exported functions, vars and constants others use through an import, as in Go: `import "global/lib/combat"`, then `combat.Damage(hp, 3)`.
The host's `Importer` (`Env.SetImporter`) returns a `Library`, a stable handle per path that the host binds to the library's loaded `Module` (the engine's side is in [scripting.md](scripting.md)).

- **Names resolve at compile time** against the bound program's exports: an unknown path or name, an unused import and an import named like a host name (it needs an alias) are compile errors; library types stay private for now.
- **Functions and vars go through slots, constants are folded.**
  `GETIMPORT` and `SETIMPORT` use a per-module slot that caches the library module and global index, checked with one atomic load, so a call through an import allocates nothing; a library has one set of globals for all importers.
- **A reload rebinds without recompiling:** a slot finds its name again on first use after a new bind, and a missing name or an unbound library is a runtime error at the use.
  Folded constants cannot follow, so the host recompiles importers when `Program.SameConsts` reports a change.
- **The host orders loading:** `ImportPaths` reads a file's imports without compiling it, and an import of a library that is not bound yet fails (`library is not loaded`), which also catches cycles.

## Allocation rules

Making something allocates: a list, a dict, a struct, a closure (plus a cell per captured local), a string concatenation, a variadic argument list, a heap host value.
Using it does not: calling a script function or a closure, reading and writing struct fields, list items and dict entries, calling methods and host functions, ranging over lists and dicts, and arithmetic on inline host values.
`TestAllocsZero` and `TestAllocsZeroObjects` in `goscript/alloc_test.go` check these hot paths at 0 allocs.

## Measured costs

`goscript/bench_test.go` runs scripts next to the same work in native Go (median of 5 runs, Intel Xeon 2.1 GHz, 4 cores, 2026-12-04, after milestone 2):

| Benchmark | goscript | native Go | Ratio |
| --- | --- | --- | --- |
| `fib(25)`, recursive calls | 14.7 ms | 0.37 ms | 40x |
| Sum of squares, 1e6 iterations | 17.2 ms | 0.43 ms | 40x |
| Collatz lengths below 1e4, branchy loop | 46.7 ms | 1.97 ms | 24x |
| 1000 structs with two host vectors, one update | 0.17 ms | 0.002 ms | 85x |

None of them allocates.
The struct update pays for a field lookup and a host operator call per access; a script is meant to drive game logic, not inner loops over thousands of objects.

## Not built yet

The engine core (package `script`: values, components, resources, the world, queries, script systems) is built; what the engine integration still lacks is listed in [scripting.md](scripting.md#not-built-yet).
The language itself still lacks:

- Tooling: a language server and formatter support.
