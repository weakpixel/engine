# Ship a game

- [A script game](#a-script-game)
- [A Go game](#a-go-game)
- [On the web](#on-the-web)
- [Before you ship](#before-you-ship)

## A script game

```sh
wpix export --target windows_amd64
```

The folder `build/export/windows_amd64/` then holds the game: the program, named after your project folder, `game.gs`, `game.json` and the packed `assets/`.
Zip the folder and give it to people; they need nothing else.
You can export for every platform from any computer:

| Target | For |
| --- | --- |
| `windows_amd64`, `windows_arm64` | Windows |
| `darwin_arm64`, `darwin_amd64` | macOS on Apple silicon, on Intel |
| `linux_amd64`, `linux_arm64` | Linux |
| `web` | A web site |

Keep the files together: the program looks for the others in its own folder.
The scripts are in the export as readable text.
All flags are in [`wpix export`](../tools.md#export).

## A Go game

`go build` puts everything into one program, with the assets embedded:

```sh
go build -o build/mygame .
```

For another platform set `GOOS` and `GOARCH`, for example `GOOS=windows GOARCH=amd64 go build -o build/mygame.exe .`
On Windows add `-ldflags "-H=windowsgui"` to hide the console window.
Building for macOS or Linux from another system may need a C compiler for that platform; see [Ebiten's instructions](https://ebitengine.org/en/documents/install.html).

There is no command that makes an installer, an app bundle or an icon.

## On the web

| Game | Command | Result |
| --- | --- | --- |
| Script game | `wpix export --target web` | `build/export/web/` |
| Go game | `make web` | `build/web/`, assets inside the program |
| Go game, many assets | `make web-packed` | `build/web-packed/`, assets downloaded as needed |

Upload the folder to any static web host.
Opening `index.html` from disk does not work, because browsers load the program only over HTTP.
To try an export on your computer, serve the folder, for example with `python3 -m http.server -d build/export/web`.

Sound starts with the first click, and some keys belong to the browser: see [differences in a browser](../engine/web.md#what-is-different-in-a-browser).

## Before you ship

1. Run `wpix assets check` (`make check` in a Go game). An export stops when it finds errors.
2. Play the exported build, not only `wpix run`: it reads packed files and reloads nothing.
3. Check file names on Linux or with `assets check`: a key must match the file's capital letters, also when Windows and macOS do not care.
4. Try a gamepad and another window size.
5. The programs are not signed. Windows and macOS warn about programs from the internet until you sign yours.
6. Include the license texts of what you ship: the engine's [LICENSE](../../../LICENSE) and [third-party notices](../../../THIRD_PARTY_NOTICES.md), and those of your artwork and sound.
