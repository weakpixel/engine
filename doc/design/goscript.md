# goscript

Design of goscript, the scripting language of the Weakpixel engine: a dynamically typed language with Go syntax, compiled to bytecode and run on a register VM.
The host API is in the package doc of [`goscript`](../../goscript/doc.go); there is no guide page yet, because the engine integration (the `script` package) is not built.

## Goals

Scripts run inside a game tick, so the hot path must not allocate.
Calling a script function, its arithmetic, its loops and its recursion allocate nothing once the VM has warmed up (`goscript/alloc_test.go` checks it with `testing.AllocsPerRun`).
Scripts are single-threaded: there are no goroutines, channels or `select`.
Scripts import nothing; the host decides what a script can reach by registering bindings (host functions are not built yet).

## The language

A script file is valid Go syntax without a package clause and without imports.
It holds top-level `var`, `const` and `func` declarations, and any number of `func init()`.
Parameters and variables need no types; a type, where given, is an annotation (`func f(n int)`, `var hp int`) that picks the zero value of an uninitialized `var`.

Decisions:

- **The front end is Go's own.**
  `go/parser` parses the file, so a script must be valid Go, editors and `gofmt` work on it, and positions come for free.
  The loader prepends `package script` and a `//line name:1:1` directive, so every position, in compile and runtime errors, points into the file as the author wrote it.
- **A syntax check runs before compiling.**
  `checkSyntax` walks the AST and rejects every construct goscript does not support (imports, type declarations, methods, generics, `go`, `defer`, channels, type switches, `goto`, `fallthrough`, function literals, composite literals, indexing, selectors, pointers, variadic parameters), with a message for each.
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

## Values

A `Value` is two machine words: `{p unsafe.Pointer; u uint64}`.
Scalars (bool, int, float, builtin functions) store a pointer to a static per-kind sentinel in `p` and their bits in `u`.
A string stores its data pointer and its length; a function stores its `*Func` with a tag in `u`.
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
- **The package is standalone-ready.**
  `goscript` depends on the standard library only (`internal/deps` checks it) and knows nothing about the engine.

## Measured costs

`goscript/bench_test.go` runs three scripts next to the same functions in native Go (median of 5 runs, Intel Xeon 2.1 GHz, 4 cores, 2026-12-04):

| Benchmark | goscript | native Go | Ratio |
| --- | --- | --- | --- |
| `fib(25)`, recursive calls | 10.7 ms | 0.39 ms | 27x |
| Sum of squares, 1e6 iterations | 13.4 ms | 0.46 ms | 29x |
| Collatz lengths below 1e4, branchy loop | 51.8 ms | 1.87 ms | 28x |

None of them allocates.

## Not built yet

The engine integration and the rest of the language come in later milestones on the same branch:

- Strings beyond constants (concatenation at run time), lists and dicts (`list{1, 2}`, `dict{"k": v}`), structs with methods, closures, variadic parameters.
- Host functions and host types, the vector and entity types, an instruction budget per call, checks of type annotations.
- The engine integration (package `script`): script systems as `game` runners, one behavior script per entity, component access as `e.gfx.Transform`, queries, resources, editor parameters from exported vars, spawning prefabs.
- Tooling: a language server and formatter support.
