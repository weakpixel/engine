# Agent instructions

Before working in this repository, read `CLAUDE.md` in full and follow it as the project-specific source of truth.

When a task matches one of the skills under `.claude/skills/`, read that skill's `SKILL.md` in full before taking action and follow its workflow. In particular, use the project's planning and implementation workflow for non-trivial changes, and use the domain skill for the affected area.

Treat the documentation in `doc/` as the engine specification, preserve the repository's generation and testing rules, and do not silently override project instructions. If instructions conflict, ask the user before proceeding.
