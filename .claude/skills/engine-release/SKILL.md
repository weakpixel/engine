---
name: engine-release
description: Use to prepare, check or finish a release of the Weakpixel engine when the user asks for one - is main ready, is the version and changelog of the release PR right, did the tag and assets come out, which hosts must follow. Also when a release run failed.
---

# Preparing an engine release

[doc/design/releases.md](../../../doc/design/releases.md) is the spec: how release-please, the tag, the draft and the assets work.
This skill is the checklist around it. It starts only when the user asks for a release, never as the last step of a feature.

**You prepare and check. The maintainer merges the release PR, and that merge is the release.**
Never merge it, push a tag, edit a release or start `release.yml` without their word.
Never edit `CHANGELOG.md`, `.release-please-manifest.json` or the release PR's title and description by hand: release-please reads them.

## 1. Is main ready

```bash
git fetch origin main --tags
last=$(git tag --sort=-v:refname | head -1)
git log --oneline "$last"..origin/main
```

- CI is green on the last commit of `main`. The release PR's own checks may wait for approval, so they don't replace this.
- Nothing half-finished is in the range: a feature whose follow-up fix, docs or second PR is still open.
- The previous release is complete: its tag exists and its GitHub release is published, not a draft.
- `git status` is clean after `go generate ./...`, and `go.mod` pins merged versions of the ECS, asset and voice modules, with no `replace`.

## 2. Is the release PR right

- It lists every user-visible change in the range. A commit without a Conventional Commit title, such as a direct push, is missing from it.
- Every breaking change is marked, and the version fits: a breaking change bumps the minor (`v0.N+1.0`), everything else the patch. Compare exported API, file formats, script names and `hostlink.Version` with the last tag, not only the titles.
- The lines make sense to a user. Correct a merged title with the commit override in [releases.md](../../../doc/design/releases.md#releasing).
- Breaking changes have a migration note in the PR or the guide.

## 3. Do the assets work

The workflow builds the assets only after the merge, so a build problem appears when the tag already exists. Check first when the range touches `tools/release`, `support/release`, the runtime programs, the editor files, `web/`, a package path or a dependency:

```bash
tools/release/build.sh v0.N.M build/release   # every asset and checksums.txt: several minutes; name parts (wpix, web, editor) to build only those
make editor-smoke                             # the editor files load in a browser
```

Then try a script game with the built `wpix` when `wpix new`, `wpix run` or the download changed: `support/release` tests use a local server, so nothing else checks the real addresses.

## 4. Hand over

Tell the user in a few lines: the version, what is in it, what breaks, what you checked and what is untested, and the link to the release PR. Then wait.

## 5. After the merge

1. Watch the `release-please` run. The tag and the published release must both exist before the next release PR is merged. A merged release PR that still has the label `autorelease: pending` was not tagged.
2. The release is published, is the latest, and has every asset [releases.md](../../../doc/design/releases.md) lists, with `checksums.txt`.
3. If the build failed, the release stays a draft and nobody downloads from it. For a runner failure, re-run the failed jobs. For a real error, fix it on `main` and release the next patch version. Never move a tag.
4. Move the hosts to the tag, each with a PR of its own: Studio with its skill `studio-engine-bump`, which also sets the release that new script games get. Until then its users don't get the release.
