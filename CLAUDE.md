# Weakpixel Engine

A 2D game engine for Go: the Engine Runtime on Ebiten (module `github.com/weakpixel/engine`, Go 1.27, MIT) on top of the Weakpixel ECS (`github.com/weakpixel/ecs`), plus a generator that turns `// +game:*` annotated structs into typed Game Object views and a JSON definition (GOD) of their components.

## The docs are the spec

`doc/` holds all documentation ([doc/README.md](doc/README.md) is the map). `doc/guide/` is the public API and behavior: implement against it; `doc/guide/start/` teaches new users, and tests run its tutorial and the scripts of [goscript.md](doc/guide/engine/goscript.md). `doc/design/` is how and why, plus what is not built yet; [doc/design/README.md](doc/design/README.md) lists every page with its status, so read that table and then only the page you need. Every topic has one home; link to it.

- Code and a doc disagree: fix the code, or fix the doc in the same change and say so. Never silently pick one.
- Behavior the docs leave open: decide, implement, test, and add it to the doc.
- Panic messages in a doc's panic table are API; tests assert them with `strings.Contains`.

## Layout

| Area | Code | Read |
| --- | --- | --- |
| Packages, modules, dependency rules | everything | [architecture.md](doc/design/architecture.md), [packages.md](doc/design/packages.md) |
| Game Objects, GOD, prefabs | `runtime/god`, `tools/wpix`, `tools/internal/{gen,goddoc}`, `testdata/gametypes`, `tools/internal/gen/testdata/extmod` | skill `game-object-gen` |
| Engine Runtime | root packages: `game`, `gfx`, `render`, `input`, `runtime/...`, `formats/...`, `support/...` | [doc/guide/engine/](doc/guide/engine/README.md) |
| goscript (scripting language) | `goscript`, `runtime/script` (engine integration) | [goscript.md](doc/design/goscript.md), [scripting.md](doc/design/scripting.md) |
| Web builds | `web` | [web.md](doc/guide/engine/web.md) |
| Level editor, tools | `editor/...`, `tools/wpix-editor` | [editor.md](doc/design/editor.md), [editor-protocol.md](doc/design/editor-protocol.md), [tool-shell.md](doc/design/tool-shell.md) |
| Benchmarks | `bench/` | [architecture.md](doc/design/architecture.md#cross-cutting-conventions) |

Other repositories:

- **weakpixel/ecs, weakpixel/asset, weakpixel/voice** are their own modules and never name the engine. A change merges there first; then an engine PR bumps the version (`go.mod`, and `extmod` for ECS; `go mod tidy`). Work across them with an untracked `go.work` (`go work init . ../ecs`), never a committed `replace`, and never edit the module cache.
- **weakpixel/studio** is the editor host: it speaks the editor and tool protocols (`hostlink.Version`), and a protocol change merges here first. Studio pins a merged engine commit or tag, so an engine feature reaches its users only after a bump there.
- **The demos and weakpixel/contrib** (optional add-on modules) build on this module; nothing here imports them, and the docs don't name the demos.
- `runtime/god`, [generator.go.tpl](tools/internal/gen/generator.go.tpl) and generated Game Object code use the ECS API: an ECS change that breaks them updates them in the same change.

## Workflow

A feature goes through these steps; skill `engine-feature` has the details, the layers a feature reaches and the checks that are easy to miss:

1. **Scope** what exists, which repositories change and in which order, and whether it breaks something.
2. **Plan** (`/plan`) if [one is needed](#when-a-plan-is-needed), and wait for the user's OK.
3. **Branch**: `feature/`, `fix/` or `chore/`. Nobody pushes to `main`.
4. **Build** every layer it reaches: runtime, file format and schema, scripts, editor and protocol, MCP, docs, with tests in the same step.
5. **Check** once at the end, by the table under [Final checks](#final-checks).
6. **Deliver**: hand over or open the PR, by the table below. The title reads well in the changelog and has `!` when it breaks something.
7. **Follow up** after the merge: the bump in Studio, and the plan's end.

### Who commits, pushes and opens the PR

| | On the user's machine | In a Claude Project |
| --- | --- | --- |
| How to tell | The default, also for Codex | The session's own instructions say that it works in a project thread, or tell it to push a branch or open a PR |
| Branch | Work in the user's checkout. If it is on `main`, propose a branch name | Create it from the latest `origin/main` |
| Commit | Only when the user asks | Yes, on the branch |
| Push, PR, CI fixes | **The user does it.** Hand over: the changed files, a PR title and description, the checks that ran and that did not | Push, open the PR, keep CI green |
| Merge, tag, release | The user | The user |

A direct request ("commit this", "open the PR") always wins over this table, for that one time.

### When a plan is needed

No plan when **all** of this holds; otherwise `/plan`. In doubt, ask in one line.

- The change stays in one repository and one area, and the way to do it is clear.
- It adds or changes no exported API, file format, script name, protocol message or dependency.
- No decision is open that the user would want to make.

| No plan | Plan |
| --- | --- |
| Fix a wrong bounds check, with its test | A fix that changes what a saved file means |
| Correct a guide page or a log message | A new field in `game.json` or in a world |
| Rename an unexported function | A new component, script function or `wpix` command |
| Do exactly what the user spelled out in one file | Anything that also needs a change in ECS or Studio |

### Where plans live

- **Plans are never committed.** A plan is a working paper, and it is the record of the work while the work lasts: keep it current.
- **On the user's machine** they are in `plan/` of this repository. Git ignores that folder and the files stay there. Leave plans you did not write alone, whatever their status.
- **In a Claude Project** they are in the shared folder that the project's instructions or memory name, so other threads see them.
- What must outlive the plan goes into `doc/`, because readers of the repository never see a plan. Don't link to a plan from a committed file.

`/plan <request>` writes one plan file and no code. `/implement [plan-slug]` carries it out: ticks steps as their checks pass, logs deviations, and moves the status `draft` → `ready` → `in-progress` → `done` or `blocked`. During `/implement` the plan's scope wins; changes to scope, public API or a recorded decision need the user's OK first.

### Feature work and releases are separate

- **Feature work ends** when the change is handed over (on the user's machine), or merged with its Studio follow-up done or planned (in a Claude Project). It never starts skill `engine-release`; at most, say in one line that a release is needed before users get the feature.
- **Release work starts only when the user asks for it**, with skill `engine-release`. Merging the release PR is the user's step. Never push a tag, and never edit `CHANGELOG.md`, `.release-please-manifest.json` or the release PR by hand.

PR titles are Conventional Commits (`feat(editor): ...`, `fix: ...`), because the squash commit feeds release-please; CI checks them ([releases.md](doc/design/releases.md)).

## Commands

```bash
make all                 # generate, fmt, build, test, vet, then the display tests (test-ebiten); headless: xvfb-run -a make all
make wasm-build          # js/wasm cross-build, plus the editor test game with -tags editor
make wasm-test           # non-Ebiten js/wasm tests under Node
make editor-smoke        # the browser editor files of a release load in headless Chromium
go test ./runtime/god/... ./tools/internal/gen/... ./internal/deps/
go run ./tools/wpix script fmt path/to/script.gs
make bench name=<label>  # god benchmarks -> bench/<label>.txt; make benchcmp new=<label>
```

While iterating, run only the tests of the packages you changed, with long output in a file.

### Final checks

This table is the only place that says which checks a change needs. Run them once, on the final state, before you hand over or open the PR. When several rows match, run all of them.

| The change touches | Required | In CI |
| --- | --- | --- |
| Only Markdown | `go test ./internal/deps/ ./doc/...` | yes |
| Anything else (Go, `.gs`, JSON, templates, `go.mod`) | `make all`, `make wasm-build`, `make wasm-test` | all but `wasm-build` |
| `editor/`, `game/`, `web/`, `tools/wpix-editor`, `tools/wpix-runtime`, `tools/release`, `support/release` or `go.mod` | also `make editor-smoke` | no |
| Something a player or an editor user sees | also a look in a running game with skill `mcp`, with screenshots for the user | no |
| A hot path | also its `AllocsPerRun` test, and `make bench` for a performance claim | tests only |
| The editor or tool protocol, or anything Studio shows | also Studio's `make e2e` against this checkout | no |

A target that prints `skipped` (Node or Playwright is missing) did not pass. A check that could not run is named in the hand-over or the PR. Afterwards `git status --short` shows only files you mean to change: `make all` regenerates files, and they belong to the change.

## Hard rules

- **No build outputs in git** (binaries, `*.test`, `.wasm`, generated files over 1 MB). Build with `-o build/<name>` or `go build ./...`; never `go build` bare inside a main package. Before every commit run `git status --short` and `git diff --cached --stat`, and stage files by name.
- **Never hand-edit generated files** (`zz__gen.go`, `godspecs/*.god.json`, `zz__gen.god.json`, or `doc/guide/engine/goscript-api.md`): change the source or generator and regenerate. For the goscript API page, run `go generate ./goscript`.
- **Format goscript source**: after writing or editing any `.gs` file, run `go run ./tools/wpix script fmt <changed .gs files>` before testing or finishing. The command formats files in place; it also accepts directories.
- **No demo assets in tests or docs.** Tests use `testdata/assets` (drawn in code, size-guarded) and `testdata/gametypes`; docs use neutral sample names (`TestDocsDoNotNameExamples`).
- **One module.** `./...` covers everything. `godspecs/` holds the engine's own GOD files; other GOD output goes to `build/god`.
- **Import rules, enforced by `go test ./internal/deps/`:**
  - `god` imports only the ECS and the stdlib; `golang.org/x/tools` only in `tools/internal/gen`.
  - Ebiten only in `render`, `sound`, `input/ebiteninput`, `game`, `editor`, `tools/wpix-editor` and tests of `tools/internal/anim`; debugui only in `editor/toolshell/debugpanel` and `tools/wpix-editor/internal/native`.
  - stdlib only: `input` (panics start `input: `), `formats/animfile`, `formats/tiled`; `runtime/asset/library` adds only the asset module and `formats/fileformat`.
  - `gfx` imports neither Ebiten nor `render`; `render` never imports `ecs`.
  - Cobra only under `tools/` and never in the js/wasm build of `wpix-editor`; shared CLI helpers in `tools/internal/cli`.
  - Pixel-reading tests need a display and use the `ebitentest` build tag.
- **Generated Game Object code uses exported ECS API only**: it must compile from other modules (`extmod`).
- **Panics for programmer errors, errors for bad input.** `runtime/god` panics start with `god: `.
- **Hot paths are 0 allocs/op** (generated views, extract systems, `Renderer.Draw`, asset `Store.Get`), enforced with `testing.AllocsPerRun` tests.

## Code quality and conventions

- Readability first: clear names, small functions, plain control flow. An optimization that hurts readability needs a benchmark (`make bench`, `make benchcmp`).
- Model the domain: each concept gets its own type, and its own file or package where it fits; no god object. New unexported packages go under the area's `internal/`.
- Every exported identifier has a doc comment with its contract (preconditions, ownership, pointer validity, cost) and its panics. Comments explain why. Explain performance tricks inline so nobody "simplifies" them away.
- Collect all validation errors (`errors.Join`, generator diags with `file:line:col`).
- File names are kebab-case (`component-registry_test.go`). Tests use the standard `testing` package, table-driven with `t.Run`, and `mustPanic(t, want, f)` (see [runtime/god/component-registry_test.go](runtime/god/component-registry_test.go)).
- **Editor edits:** an edit that starts in the viewport is a protocol message from the game, and one that starts in a panel, menu or tool is a direct text edit by the host. Either way, the text change is a standard-library-only engine function that hosts call (`support/worldedit`, `editor/bridge/hostedit`). Use skill `editor-edits` before adding an edit or a protocol message.
- Modern Go: `iter.Seq2`, range-over-func, `for i := range n`, `reflect.TypeFor[T]()`, `slices`, `maps`. Generated code stays thin and calls tested hand-written helpers.

## Skills

Skills are in `.claude/skills/<name>/SKILL.md`, and `.agents/skills/<name>` links to each for Codex: add the link with a new skill (`ln -s ../../.claude/skills/<name> .agents/skills/<name>`). Skill names of this repository don't repeat a name in Studio, because both are often open together.

| Skill | Use when |
| --- | --- |
| `engine-feature` | Taking a feature or a cross-package fix from the request to its hand-over or merge |
| `engine-release` | The user asks to prepare, check or finish an engine release |
| `plan`, `implement` | The user runs `/plan` or `/implement`, or `engine-feature` reaches that step |
| `engine-status` | Checking what is built, partial or not started, or what to do next |
| `game-object-gen` | `wpix gen`, its template or tests, `testdata/gametypes`, `extmod`, GOD JSON, `runtime/god` |
| `doc-writer` | Any documentation change (runs on Haiku) |
| `mcp` | Seeing a change in a running game or tool, with screenshots; changing the MCP server |
| `editor-edits` | Adding an editor edit or a protocol message: protocol or text edit, and where the text change lives |
