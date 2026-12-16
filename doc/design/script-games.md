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

## Releases

Someone without Go makes, runs and ships a script game with the downloads of one GitHub release.

- **A release is an approved `v0.N.M` tag.**
  `.github/workflows/release.yml` runs on `v*` tags, makes a draft release and uploads the assets; a maintainer publishes it.
  Tags need the maintainer's word, and a Go game can pin the same tag instead of a pseudo-version.
- **The assets are plain files.**
  `wpix_<os>_<arch>[.exe]` and `wpix-runtime_<os>_<arch>[.exe]` for linux, darwin and windows on amd64 and arm64, `wpix-runtime_web.zip` (`wpix-runtime.wasm`, `wasm_exec.js`, `index.html`) and `checksums.txt` in the format of `sha256sum`.
  `wpix` is pure Go and cross-compiles.
  The linux runtime needs cgo for Ebiten, so it is built on a native amd64 and a native arm64 runner; darwin and windows cross-compile without cgo.
- **`tools/release/build.sh <version> <outdir> [part...]` builds the assets.**
  CI calls it per runner with the parts of that runner, and a final job writes `checksums.txt` from the uploaded assets.
  The same script builds a release on a developer machine, which is how a release is checked.
  The web shell is `web/index.html` with its `wasm` meta tag pointed at `wpix-runtime.wasm`.
- **A script project pins its engine in `.weakpixel.json`** (`engine`, `v` plus a semantic version).
  `wpix new` writes the version the `wpix` was built as (`-ldflags -X`, or the module version under `go run ...@version`; a checkout has none).
  A project with a `go.mod` ignores the key.
- **`release` downloads and caches.**
  `Ensure(version, asset)` fetches the asset and the release's `checksums.txt`, compares the SHA-256 sum, writes to a temporary file and renames it, so a cached file is whole and is used offline without a network call.
  `EnsureWeb` unpacks the web zip the same way.
  `WPIX_RELEASE_URL`, `WPIX_CACHE` and `WPIX_RUNTIME` override the source, the cache folder and the runtime.
  Binaries downloaded by `wpix` carry no quarantine mark, so macOS runs them unsigned.
- **`wpix run` runs the pinned runtime, or `go run .` in a Go project.**
  With `--web` it serves the unpacked web build with the dev server, which also serves `game.gs` and publishes a change of it as the key `game.gs` on the change stream.
- **`wpix-runtime` finds its game in three ways.**
  A folder argument, the working folder when it has a `game.gs`, and otherwise the folder of its own executable (the exported layout: packed library, no hot reload).
  In the browser it reads `game.gs` and the library over HTTP (`websource.go`, the `httpfs` module); only a page opened with `?dev` listens to the change stream, so an exported site makes no requests for changes.
  One `source` interface hides the three behind the player.
- **`wpix export` writes the packs next to the program, not inside it.**
  The program stays a plain file, and code signing and macOS bundles remain possible later.
  Everything that can fail runs before the folder is written.
- **`wpix eject` adds `go.mod`, `main.go` and `editor.go`** that load `game.gs` through `scriptgame`, and refuses a folder that has a `go.mod`.
- **`engine.Mapping(name)` is in the setup namespace.**
  A script game cannot push an input mapping any other way, so without it no binding would be active.

### The editor files

A release also carries what a host needs to edit a script project without a Go toolchain: the level editor of the script game and the tool editors, as browser modules.

- **`game.gs` reaches the browser editor through the host page.**
  `hostlink.GameScript` reads the page field `gameScript`, and `host.Page.GameScript` carries it.
  Like `files`, `god` and `initial` it is a page field and not a message, so `hostlink.Version` stays 1 and an engine that predates it opens no script game.
  The host sends the current text and reloads the page when `game.gs` changes; the editor build watches nothing.
- **`wpix-runtime` has a js editor main** (`main_editor_js.go`, tags `editor` and js).
  It builds the same `host.Game` as the native editor main, through one `hostGame` over the script text, and takes the assets from the host page.
  A `game.gs` that fails to load shows no game: the page connects with an empty game and sends every error, with its position, as an `error` message right after `ready`.
- **Two more release assets, `wpix-editor_level.zip` and `wpix-editor_tools.zip`**, each with `game.wasm` and the `wasm_exec.js` of the toolchain that built it.
  The level zip is `wpix-runtime` built with `-tags editor` for js/wasm.
  The tools zip is `tools/wpix-editor` for js/wasm: the prefab stage, sheets, animations and effects.
  `build.sh editor` builds both through `go run ./tools/release/editor-files`, and the ubuntu job runs it.
- **`release.EnsureEditor(version)` returns the unpacked folders** (`editor-level` and `editor-tools` in the cache), downloaded and checked like `EnsureWeb`.
  `release.EditorFromSource(engineDir)` builds the same files with the same code (`release.BuildEditorFiles`) into `<engineDir>/build/editor-source/`; a host selects it with `WPIX_ENGINE_DIR`.
  `release` imports only the standard library, so programs in other modules can use it.
- **A release needs no compatibility table.**
  Both editors send `version` and `capabilities` in `ready`; the level editor of a script game adds `game.script`, which a host reads before it puts `game.gs` on the page.
  A host refuses a version it does not know and gates each feature on a capability.
  Releases before this protocol are not supported.
- **`tools/release/editor-smoke.cjs` checks the files** in headless Chromium behind a fake host page (`make editor-smoke`): `ready` with `game.script`, the level opens, Play runs a script system, a broken `game.gs` reports its positions, and the tool editor's `ready` carries its capabilities.

### Releasing

1. Merge the changes on `main` and check that CI is green.
2. `tools/release/build.sh v0.N.M build/release` builds the assets of this machine, for a local check (`checksums.txt` lists every file).
3. Create and push the tag `v0.N.M` (needs the maintainer's word).
4. The workflow makes the draft release and uploads the assets; check them, then publish.
5. Update the demos and games that pin a pseudo-version, if they should move to the tag.

## Not built yet

- Signing and notarization, installers, package managers and self-update of `wpix`.
- Studio support for script projects (it downloads the editor files with `release.EnsureEditor`).
- Imports in `game.gs`, setting system fields from `game.gs`, scene enter and exit hooks from scripts.
