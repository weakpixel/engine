# Script libraries

Design of script libraries: goscript files whose exported functions, vars and constants other scripts use through imports, as in Go, and which declare components.
The language side is package [`goscript`](../../goscript/import.go); the engine side is package [`script`](../../script/library.go) with hooks in [`asset/library`](../../asset/library/library.go).
The guide is [scripting.md](../guide/engine/scripting.md#script-libraries).

## Imports in goscript

A library is a script whose exported functions, vars and constants others use through an import, as in Go: `import "global/lib/combat"`, then `combat.Damage(hp, 3)`.
The host's `Importer` (`Env.SetImporter`) returns a `Library`, a stable handle per path that the host binds to the library's loaded `Module`.

- **Names resolve at compile time** against the bound program's exports: an unknown path or name, an unused import and an import named like a host name (it needs an alias) are compile errors; library types stay private for now.
- **Functions and vars go through slots, constants are folded.**
  `GETIMPORT` and `SETIMPORT` use a per-module slot that caches the library module and global index, checked with one atomic load, so a call through an import allocates nothing; a library has one set of globals for all importers.
- **A reload rebinds without recompiling:** a slot finds its name again on first use after a new bind, and a missing name or an unbound library is a runtime error at the use.
  Folded constants cannot follow, so the host recompiles importers when `Program.SameConsts` reports a change.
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

## Hot reload

The runtime loads each library file a second time as a plain asset (`librarySource`) only to learn from the asset server when it changes; the first script runner of a tick polls the versions, which allocates nothing.
A new version rebinds the handle, so importers find their names again on next use.
Importers that folded a changed constant (`Program.SameConsts`) are recompiled: libraries at once, scripts through `asset.Server.Changed`.
The runtime records importers when they compile, scripts on asset workers, so the graph is guarded by a mutex.

## Measured costs

Linux amd64, Go 1.27, `go test ./script/ -bench`:

| Benchmark | Result |
| --- | --- |
| `BenchmarkMove1000` (Go component) | about 208 µs, 0 allocs |
| `BenchmarkLibraryMove1000` (library component) | about 226 µs, 0 allocs |
| `BenchmarkLibraryParse` (the two-file `combat` library, per mount) | about 129 µs, 71 KB, 1160 allocs |

A query, a field access and a call through an import on a library component allocate nothing (`TestAllocsLibrary`).
A browser build with a packed `global/` loads its libraries on the pack's mount like a native one.

## Not built yet

Methods on library components and exported library struct types.
