# Script libraries

Design of script libraries: goscript files whose exported functions, vars and constants other scripts use through imports, as in Go, and which declare components and resources.
The language side is package [`goscript`](../../goscript/import.go); the engine side is package [`script`](../../runtime/script/library.go) with hooks in [`asset/library`](../../runtime/asset/library/library.go).
The guide is [scripting.md](../guide/engine/scripting.md#script-libraries).

## Imports in goscript

A library is a script whose exported functions, vars and constants others use through an import, as in Go: `import "global/lib/combat"`, then `combat.Damage(hp, 3)`.
The host's `Importer` (`Env.SetImporter`) returns a `Library`, a stable handle per path that the host binds to the library's loaded `Module`.

- **Names resolve at compile time** against the bound program's exports: an unknown path or name, an unused import and an import named like a host name (it needs an alias) are compile errors; library types stay private for now.
- **Functions and vars go through slots, constants are folded.**
  `GETIMPORT` and `SETIMPORT` use a per-module slot that caches the library module and global index, checked with one atomic load, so a call through an import allocates nothing; a library has one set of globals for all importers.
- **A reload rebinds without recompiling:** a slot finds its name again on first use after a new bind, and a missing name or an unbound library is a runtime error at the use.
  Folded constants cannot follow, so the host recompiles importers when `Program.SameConsts` reports a change.
- **The files of a library share their import names:** they compile as one module, so the same import in a second file is the same name, and one name for two libraries is an error.
- **The host orders loading:** `ImportPaths` reads a file's imports without compiling it, and an import of a library that is not bound yet fails (`library is not loaded`), which also catches cycles.

## Libraries in asset packages

- **A library is a folder, `<package>/lib/<name>/`, and its import path.**
  The folder is fixed so the runtime finds a package's libraries from the catalog's file list without a configuration, and so `wpix gen --scripts` finds their components without running the game.
  Library names are not unique game-wide (two packages may each have an `ai`); the path is the identity.
- **Libraries load in a mount hook, synchronously.**
  `asset/library` calls `OnMount` hooks when a package's files become readable and before its entries load, so a library is bound before any script of its package compiles on an asset worker; the importer then only looks libraries up.
  A hook added late catches up on readable packages, because `game.New` mounts `boot/` and `global/` before a game calls `script.Install`.
  Without an asset library, `Install` lists the asset root instead.
- **Imports are package uses.**
  The catalog reads a `.gs` file's import paths (`ImportsOnly` parse) as references, so the imported library's package mounts first and fences check it; the runtime needs no import order across packages.
- **A library keeps its handle across unmounts.**
  An unmount hook unbinds the libraries of a package whose last pack unmounted; a remount loads them again into the same `Library` handle, so importers compiled earlier work again without recompiling.

## Components in libraries

- **One builder, one type.**
  `script/decl` turns marked structs into `god.ComponentSchema`s, and `god.RegisterSchemaComponent` builds the type with `SchemaComponentType`, the same builder the editor uses for a GOD file, so the library and `scripts.god.json` give one `reflect.Type` and register once.
  Asset fields are handle types, so `decodeAssets` loads them like the fields of Go components.
- **The environment grows.**
  A library's components are added as `comp.<key>` types and `Entity` fields with `Env.Type` and `Env.AddField` under the environment's lock, while other scripts compile.
- **Shapes do not hot-reload.**
  A component's type is registered with the ECS for the process; a reload that changes the shapes is reported and the old types stay, while the functions still swap.

## Resources in libraries

- **A marker, not a call.**
  `+game:resource` on a struct follows library components, `wpix gen --scripts` reads it without running the game, and the compiler knows the fields.
  A call such as `res.Register("Session", dict{...})` would have no types, and whether a name exists would depend on what ran before.
- **The runtime holds the value, not the World.**
  The ECS keys resources by a Go type known at compile time, and no Go code could name a type built from a script.
  The runtime lives as long as its World, so scripts see no difference.
- **Its own type identity.**
  `SchemaComponentType` returns one Go type for equal keys and fields, so a component and a resource with the same name could share one.
  A resource's type is built with the key `resource:<key>`, which no component key can be.
- **One owner per key**, stricter than for components: two libraries that share one state by accident is a bug that is hard to see.
- **Values outlive the code.**
  The value belongs to the runtime, so reloads and unmounts do not touch it; a change of the fields needs a restart, as for components.
- **The editor puts the values back at Stop.**
  Play takes a copy (`Runtime.ResourceValues`) instead of resetting to the defaults, because `init` may have written values and does not run again.
  Fields are plain values, so the copy is shallow; this and the GOD schema are why `list` and `dict` fields are refused.
- **Declarations first.**
  Libraries that load together register their components and resources before the first one compiles, because `comp` and `res` names need no import and so no import order puts the declaring library first.

## Systems in libraries

A script system is a struct type of a library, named by the library's path and the type (`script.System("global/lib/moves", "Movement")`), decided 2026-12-12 to replace `package system` files.
A library is where a system's helpers, vars and components already live, so a system needs no file kind of its own and a library can hold several of them.

- **The runtime names the type, importers do not.**
  `Module.NewStruct` and `Module.Method` of goscript find a struct type and its methods by name, so the type need not be exported and exported types across imports stay out of scope.
- **The runner follows the library handle's module.**
  A library keeps its `Library` handle across reloads and unmounts, so the runner compares `Library.Module()` with the module its value came from: a different module (a reload, a remount) makes a fresh value and calls `Init` again, and nil (unmounted) stops `Update`.
  Field values are not kept across a reload.
- **The runner waits for the library, not the other way round.**
  A library loads when its package mounts, so a system added before that polls on each `Run`.
  After 120 ticks without any library of that path it reports once that the library is not loaded; a library that is known but failed, or unmounted, is not reported again.
- **Libraries load the assets of their constant keys.**
  Like a behavior, a library passes constant keys to exported functions (`prefab.Spawn("...")`); `buildLibrary` loads them into a scope the library version holds (`scriptDeps`, released on the next version and on unmount), and the system starts only when the library's scope and those of the libraries it imports, transitively, are done.
- **`package system` stays a reserved clause**, so an old file reports `package system: script systems are struct types in a library` instead of a generic clause error.

## Hot reload

The runtime loads each library file a second time as a plain asset (`librarySource`) only to learn from the asset server when it changes; the first script runner of a tick polls the versions, which allocates nothing.
A new version rebinds the handle, so importers find their names again on next use.
Importers that folded a changed constant (`Program.SameConsts`) are recompiled: libraries at once, scripts through `asset.Server.Changed`.
The runtime records importers when they compile, scripts on asset workers, so the graph is guarded by a mutex.

## Measured costs

Linux amd64, Go 1.27, `go test ./runtime/script/ -bench`:

| Benchmark | Result |
| --- | --- |
| `BenchmarkMove1000` (Go component) | about 208 µs, 0 allocs |
| `BenchmarkLibraryMove1000` (library component) | about 226 µs, 0 allocs |
| `BenchmarkLibraryParse` (the two-file `combat` library, per mount) | about 129 µs, 71 KB, 1160 allocs |

A query, a field access and a call through an import on a library component allocate nothing (`TestAllocsLibrary`).
A browser build with a packed `global/` loads its libraries on the pack's mount like a native one.

## Not built yet

Methods on library components, exported library struct types, and `list` and `dict` fields of resources.
