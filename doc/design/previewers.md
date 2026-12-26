# Previewers

How the `view` tool of `wpix-editor` previews every file kind that is not edited (`editor/viewer`, `editor/voiceview`).
The shell it runs on is in [tool-shell.md](tool-shell.md); the editing tools are in [editor-tools.md](editor-tools.md).

- **`view` is the preview of every kind that is not edited**, with a previewer per kind (`viewer`: texture, atlas, font, Tiled map, tileset and shader; an Aseprite export goes to `animedit`, a voice or a dialogue to `voiceview`, and an audio file is `audioView` in `viewer`), chosen from `filekind` when a file opens (`filekind.OfFile` reads a plain `.json` or `.xml` that no suffix matches, so an imported Tiled map or Aseprite export previews like its suffixed twin; the viewer and Studio each read the file, so the editor protocol is unchanged).
  An edited kind is refused: it opens in its editor.
  An editor never routes; it runs on its own shell with its document.
  The atlas previewer lists frames from `render.Atlas.Order` (file order), the font previewer reads the face from the engine's font store.
  Overlay text in window pixels is rendered once to small images (Go Regular, so no font file is needed), since `text.Draw` cannot target a `FinalScreen`.
  An Aseprite export plays in the anim tool read-only (`animedit.NewPreview`, which loads the clip set in the viewer's scope) by treating the export as an empty definition of itself: edits fail with `ErrReadOnly`, so there is one code path for playback.
  The host's `open` message switches the viewer to another file in place: the previewer's entities are deleted, the viewer's asset scope is released (the old file's assets unload unless the new file holds them too) and the new file is framed, while the grid and background stay.
  The shader previewer (`.kage`) builds on the texture previewer: the sprite gets the shader and a `Params` value per `+shader:param` marker (a number or slider, toggle, angle in degrees or color widget; four plain numbers without markers), "Enabled" compares with the plain texture, and the texture is the built-in sample (served from the overlay) or any project image.
  A compile error or a marker problem is shown in the panel and sent as an `error` naming the file (and the marker line).
  `Time` is the engine's simulation time, which keeps running under the shell's pause; the values are not saved.
