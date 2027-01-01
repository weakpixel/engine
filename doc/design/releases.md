# Releases

How a release of the Weakpixel engine is made: the release PR, the tag, the assets and their publication.
What a release is for (script games without Go, the browser editor files) is in [script-games.md](script-games.md); how users install from one is in the guide's [script games](../guide/engine/script-games.md).

## Decisions

- **release-please keeps one release PR open.**
  [`release-please.yml`](../../.github/workflows/release-please.yml) runs on every push to `main` and opens or updates the PR `chore(main): release 0.N.M` with the next version and its changelog.
  The configuration is [`release-please-config.json`](../../release-please-config.json), and [`.release-please-manifest.json`](../../.release-please-manifest.json) holds the current version.
  The default `GITHUB_TOKEN` is enough, so the repository needs no secret.
- **Merging the release PR is the maintainer's approval.**
  Nothing is tagged until that PR is merged, and only a maintainer can merge it.
  No other workflow creates tags, so a hand-pushed tag is not a release path.
- **Versions stay at major 0.**
  With `bump-minor-pre-major` and `bump-patch-for-minor-pre-major`, a `feat` or `fix` bumps the patch (`v0.0.2`) and a breaking change bumps the minor (`v0.1.0`).
  `go run ./tools/release/check version <tag>` fails for any other major version, and the release workflow runs it before it builds.
- **The changelog comes from PR titles.**
  PRs are squash-merged, so the commit on `main` is the PR title, which release-please parses as a Conventional Commit.
  The title is `<type>(<scope>)!: <summary>`: the scope (a package or area) and `!` (a breaking change) are optional, and the types are those of [`releasecheck.Types`](../../tools/internal/releasecheck/releasecheck.go).
  `feat`, `fix` and `perf` appear in the changelog under Features, Bug Fixes and Performance; the other types are hidden.
  The `pr-title` job of `ci.yml` checks the title with `go run ./tools/release/check title`.
  The changelog lists no commit authors, and the release PR has its own header and footer.
- **The tag is created at once, the release stays a draft until it is whole.**
  `draft` and `force-tag-creation` make release-please create the tag and a draft release right after the merge.
  The Go module proxy and release-please's next run see the tag at once, while downloads from the release start only after it is published.
- **[`release.yml`](../../.github/workflows/release.yml) builds, verifies and publishes.**
  `release-please.yml` calls it with the tag when a release was created, because a tag created with `GITHUB_TOKEN` starts no workflow of its own.
  It builds the assets at the tag, uploads them to the draft, writes `checksums.txt`, downloads everything again and checks it with `sha256sum -c`, and then publishes the release as the latest.
  A failed build leaves a draft that nobody downloads from.
  Re-running the failed jobs, or running `release.yml` by hand with the tag, finishes it.
- **The assets are plain files.**
  `wpix_<os>_<arch>[.exe]`, `wpix-runtime_<os>_<arch>[.exe]`, and the native editors `wpix-level-editor_<os>_<arch>[.exe]` (rooms and prefabs of a script game) and `wpix-editor_<os>_<arch>[.exe]` (single files) for linux, darwin and windows on amd64 and arm64, `wpix-runtime_web.zip` (`wpix-runtime.wasm`, `wasm_exec.js`, `index.html`), the editor files `wpix-editor_level.zip` and `wpix-editor_tools.zip` ([script-games.md](script-games.md)), and `checksums.txt` in the format of `sha256sum`.
  Every program is built without cgo, so one runner cross-compiles them all: on Linux, Ebiten loads the system's libraries (OpenGL, X11, ALSA) when the program runs.
  The native editors are not the `wpix-editor_level.zip` and `wpix-editor_tools.zip` of the studio, which hold the same editors as WebAssembly.
  `wpix mcp` downloads the native editors for a script game, in the version the game pins; for a Go game it builds them from the game's module.
  People can also use them without a Go toolchain.
- **`tools/release/build.sh <version> <outdir> [part...]` builds the assets.**
  The workflow calls it for every part but the checksums, and the last job writes `checksums.txt` from the uploaded assets.
  The same script builds a release on a developer machine, which is how a release is checked locally.
  It compiles the version into the programs (`release.Version`), so `wpix new` pins the release it came from.
  The web shell is `web/index.html` with its `wasm` meta tag pointed at `wpix-runtime.wasm`.
- **Other repositories follow by hand.**
  The workflow writes only to this repository.
  A host that pins the engine (its `go.mod`, or a default release for new script projects) moves to the new tag in a change of its own.

## Releasing

1. Merge changes on `main` with conventional PR titles; release-please updates the release PR.
2. Optionally build the assets with `tools/release/build.sh v0.N.M build/release` and check them.
3. Read the release PR's changelog, then merge it: this approves the tag.
4. Watch the `release` run: it builds, verifies and publishes; re-run failed jobs if a runner fails.
5. Move the hosts and games that pin the engine to the new tag.

To release a version other than the computed one, a commit on `main` carries a `Release-As: 0.N.M` footer.
To fix the changelog of a merged PR, edit its description with a `BEGIN_COMMIT_OVERRIDE` ... `END_COMMIT_OVERRIDE` block of conventional lines before the next release-please run.

## Not built yet

- Signing and notarization, installers, package managers and self-update of `wpix`.
- Automatic engine bumps in the hosts that pin it.
