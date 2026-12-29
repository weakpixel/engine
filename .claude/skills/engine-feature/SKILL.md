---
name: engine-feature
description: Use to take a Weakpixel engine feature, or a fix that spans several packages or repositories, from the request to merged and ready for release - scope, plan, branch, every layer the feature reaches, checks, PR, the Studio follow-up. Not for a small local fix.
---

# A feature from request to release

The order of work and the points that are easy to miss.
The rules are in [CLAUDE.md](../../../CLAUDE.md), and each step names the skill or page that owns its details.
Read a skill named here from its `SKILL.md` when you can't invoke it.

## 1. Scope

1. Find out what exists: skill `engine-status`, then the code. Don't trust a status table or a plan alone.
2. Name the repositories the feature touches, and their order. The lower one merges first:
   `ecs`, `asset`, `voice` → `engine` → `studio`.
3. Decide how a user gets the feature: Go API, goscript, `game.json`, an asset file, the editor, a `wpix` command. A feature that only one of them can reach is often unfinished. Go through the table in step 3 now, and write down what is left out on purpose.
4. Decide whether it breaks something: an exported identifier, a file format, a script name, a protocol message. That sets the PR title (`!`) and the version, so it belongs in the plan.

## 2. Plan and branch

1. Follow skill `plan`: one plan per repository, linked under **Related plans**. The user approves the plan before code is written. A small, obvious request needs no plan.
2. Branch from the latest `origin/main`: `feature/<topic>`, `fix/<topic>` or `chore/<topic>`. A feature with several milestones gets one feature branch and one PR per milestone.
3. A plan that builds on an unmerged one branches from that branch. Its PR opens after the first one merges, rebased onto `main`.

## 3. Build every layer it reaches

Follow skill `implement`. For each row, build it, or note in the plan why it does not apply.

| Layer | Where | Don't forget |
| --- | --- | --- |
| Runtime | `game`, `gfx`, `render`, `input`, `runtime/...` | Import rules (`internal/deps`), 0 allocs in hot paths, web builds |
| File format | `formats/...`, validation, `wpix schema` (`tools/internal/schema`), the checks behind `wpix` and MCP (`tools/internal/layercheck`, `tilecheck`) | Old files still load, or the change is breaking. An unknown value is an error with a place, not a panic |
| Component | `+game:*` markers, `go generate ./...`, GOD files, editor features and presets | Skill `game-object-gen`; the default a new object gets |
| Script game | `runtime/script` (`api`, bindings, signatures), `game/scriptgame`, `support/gameconfig` | A Go game and a script game can both use it; `goscript-api.md` is regenerated |
| Editor | `editor`, `editor/bridge`, the tools | Skill `editor-edits`; a capability for what a host must know about; live preview, Play and Stop, one Undo step |
| Agents | `tools/internal/mcpserver` | Skill `mcp`; the tool count test and the starter's skill |
| New projects | `tools/internal/newgame` | Only when every new game should have it; update the golden files |
| Docs | The guide page, `doc/guide/start/features.md`, the design page and its status row | Skill `doc-writer`; panic tables, options, defaults |

## 4. Check

1. While you iterate, run the tests of the packages you changed. A fix has a test that fails without it.
2. Look at anything visible in a running game with skill `mcp`, and show the user the screenshots that matter. Try the feature as a user would: from an empty project, with a wrong value, after hot reload, after Play and Stop.
3. Run once at the end:

   ```bash
   xvfb-run -a make all   # plain `make all` with a display
   make wasm-build        # when web, editor or tool code can be affected
   make wasm-test         # CI runs it on every PR
   make editor-smoke      # when the editor files of a release are affected
   git status --short     # generated files are committed, nothing else is left
   ```

4. After a rename or a move, also `git grep` the old name in strings, URLs, workflows, `tools/release`, templates, docs and skills. The compiler does not see those: a package move once rewrote the download address of the releases.
5. For a feature that Studio shows, run Studio's tests against this branch before the engine PR merges (untracked `go.work`, `make e2e` in Studio). A gap in the protocol is cheap to fix now and needs another release later.

## 5. Pull request

1. Read the whole diff once as a reviewer: scope, leftovers, names, doc comments, docs that no longer fit.
2. The title is a Conventional Commit and becomes a changelog line, so write it for users of the engine: `feat(editor): select, copy and move tiles`. Check it:

   ```bash
   go run ./tools/release/check title "feat(editor): select, copy and move tiles"
   ```

   Only `feat`, `fix` and `perf` appear in the changelog. Mark a breaking change with `!`, whatever its type.
3. The squash commit takes the PR's title and description, and release-please reads both. So the description says what changed, what breaks and how to migrate, and what was checked and what was not. Follow the attribution rules of `CLAUDE.md`.
4. CI must be green. Fix the cause of a failure and never skip a test. If `main` fails the same way, say so and fix it in a PR of its own.
5. The maintainer merges. Never push to `main`: such a commit skips the title check and the tests.

## 6. After the merge

1. Bump the hosts. Studio's side of the feature follows in its own PR, pinned to the merge commit on `main`, never to a commit of the PR branch (Studio's skills `studio-feature` and `studio-engine-bump`).
2. Check that release-please updated the release PR and that the feature is in it with the right version. The release itself is skill `engine-release`, and only when the user asks for it.
3. Finish the plan: log the PRs and deviations, set `done`, move lasting decisions to the design page, and archive the plan where the project keeps finished ones.
4. Tell the user what a machine could not check (macOS, Windows, real audio, gamepads), and what is left as a follow-up.

## Done means

- Every row of the table is built or left out on purpose, with tests and docs.
- `make all` and the needed WASM targets passed on the last commit, and CI is green.
- The hosts that show the feature have it, or a plan or follow-up says when.
- The release PR lists it. If it needs a new release to reach users, the user knows that.
