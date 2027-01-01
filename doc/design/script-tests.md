# Tests written in goscript

Design of the tests of a script game: package [`scripttest`](../../game/scriptgame/scripttest/runner.go), and what the language and the script runtime do for it.

The guide is [script-tests.md](../guide/engine/script-tests.md).

A test is a function `TestXxx(t)` in a file `*_test.gs`.
In the folder of a script library it belongs to the library and sees its private names.
The files directly in `tests/`, a top folder of the assets, are one package, `package tests`, for tests of the whole game.

## Decisions

- **One kind of test.**
  A test of a function and a test that plays the game differ only in whether they call `t.Start`.
  Both have the engine, because nearly every library function reads components.
- **Tests of the game are assets.**
  Their worlds and prefabs are normal files in `tests/`, so the editor opens and edits them like the game's.
- **Players never get tests.**
  The asset library leaves out `tests/` and `*_test.gs` as if an `.assetignore` named them, before it reads one, so packs, exports, catalogs and web builds need no rule of their own.
  `library.WithTests` keeps them, for editors, for the runner, and for a direct run of a world in `tests/`.
  A game file that refers to one is reported like any reference to an ignored file.
- **Test files compile with the library they test, in the runs that test it only.**
  `script.Config.Tests` names the one package under test, as `go test` compiles one package with its tests.
  Tests of other packages are left out, so a broken test does not stop another package's.
- **A test file declares no components or resources.**
  They would be in the GOD files and in the editor's menus.
  A helper library in `tests/lib/` can declare them.
- **Every test gets a new game.**
  Resources, library variables, rooms and the random seed start fresh, so the order of tests does not matter.
  Component types stay registered for the process, as when a game restarts in the editor.
  `script.Runtime.Close` and `goscript.Type.Release` give back the host types of each game, which are in a table of the process with a limited size.
- **A part with a new game runs the test function again.**
  A function value belongs to the VM of its game, so `t.RunNew` cannot take the part to another one.
  Each game skips the parts that ran, runs the next and ends; the last game finds none left and gives the test its own result.
  The cost is the code before the parts, once per part, which makes it a setup.
  A part inside another part is refused, because skipping would need the whole path.
  An error that the test itself expects does not count inside a part: the last game, which decides, would not see it.
- **A test run has no textures, unless it takes pictures.**
  Ebiten uploads and frees images when it draws a frame.
  A test run draws none, so the pixels of every picture of every finished test would stay in memory.
  `game.Config.NoTextures` reads only the sizes, which also takes most of the time out of a start.
  `gametest` keeps textures, since a Go test may draw.
  With `--shots` the runtime runs the tests inside Ebiten's loop in a hidden window, one game every two frames, which keeps the memory flat (`tools/wpix-runtime/test-window.go` says why two).
- **`t.Shot` checks its name in every run.**
  Else a test that passes without pictures would fail with them for its name.
  The test is the same in both; only the files differ.
- **`t.Object` also finds travelers.**
  The room director takes a traveler out of its room's list, but the engine keeps the ids of what was taken (`Engine.TakenObjects`).
  The room's own object wins over one that came with the same id.
- **Time is ticks.**
  The game runs headless with the configuration of `gametest`: no sound, assets finish inside the update that starts them, a fixed seed, no wall clock.
  A game without a tick rate gets 60, because the rate that another game in the process chose would stay.
- **An error of the game fails the test.**
  Errors of scripts, assets, bindings, rooms and speech all reach the running test, and end it in the tick they came from.
  Several of them only went to the log before, where a test run would have passed.
  `t.ExpectError` allows an error, and fails when it does not come.
- **A failed check ends the test.**
  A script cannot recover, and going on with `nil` after a failed lookup gives errors that hide the first one.
  The host method returns an error that unwinds the script call, and the reason is kept in the Go value of the test, because a host error is only text once it went through the VM.
- **Tests name actions, not keys.**
  `input.Player.ControlsFor` finds the first binding of an action in the active mappings and returns the controls to move, so a test also covers the bindings file.
  The controls are resolved once, when the test calls: a menu that opens meanwhile sees the key that is still down, as with a person.
  Every player has a gamepad connected, for actions that are bound to a stick only.
- **`t.StartWorld` is a direct run, decided late.**
  `engine.DirectRun` must be true for it, but `main` ran before the test did.
  When `main` asked, the runner makes the game again with the room known and runs the test from its beginning; what the first attempt printed is dropped.

## Ticks inside a script call

`t.Step` updates the engine while the test function runs, on the same VM.
`Runtime.Outside` makes the running call step aside: systems in the ticks are outermost calls with their own context and budget ([`VM.Outside`](../../goscript/vm.go)).
Afterwards the test goes on with a new context and epoch, so a component reference from before the tick is the same "stale reference" error as one kept over ticks by a system.
A query loop around a tick would go on with cursors into storage that moved, so its next step is an error that says to collect the entities first.
Only a call that Go made outside the schedule can step aside; a system that tries gets an error, because a tick inside a tick would run the schedule inside itself.

## The type of `t`

The compiler checks calls on `t` without an annotation: `Env.HookPrefix` declares the parameter of every function named `TestXxx`.
The types of `t` and `t.Player(i)` are made per runtime, since `t.Object` returns that runtime's `Entity` type.

## The command

- **`wpix test` starts the pinned `wpix-runtime --test`.**
  The tests run on the engine the game ships with, and a CI machine downloads nothing else.
  `wpix` checks the pinned version first, because an older runtime answers an unknown flag with its usage text.
- **Finding no test is a failure.**
  A wrong folder or a misspelled `--run` would otherwise be a green CI job.
- **The JSON output has an end.**
  Package [`testreport`](../../support/testreport/testreport.go) is the contract: a reader that sees no `end` event reports a run that broke off.
  It uses the standard library only, so an editor host can import it.
- **A Go project is refused.**
  Its components are Go code that `wpix-runtime` does not have; `scripttest.Run` works from its own `go test`, with hooks for its host functions and systems.

## A script from outside

`wpix run --script` adds a script to one start of the game ([guide](../guide/engine/script-from-outside.md), [`auto.go`](../../runtime/script/auto.go)).

- **It is a file on disk, not an asset.**
  The game must not change for it, and it has to work on an export.
- **It runs as an audio runner.**
  Those run in every tick after the systems, also while a scene pauses the game or a room change holds it.
  A watcher that stops with the game would miss the pause menu.
- **Its names are its own.**
  `goscript.Env.Extend` copies the environment, so a script of the game that calls `auto.Shot` is a compile error in every start.
- **The engine ends the run, not the script.**
  `game.AutoRun` holds the game while a picture is drawn and until the last one is written, and it has the time limit.
  Variables carry the request, because a Go game has its own `main`.
- **Tests and this script share the controls** (`internal/controls`), so an action means the same in both.
