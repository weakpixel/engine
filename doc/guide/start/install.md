# Install

You need one command, `wpix`.
Go is only needed for a [Go game](overview.md#two-ways-to-make-a-game).

## The wpix command

1. Open the [latest release](https://github.com/weakpixel/engine/support/releases/latest) and download the file for your computer:

   | System | File |
   | --- | --- |
   | Windows | `wpix_windows_amd64.exe`, on Arm `wpix_windows_arm64.exe` |
   | macOS | `wpix_darwin_arm64` (Apple silicon), `wpix_darwin_amd64` (Intel) |
   | Linux | `wpix_linux_amd64`, `wpix_linux_arm64` |

2. Rename it to `wpix` (`wpix.exe` on Windows) and put it in a folder that is on your `PATH`.
   On macOS and Linux, make it executable:

   ```sh
   chmod +x wpix
   sudo mv wpix /usr/local/bin/
   ```

3. Check it:

   ```sh
   wpix version
   ```

The files are not signed, so macOS and Windows ask before they run one for the first time: see [installing wpix](../tools.md#installing-wpix-without-go).

With Go installed you can build it instead: `go install github.com/weakpixel/engine/tools/wpix@latest`.

## Check that games run

```sh
wpix new mygame
cd mygame
wpix run
```

`wpix run` downloads the runtime of the engine version that the project pins, about once per version, and keeps it for later runs without a network.
A window opens with a character you can walk with WASD.

No window? See [troubleshooting](troubleshooting.md).

## For a Go game

Install [Go 1.27](https://go.dev/dl/) or later, then:

```sh
wpix new --go mygame
cd mygame
make run
```

`make` is only a shortcut; without it, run the commands of the project's `Makefile` yourself (`go run .`).
[Getting started with a Go game](../engine/getting-started.md) explains the project.

## Editors

- **Text.** Any editor works.
  Open `.gs` files as Go: scripts have Go syntax.
  `wpix schema` writes [JSON schemas](../tools.md#schema), so an editor completes and checks worlds, prefabs and settings while you type.
- **Levels.** [Weakpixel Studio](editing.md) edits worlds and prefabs in a live view of your game.
- **Pictures and animations.** Draw in any program that writes PNG; [Aseprite](../engine/animation.md#export-from-aseprite) exports carry the animation too.
  [Tiled](https://www.mapeditor.org) edits [tilesets](../engine/tiled.md), but not levels.

## Update the engine

The project pins the engine version, so a new release never changes a game by itself.

- Script game: change `"engine": "v0.2.0"` in [`.weakpixel.json`](../project-file.md) to the new version.
- Go game: `go get github.com/weakpixel/engine@latest`, then `go mod tidy` and `go generate ./...`.

Read the [release notes](https://github.com/weakpixel/engine/support/releases) first: while the version is 0, a new minor version can change formats and names.

## Next

[Your first game](first-game.md).