- **The Tiled previewers load with the engine's loaders and draw objects as overlays.**
  A map (`*.tmj`, `*.tmx`) is converted in memory to a world with one room (`tiledimport.Convert`), loaded with `LoadMapSync` in the viewer's scope and spawned with `tilemap.Spawn`, so tile and image layers are the same `TileLayer` entities the game draws (tints, opacity, shaders and parallax as in the game).
  Objects are not entities in the engine, so they are window-space outlines (`viewer/shapes.go`: rect, ellipse as 24 segments, polygon, polyline, a cross for a point, the box of a tile object or text; hit test by box, point-in-polygon, or 5 device-independent pixels for lines and points, where a point's cross has 4 px arms), named with the same label cache and size rules as atlas frames.
  Overlay labels are 13 px Go Regular on a dark plate, in device-independent pixels: the final screen is in device pixels, so the label cache renders at 13 times the display scale factor (re-rendering when it changes), and the 24 px minimum width a frame or object needs for an unforced label scales the same way.
  Each layer's checkbox is Tiled's own `visible` (from the converter's layer list, since the world has it composed with the groups); a group's checkbox hides its children, and the toggles are kept by layer path across a hot reload.
  A tileset (`*.tsj`, `*.tsx`) is one sprite entity per tile: at its place in a single image, else on a square-ish grid for a collection; animated tiles take `Tile.FrameAt` of a clock the previewer advances by 1/60 s per tick (the "Animate" checkbox pauses them at frame 0).
  What the conversion leaves out is listed in the panel as problems, so a preview never silently differs from Tiled.
  A hot reload (the asset version of the map or tileset changed) deletes and spawns the entities again and keeps the camera.
  Tiled files are never written (Tiled is the editor).
- **A tileset preview shows how the image is cut.**
  Around the tiles of a single image it draws what no tile uses (margin, spacing, left-over pixels), darkened, as bands of the texture in the overlay, and lines around the cells ("Tile borders").
  The lines are one rectangle per grid line, not four per tile, so a large tileset stays cheap; cells under 5 window pixels get none.
- **A tileset preview shows the host's unsaved text** (`toolshell.TextPreviewer`: `ready.document` is true, and the host sends `document` as for a document tool).
  The tool never edits the text, so it is not a `DocumentTool`, and it still switches files in place.
  Each text is served from the shell's `OverlayFS` under a key of its own beside the file (so the image path holds) and loaded with the engine's loaders in a scope of its own; the tileset before it is released once the new one is there, and stays when the new one fails.
  Reloading one key instead would report every sprite that a smaller grid no longer publishes as an error, because games may hold them.
  A tileset without a file waits for its text, so a host can show one before it is saved.
- **Voices and dialogues preview with sound** (`editor/voiceview`, routed by `viewer`).
  A page or window starts with sound when its first file's kind has sound (`filekind.Info.Sound` turns off `game.Config.NoAudio`, natively and in the js/wasm build), because `NoAudio` is fixed when the engine starts and package speech must be installed before the schedule is built.
  The viewer's `Init` then creates the voice previewer, whose `Init` calls `speech.Install`, and keeps it across files; a viewer that started without sound refuses a voice or a dialogue, so the host reloads the page for it.
  Since the shell pauses the game, `Sync` calls `Speech.Step` with one tick.
  A `*.voice.json` speaks the panel's line (text field, speed, Say, Skip, Stop) on an entity with a `SpeechVoice` and a `gfx.Label` but no `Transform`, so the renderer does not draw the label; the tool draws the shown text itself in `Draw`, wrapped once over the whole line so lines do not move while it types (Go Regular at 16 device-independent pixels), and under it a piano roll of the line from `Speech.LineNotes` (time left to right, pitch bottom to top over at least an octave, a color per instrument) with a playhead from `Speech.LinePosition`.
  A `*.dialogue.json` plays in a `DialogueBox` entity with a name label (Next, Restart, Stop; Next after the end plays again), its status line names the line (from `LineStarted`) and the speaker.
  A reloaded voice says the line again; a reloaded dialogue restarts.
  In a webview the sound starts after the first click inside the canvas (a click on the panel does not unlock the page's audio, the voice library's finding); the panel says so.
  Nothing is written: voices and dialogues are edited in the library's Voice Editor.
  It is a `Closer`, so the viewer can switch files.
- **Audio files preview with sound** (`editor/viewer/audioview.go`, kind `filekind.Audio`: `.wav`, `.ogg`, `.mp3` in any case).
  Like voices, the page or window starts with sound because the kind has `Sound`; the viewer installs nothing for it.
  The file loads as `sound.Music` (compressed, decoded while it plays) and plays through its own Ebiten `audio.Player` on the engine's context, not through the `AudioSystem`, which has no pause or seek.
  The player is the small `clip` interface (`audioclip.go`) so tests play on a fake; without an audio context (a tool that started with `NoAudio`) the clip is a `silentClip` that keeps time from the wall clock and makes no sound, so the controls behave the same.
  Before the context is ready the position also comes from a wall clock: in a browser, Ebiten marks the context ready only after a mouse, key or touch event inside the page and reports 0 as the position of a playing player until then, although the page plays (Studio allows autoplay, and its Play button is outside the page).
  **It never starts by itself.** `Open` and a hot reload (the `MusicStore` version changed) make a new paused clip at 0, and only `playback.play` (the toolbar, or Enter in the view) starts it.
  The controls are the ones Studio already draws for `preview.playback` and `preview.scrubbing` (Play or Pause in the toolbar, the position slider as the timeline), plus Loop and Volume.
  At the end a clip without Loop rewinds to 0 and stops; with Loop it seeks to 0 and plays on, which may leave a short gap.
  The view draws the waveform (`waveform.go`): 2048 min/max buckets of the mono mix, filled by `Sync` from a second decoder at the file's own rate (`Music.OpenAtFileRate`: resampling is most of the decoding cost, about 13 times the rest for Ogg in wasm) for at most 3 ms of wall time per tick, so a long track fills in from the left without stalling a frame; the played part is brighter and a line marks the position.
  The budget is wall time, not audio: in a browser the page's audio callback shares the thread with the game, decoding is several times slower than natively, and a tick that decoded 2 s of audio (about 380 ms in wasm) made playback stutter.
- **Overlay primitives.**
  `Shell.FillRect` draws axis-aligned rectangles; `Shell.StrokeLine` and `Shell.StrokePolyline` draw lines of any angle and width in window pixels (the shared 1×1 white pixel, scaled and rotated, with square ends and no anti-aliasing).
  `Shell.WindowRect` and `Shell.WindowPoint` map world positions to window pixels.
