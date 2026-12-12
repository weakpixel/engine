# Script-only games

Design of games made of goscript only: package [`scriptgame`](../../scriptgame/doc.go) and the command [`wpix-runtime`](../../tools/wpix-runtime/main.go).
The guide is [script-games.md](../guide/engine/script-games.md).

## Decisions

- **`main` describes, then the engine starts.**
  `game.gs` is `package main` with `func main()`, run once on a fresh VM with an instruction budget before the engine exists.
  A script cannot touch a half-built engine, and the editor runs the same `main` and skips `Start`.
- **The `engine` namespace is a setup API.**
  Its functions follow the Go API they map to and write into a `Game` description.
  Config literals (`engine.PhysicsConfig{...}`, `engine.SceneOptions{...}`) are goscript host types that wrap the real Go structs field by field; a field left out keeps the default.
  Go callbacks are not offered, because a script call per contact is slow.
- **The first bad call stops `main`.**
  goscript's `Call` carries no position, so a host error is wrapped with the function name and the position of the call; only whole-description problems (no `Start`) are collected.
- **`scriptgame` imports no Ebiten itself and no editor code.**
  `Load` gives the description, `Config` maps it onto `game.Config` (a fresh frozen action table per call, so one description configures any number of engines), `Setup` installs the script runtime and adds systems and scenes in call order, and `Start` adds the runner that loads the first level.
  A Go game can use the same calls and add Go systems after `Setup`.
- **`wpix-runtime` keeps one `ebiten.Game` that holds the current engine.**
  A restart builds a new engine from the new `game.gs`, swaps it in and closes the old one, so the window stays.
  A version that fails to load is printed once, the old engine keeps running, and the file's modification time is remembered so the error is not repeated.
- **`package main` is reserved.**
  `script/kinds.go` rejects it in behaviors and libraries; goscript itself gives the package clause no meaning.
- **`project.Load` stops at a folder with a `game.gs`**, like at a `go.mod`, so a script game never reads the settings of an enclosing folder.
- **The editor build is native and reads `game.gs` from disk.**
  How the browser editor receives the text of a `game.gs` outside the asset root is decided with the Studio.

## Not built yet

- Releases: prebuilt `wpix-runtime` binaries, a download and cache by `wpix`, `wpix new` for script games, `wpix run`, `wpix export`, `wpix eject`.
- Studio support for script projects and the browser editor build.
- Imports in `game.gs`, setting system fields from `game.gs`, scene enter and exit hooks from scripts.
