# Ebiten in scripts

Scripts, script libraries and `game.gs` reach the Ebiten fundamentals that are not actions through the `ebiten` namespace, next to the [engine namespaces](scripting.md#engine-namespaces).
Like every engine namespace it can be imported under a shorter name: `import eb "ebiten"` ([imports](scripting.md#script-libraries)).

The names, arguments and results are Ebiten's, plus the edge helpers of Ebiten's `inpututil` package, so Ebiten's documentation applies.
Ebiten API that Ebiten marks deprecated is not offered: use the call named in its deprecation note.

```go
package behavior

func Update(self, dt) {
	if ebiten.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		self.Transform.Pos = vec2(x, y)
	}
}
```

Gameplay should read [actions](input.md) (`input.Player(0).JustPressed("jump")`): they are rebindable, work per player and show prompts.
Raw reads fit debug keys, "press any key", tools and prototypes.

**Raw input comes from the engine's input frame**, which the router polls once per tick, not from Ebiten itself.
A script sees what actions see: an editor's input filter, an unfocused window (everything up) and recorded replays apply to it, and every script in a tick reads the same state.
The calls allocate nothing.

| Group | Calls |
| --- | --- |
| Window | `SetWindowTitle(s)`, `SetWindowSize(w, h)`, `WindowSize()`, `SetWindowPosition(x, y)`, `WindowPosition()`, `SetWindowSizeLimits(minw, minh, maxw, maxh)` (-1 for none), `WindowSizeLimits()`, `SetWindowResizingMode(m)`, `SetWindowDecorated(on)`, `IsWindowDecorated()`, `SetWindowFloating(on)`, `IsWindowFloating()`, `MaximizeWindow()`, `MinimizeWindow()`, `RestoreWindow()`, `IsWindowMaximized()`, `IsWindowMinimized()`, `SetFullscreen(on)`, `IsFullscreen()`, `SetWindowClosingHandled(on)`, `IsWindowBeingClosed()`, `IsFocused()`, `RequestAttention()`, `Monitor()` with `Name()`, `Size()` and `DeviceScaleFactor()` |
| Cursor | `SetCursorMode(m)`, `CursorMode()`, `SetCursorShape(s)`, `CursorShape()` |
| Timing | `TPS()`, `ActualTPS()`, `ActualFPS()`, `Tick()` (the engine's tick count), `SetVsyncEnabled(on)`, `IsVsyncEnabled()`, `SetRunnableOnUnfocused(on)`, `IsRunnableOnUnfocused()`, `Quit()` |
| Keyboard | `IsKeyPressed(k)`, `IsKeyJustPressed(k)`, `IsKeyJustReleased(k)`, `KeyPressDuration(k)` (ticks), `KeyName(k)` (the label on the current layout), `AppendPressedKeys(keys)`, `AppendJustPressedKeys(keys)`, `AppendJustReleasedKeys(keys)` |
| Mouse | `CursorPosition()` (logical pixels, two ints), `Wheel()` (two floats), `IsMouseButtonPressed(b)`, `IsMouseButtonJustPressed(b)`, `IsMouseButtonJustReleased(b)`, `MouseButtonPressDuration(b)` |
| Gamepads | `AppendGamepadIDs(ids)`, `AppendJustConnectedGamepadIDs(ids)`, `IsGamepadJustDisconnected(id)`, `GamepadName(id)`, `IsStandardGamepadLayoutAvailable(id)`, `IsStandardGamepadButtonPressed(id, b)`, `IsStandardGamepadButtonJustPressed(id, b)`, `IsStandardGamepadButtonJustReleased(id, b)`, `StandardGamepadButtonPressDuration(id, b)`, `StandardGamepadButtonValue(id, b)`, `StandardGamepadAxisValue(id, a)`, `VibrateGamepad(id, strong, weak, seconds)` |
| Touches | `AppendTouchIDs(ids)`, `AppendJustPressedTouchIDs(ids)`, `AppendJustReleasedTouchIDs(ids)`, `IsTouchJustReleased(id)`, `TouchPosition(id)`, `TouchPressDuration(id)` |

**Constants** have Ebiten's names and types, so a mouse button where a key goes is a compile error and `print` shows `ebiten.KeySpace`:

| Type | Constants |
| --- | --- |
| `Key` | `KeyA` to `KeyZ`, `KeyDigit0` to `KeyDigit9`, `KeyF1` to `KeyF24`, `KeyNumpad0` to `KeyNumpad9`, `KeyNumpadAdd`, `KeyNumpadDecimal`, `KeyNumpadDivide`, `KeyNumpadEnter`, `KeyNumpadEqual`, `KeyNumpadMultiply`, `KeyNumpadSubtract`, `KeyArrowUp`, `KeyArrowDown`, `KeyArrowLeft`, `KeyArrowRight`, `KeySpace`, `KeyEnter`, `KeyEscape`, `KeyTab`, `KeyBackspace`, `KeyDelete`, `KeyInsert`, `KeyHome`, `KeyEnd`, `KeyPageUp`, `KeyPageDown`, `KeyShiftLeft`, `KeyShiftRight`, `KeyControlLeft`, `KeyControlRight`, `KeyAltLeft`, `KeyAltRight`, `KeyMetaLeft`, `KeyMetaRight`, `KeyCapsLock`, `KeyNumLock`, `KeyScrollLock`, `KeyPause`, `KeyPrintScreen`, `KeyContextMenu`, `KeyBackquote`, `KeyBackslash`, `KeyIntlBackslash`, `KeyBracketLeft`, `KeyBracketRight`, `KeyComma`, `KeyPeriod`, `KeySlash`, `KeySemicolon`, `KeyQuote`, `KeyMinus`, `KeyEqual`, and `KeyShift`, `KeyControl`, `KeyAlt`, `KeyMeta`, which stand for the left or the right key |
| `MouseButton` | `MouseButtonLeft`, `MouseButtonMiddle`, `MouseButtonRight` (back and forward are only reachable through actions) |
| `StandardGamepadButton` | `StandardGamepadButtonRightBottom`, `RightRight`, `RightLeft`, `RightTop`, `FrontTopLeft`, `FrontTopRight`, `FrontBottomLeft`, `FrontBottomRight`, `CenterLeft`, `CenterRight`, `LeftStick`, `RightStick`, `LeftTop`, `LeftBottom`, `LeftLeft`, `LeftRight`, `CenterCenter` (each after the prefix `StandardGamepadButton`) |
| `StandardGamepadAxis` | `StandardGamepadAxisLeftStickHorizontal`, `LeftStickVertical`, `RightStickHorizontal`, `RightStickVertical` (each after the prefix `StandardGamepadAxis`), from -1 to 1 with down positive |
| `CursorModeType` | `CursorModeVisible`, `CursorModeHidden`, `CursorModeCaptured` |
| `CursorShapeType` | `CursorShapeDefault`, `CursorShapeText`, `CursorShapeCrosshair`, `CursorShapePointer`, `CursorShapeEWResize`, `CursorShapeNSResize`, `CursorShapeNESWResize`, `CursorShapeNWSEResize`, `CursorShapeMove`, `CursorShapeNotAllowed` |
| `WindowResizingModeType` | `WindowResizingModeDisabled`, `WindowResizingModeOnlyFullscreenEnabled`, `WindowResizingModeEnabled` |

- **Lists.** The `Append...` calls append to the list you pass and return it, like Ebiten's: `keys := ebiten.AppendPressedKeys(list{})`. A list cannot be emptied without making a new one (a slice copies), so a call every tick costs the list.
- **Gamepads** are the engine's device ids (numbers from 16), not Ebiten's `GamepadID`s, and only the standard layout is offered; use a bindings file's `padraw:` controls for the rest. A pad that is not connected reads as up and zero. `VibrateGamepad` goes straight to the device: the profile's vibration setting scales only actions' rumble.
- **Quit.** `ebiten.Quit()` ends the game after the tick (Ebiten has no such call: it ends a game by returning `ebiten.Termination`). In the level editor it does nothing.
- **In the editor** the window calls change nothing and the getters return what the script set, so a game that goes fullscreen keeps working; see [the editor](editor.md).
- **In `game.gs`** `main` can call the window and cursor setters (`SetWindowTitle`, `SetWindowSize`, `SetWindowPosition`, `SetWindowSizeLimits`, `SetWindowResizingMode`, `SetWindowDecorated`, `SetWindowFloating`, `SetFullscreen`, `SetWindowClosingHandled`, `SetCursorMode`, `SetCursorShape`, `SetVsyncEnabled`, `SetRunnableOnUnfocused`): see [script games](script-games.md#gamegs). Every other call fails there with `ebiten.<Name>: not available in main: the game is not running yet`.
- **Errors.** An argument of the wrong type is a compile error where the type is known (`ebiten.IsKeyPressed(ebiten.MouseButtonLeft)`) and a script error naming the call and argument otherwise. A window size that is not positive is `ebiten.SetWindowSize: size 0x10: want a positive size`.
- **Not offered:** drawing (`Image`, shaders, the screen filter), `RunGame`, `SetTPS`, `SetMaxTPS`, `SetFPSMode`, `SetMonitor`, window icons, transparency and mouse passthrough, text input (`InputChars`), dropped files, raw gamepad buttons and axes. Why: [the engine API design](../../design/script-engine-api.md#ebiten-in-scripts).
