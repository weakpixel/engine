---
name: engine-feature
description: Use to take a Weakpixel engine feature, or a fix that spans several packages or repositories, from the request to its hand-over or merge - scope, plan, branch, every layer the feature reaches, checks, PR, the Studio follow-up. Not for a small local fix, and not for a release.
---

# A feature from request to merge

The order of work and the points that are easy to miss.
The rules are in [CLAUDE.md](../../../CLAUDE.md), and each step names the skill or page that owns its details.
`CLAUDE.md` also says who commits, pushes and opens the PR (it differs between the user's machine and a Claude Project), when a plan is needed, where plans live, and which final checks a change needs. This skill does not repeat that.
Read a skill named here from its `SKILL.md` when you can't invoke it.

## 1. Scope

1. Find out what exists: skill `engine-status`, then the code. Don't trust a status table or a plan alone.
2. Name the repositories the feature touches, and their order. The lower one merges first:
   `ecs`, `asset`, `voice` → `engine` → `studio`.
3. Decide how a user gets the feature: Go API, goscript, `game.json`, an asset file, the editor, a `wpix` command. A feature that only one of them can reach is often unfinished. Go through the table in step 3 now, and write down what is left out on purpose.
4. Decide whether it breaks something: an exported identifier, a file format, a script name, a protocol message. That sets the PR title (`!`) and the version, so it belongs in the plan.

## 2. Plan and branch

1. Follow skill `plan`: one plan per repository, linked under **Related plans**. The user approves the plan before code is written.
2. Name the branch `feature/<topic>`, `fix/<topic>` or `chore/<topic>`. A feature with several milestones gets one feature branch and one PR per milestone.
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
3. Run the [final checks](../../../CLAUDE.md#final-checks) once at the end.
4. After a rename or a move, also `git grep` the old name in strings, URLs, workflows, `tools/release`, templates, docs and skills. The compiler does not see those: a package move once rewrote the download address of the releases.
5. For a feature that Studio shows, run Studio's tests against this checkout before the engine PR merges (untracked `go.work`, `make e2e` in Studio). A gap in the protocol is cheap to fix now and needs another release later.

## 5. Hand over or open the PR

On the user's machine, steps 1 to 3 end in a title and a description that you give to the user, who pushes and opens the PR. In a Claude Project you do all of it.

1. Read the whole diff once as a reviewer: scope, leftovers, names, doc comments, docs that no longer fit.
2. The title is a Conventional Commit and becomes a changelog line, so write it for users of the engine: `feat(editor): select, copy and move tiles`. Check it:

   ```bash
   go run ./tools/release/check title "feat(editor): select, copy and move tiles"
   ```

   Only `feat`, `fix` and `perf` appear in the changelog. Mark a breaking change with `!`, whatever its type.
3. The squash commit takes the PR's title and description, and release-please reads both. So the description says what changed, what breaks and how to migrate, and what was checked and what was not. Follow the attribution rules of `CLAUDE.md`.
4. CI must be green. Fix the cause of a failure and never skip a test. If `main` fails the same way, say so and fix it in a PR of its own.
5. The user merges. A push to `main` skips the title check and the tests, so never do that.

## 6. After the merge

On the user's machine this starts when the user says that the PR is merged. Until then, list these steps in the hand-over.

1. Bump the hosts. Studio's side of the feature follows in its own PR, pinned to the merge commit on `main`, never to a commit of the PR branch (Studio's skills `studio-feature` and `studio-engine-bump`).
2. Finish the plan: log the PRs and deviations, set `done`, move lasting decisions to the design page, and archive the plan where the project keeps finished ones.
3. Tell the user what a machine could not check (macOS, Windows, real audio, gamepads), what is left as a follow-up, and that users get the feature with the next release. Don't start release work.

## Done means

- Every row of the table is built or left out on purpose, with tests and docs.
- The final checks that `CLAUDE.md` requires passed on the final state, or the hand-over names those that could not run.
- On the user's machine: the user has the changes, the PR title and description, and the list of what follows after the merge.
- In a Claude Project: the PR is merged with green CI, and the hosts that show the feature have it, or a plan or follow-up says when.
