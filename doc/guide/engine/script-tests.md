# Tests of a script game

A [script game](script-games.md) can hold tests in goscript.
A test calls your functions, or starts the game, presses its controls and checks what happened.
`wpix test` runs them without a window, so they also run on a server.

You need an engine release that has `wpix test`; an older project changes `engine` in [`.weakpixel.json`](../project-file.md).

The examples use the game of the tutorial, [Your first game](../start/first-game.md).

- [Play the game in a test](#play-the-game-in-a-test)
- [Test a library](#test-a-library)
- [Take pictures](#take-pictures)
- [Run the tests](#run-the-tests)
- [What `t` can do](#what-t-can-do)
- [Good to know](#good-to-know)
- [Run the tests on GitHub](#run-the-tests-on-github)

## Play the game in a test

A test is a function whose name starts with `Test`, with one parameter `t`.
Tests of the whole game are in files `*_test.gs` directly in the folder `assets/tests/`, with `package tests`.

`assets/tests/guard_test.gs`:

```go
package tests

// TestGuardSendsBack waits in the guard's way.
func TestGuardSendsBack(t) {
	t.Start() // the game's first room, as a player gets it
	t.Object("player").Transform.Pos = vec2(190, 100)
	t.Until("the guard is there", 300, func() any { return room.Busy() })
	t.Until("the room is back", 300, func() any { return !room.Busy() })
	t.Near(t.Object("player").Transform.Pos, vec2(40, 96), 1)
}

// TestPlayerStaysInside runs against the left border.
func TestPlayerStaysInside(t) {
	t.Start()
	t.Hold("move", vec2(-1, 0))
	t.Hold("run", true)
	t.Wait(1)
	t.Equal(t.Object("player").Transform.Pos.X, 8)
}
```

`t.Start` opens the first room.
After that nothing moves until the test runs ticks: `t.Step(30)` runs 30 of them, half a second of the game.
`t.Hold` presses what the bindings file has for the action, so the test fails when nobody can press it.

A test can open a small world made for it, in the same folder: `t.StartWorld("tests/doors.world.json")`.
You edit such a world like any other, and can [run it](script-games.md#running-a-chosen-room) with `wpix run --world tests/doors.world.json`.

### One test for every room

`t.RunNew(name, f)` runs `f(t)` as a part of the test in a new game, so that each part can start the game in its own way.

`assets/tests/rooms_test.gs`:

```go
package tests

// TestRooms opens every room and lets it run for a second.
func TestRooms(t) {
	for _, name := range (list{"start", "end"}) {
		t.RunNew(name, func(t) {
			t.StartWorld("start/start.world.json", name)
			t.Wait(1)
			stands(t, 8)
		})
	}
}

// stands checks that the player did not leave the room to the left.
func stands(t testing.T, left float) {
	t.True(t.Object("player").Transform.Pos.X >= left, "the player is outside")
}
```

The test function runs again from its start for every part.
Code before the first part is therefore a setup that each part gets, and nothing that a part changes is seen by another.
Code after the parts runs once, in one more new game.
Call `t.RunNew` in the test function itself, not inside `t.Run` or another part, and `t.ExpectError` inside the part that has the error.

### Helper functions

In a function `TestXxx` the type of `t` is known.
In a helper, declare it: `t testing.T`.
Then a misspelled call on `t` is an error before the tests run, and not only when the line is reached.
Do not write `func stands(t, id string)`: as in Go, both parameters are strings then, and the error is `cannot use testing.T as string`.
Write `func stands(t testing.T, id string)`.

## Test a library

A file `*_test.gs` in the folder of a [script library](scripting.md#script-libraries) belongs to the library.
It has the library's package name and can use its private functions.

`assets/global/lib/score/score_test.gs`:

```go
package score

func TestDone(t) {
	cases := list{
		dict{"gems": 0, "want": false},
		dict{"gems": Goal - 1, "want": false},
		dict{"gems": Goal, "want": true},
	}
	for _, c := range cases {
		t.Run(string(c.gems)+" gems", func(t) {
			Reset()
			Add(c.gems)
			t.Equal(Done(), c.want)
		})
	}
}
```

These tests have the whole engine too: `world.Spawn` makes an object to try a function on, and `t.Step(1)` puts it into the world.

## Take pictures

`t.Shot(name)` saves what a player would see after the last tick.
So a test can play up to a state and show it to you.

`assets/tests/looks_test.gs`:

```go
package tests

// TestCaught walks into the guard.
func TestCaught(t) {
	t.Start()
	t.Hold("move", vec2(1, 0))
	t.Until("the guard is there", 300, func() any { return room.Busy() })
	t.Shot("caught by the guard")
}
```

```sh
wpix test --shots build/shots    # writes build/shots/tests/TestCaught/caught-by-the-guard.png
```

- **Only a run with `--shots` takes pictures.** In any other run `t.Shot` checks its name and does nothing, so the tests stay fast and need no display.
- **The file** is `<package>/<test>/<name>.png` in the folder, with `-` for characters that a file name should not have. A name can be used once per test or part. Files of earlier runs are overwritten, not removed.
- **The picture** has the game's own resolution, with its post effects. A change that the test makes shows after the next tick: `t.Step(1)`.
- **Linux needs a display** for it: put `xvfb-run -a` in front on a machine without one, as in the [workflow](#run-the-tests-on-github). No window shows.
- **Nothing is compared.** Two runs on one machine give equal files, but colors can differ a little between graphics cards.

To take a picture without writing a test, see [`--shot`](dev-tools.md#from-the-command-line) and [a script from outside](script-from-outside.md).

## Run the tests

```sh
wpix test                # all tests of the project in this folder
wpix test --run Guard    # the tests whose name contains Guard (a regular expression)
wpix test -v             # also list the tests that passed, and what they printed
```

A failed check is reported with its place:

```text
FAIL  tests  2 tests  0.02s
  TestPlayerStaysInside
    tests/guard_test.gs:18:9: got 9, want 8
1 failed, 1 passed
```

The exit code is 0 when all tests passed.
It is 1 when a test failed or a file did not compile, and also when there was no test to run.
`--json` writes the results for other tools, see [`wpix test`](../tools.md#test).

## What `t` can do

Start and time:

| Call | Does |
| --- | --- |
| `t.Start()` | Opens the game's first room and waits until it is there |
| `t.StartWorld(world, room, spawn)` | The same for another world. `spawn`, or `room` and `spawn`, can be left out. `engine.DirectRun()` is true in `game.gs` |
| `t.Step(n)` | Runs `n` ticks |
| `t.Wait(seconds)` | Runs the ticks of this much game time. It does not wait in real time |
| `t.Until(what, n, f)` | Runs ticks until `f()` is true and returns how many it took. After `n` ticks the test fails with `what` |

Controls:

| Call | Does |
| --- | --- |
| `t.Press(action)` | Presses the button in the next tick and lets go |
| `t.Hold(action, value)` | Holds the action until `Release`: `true` for a button, -1 to 1 for an axis, a `vec2` for a direction (up is `vec2(0, -1)`) |
| `t.Release(action)` | Lets go |
| `t.Player(i)` | The same three calls for player `i`, from 0. `t.Press` is player 0 |
| `t.Key(name, down)` | Presses or releases a key by its [name](input.md#controls), such as `Space` or `A`, for code that reads keys |

Pictures:

| Call | Does |
| --- | --- |
| `t.Shot(name)` | Saves a picture of the last tick, [in a run with `--shots`](#take-pictures) |

Checks. All but `t.Error` and `t.Log` end the test when they fail:

| Call | Does |
| --- | --- |
| `t.Object(id)` | Returns the object of the current room with this `id`; the test fails when there is none. It also finds a [traveler](rooms.md#exits-spawns-and-travelers) that was placed in another room and is in this one now, and what is attached to it |
| `t.Equal(got, want)` | Compares two values, also what is in lists, dicts and structs |
| `t.Near(got, want, tolerance)` | Compares two numbers or two `Vec2` |
| `t.True(ok, message...)` | Fails with the message when `ok` is false |
| `t.Fatal(message...)`, `t.Error(message...)` | Fail the test; after `Error` it goes on |
| `t.ExpectError(text)` | An error of the game that contains `text` is expected; the test fails when none comes |
| `t.Log(values...)` | Prints, shown when the test fails |
| `t.Skip(reason)` | Ends the test without a failure |
| `t.Run(name, f)` | Runs `f(t)` as a part with its own name and result, in the same game |
| `t.RunNew(name, f)` | The same [in a new game](#one-test-for-every-room) |

## Good to know

- **Every test gets a new game.** What one test changes, another does not see. The parts of a `t.Run` share a game.
- **An error in the game fails the test**, even when every check passes: a script error, a missing asset, a room that does not load.
- **The result is the same every time.** There is no clock and no sound, and random numbers start with the same seed.
- **Read a component again after a tick.** `tr := hero.Transform` is stale after `t.Step`; keep the object and write `hero.Transform` each time.
- **Do not run ticks inside `for e := range world.Query(...)`.** Collect the objects in a list first, then loop over the list.
- **Players never get the tests.** The folder `tests/` and all files `*_test.gs` are [left out](asset-library.md#ignoring-files) of every export. A game file cannot use something in `tests/`.
- **A test file cannot declare components or resources.** Put a library for tests in `assets/tests/lib/<name>/`.
- **A run without `--shots` has no pictures.** It reads only the size of a picture, so it starts fast, and damaged pixels are not noticed. Check positions, components and rooms; [take pictures](#take-pictures) for the rest.

## Run the tests on GitHub

This workflow runs the tests on every push.
Save it in the repository of your game, where `.weakpixel.json` is in the top folder:

`.github/workflows/test.yml`:

```yaml
name: test
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Install wpix
        run: |
          curl -fsSL -o wpix https://github.com/weakpixel/engine/releases/latest/download/wpix_linux_amd64
          chmod +x wpix
      - name: Run the tests
        run: ./wpix test
```

The tests need no display and no graphics card.
To keep the pictures of `t.Shot` too, replace the last step; `xvfb-run` is the display:

```yaml
      - name: Run the tests
        run: xvfb-run -a ./wpix test --shots build/shots
      - uses: actions/upload-artifact@v4
        if: always()
        with:
          name: pictures
          path: build/shots
```

To keep the same `wpix` too, replace `latest/download` with `download/` and a version, such as `download/v1.2.3`.

## In a Go game

A game with a `go.mod` uses `go test` and [`gametest`](getting-started.md#test).
When it loads a `game.gs`, `scripttest.Run` of package `game/scriptgame/scripttest` runs the goscript tests from a Go test, with the components and systems of the Go code.
