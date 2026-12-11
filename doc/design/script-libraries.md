# Script libraries

Design of script libraries: goscript files whose exported functions, vars and constants other scripts use through imports, as in Go.
This page covers the language side in package [`goscript`](../../goscript/import.go); the engine side (where libraries live in asset packages, loading with packs, components declared in libraries) is plan work that is not built yet.

## Imports in goscript

A library is a script whose exported functions, vars and constants others use through an import, as in Go: `import "global/lib/combat"`, then `combat.Damage(hp, 3)`.
The host's `Importer` (`Env.SetImporter`) returns a `Library`, a stable handle per path that the host binds to the library's loaded `Module`.

- **Names resolve at compile time** against the bound program's exports: an unknown path or name, an unused import and an import named like a host name (it needs an alias) are compile errors; library types stay private for now.
- **Functions and vars go through slots, constants are folded.**
  `GETIMPORT` and `SETIMPORT` use a per-module slot that caches the library module and global index, checked with one atomic load, so a call through an import allocates nothing; a library has one set of globals for all importers.
- **A reload rebinds without recompiling:** a slot finds its name again on first use after a new bind, and a missing name or an unbound library is a runtime error at the use.
  Folded constants cannot follow, so the host recompiles importers when `Program.SameConsts` reports a change.
- **The host orders loading:** `ImportPaths` reads a file's imports without compiling it, and an import of a library that is not bound yet fails (`library is not loaded`), which also catches cycles.

## Not built yet

The engine side: the `lib/` folders of asset packages, loading and binding libraries in package `script`, import references in the asset library, components declared in libraries, hot reload of libraries, and editor support.
