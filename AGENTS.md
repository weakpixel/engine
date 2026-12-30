# Agent instructions

The instructions for this repository are written for Claude Code and hold for every agent. This page says how to use them from Codex. Nothing is repeated here, so read the sources.

## Start of every task

1. Read [CLAUDE.md](CLAUDE.md) in full. It is the source of truth: layout, workflow, commands, hard rules and conventions.
2. Pick the skill for the task from its **Skills** table, and read that `SKILL.md` in full before you act. For a feature or a larger fix that is `engine-feature`; it leads through scope, plan, build, checks, PR and follow-up, and names the other skills on the way.
3. Read the page of `doc/` that specifies the area. The docs are the spec. Find the page in [doc/README.md](doc/README.md) or [doc/design/README.md](doc/design/README.md), and read only the ones you need.

## Skills in Codex

Codex finds the skills through `.agents/skills`, whose entries link to `.claude/skills`: name one with `$`, such as `$engine-feature`, or let the description match. Where links are not checked out (some Windows setups), open `.claude/skills/<name>/SKILL.md` directly. Edit only the files under `.claude/skills`.

Some parts are Claude Code's own. Read them like this:

| In a skill or in CLAUDE.md | In Codex |
| --- | --- |
| `/plan <request>`, `/implement <slug>` | `$plan`, `$implement`, or read the skill and follow it |
| `$ARGUMENTS`, "Selected plan" | What the user asked for in the message |
| `model:`, `argument-hint:`, `disable-model-invocation:` at the top | Ignore. `disable-model-invocation: true` means: run it when the user asks for it, or when another skill sends you there |
| A tool by name (Write, AskUserQuestion, EnterPlanMode) | Your own way to edit a file or ask the user |
| `/mcp`, `.mcp.json` | Codex does not read `.mcp.json`. After `make mcp-sandbox`, add the server once: `codex mcp add weakpixel -- go run ./tools/wpix mcp --project build/mcp-sandbox`, and start Codex in this folder |

## Working rules that are easy to miss

- **Plan first, then wait.** `CLAUDE.md` says when a plan is needed and where it lives; it is never committed. Get the user's OK before code changes, then tick steps and log deviations as you go, so another agent can continue from the file.
- **Continue, don't restart.** Before you begin, run `git status`, and look at the branch, its open PR and the plan, because another agent may have started. Never discard changes you did not make.
- **The user pushes, merges and releases.** Codex usually runs on the user's machine: leave the changes uncommitted unless asked, and hand over a PR title and description. `CLAUDE.md` has the table, also for sessions that are told to open the PR themselves. Never start release work without a request.
- **Sandbox limits are not results.** If network, display or permissions stop a check, ask for access, or say in the hand-over which check did not run. Without a display, use `xvfb-run -a make all`.
- **Another repository first.** For ECS, asset or voice changes, and for the Studio side, read that repository's `CLAUDE.md` before changing it. A sibling checkout is usually at `../<name>`.

If instructions conflict, the user's message wins, then `CLAUDE.md`, then a skill. Ask when that does not settle it, and never skip a rule silently.
