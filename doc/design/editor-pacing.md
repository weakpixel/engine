# Editor pacing

How an editor build saves CPU and power while nothing happens; the rates, states and API are in the [guide](../guide/engine/editor.md#pacing).

Ebitengine in a browser runs one frame per `requestAnimationFrame` and calls `Draw` every frame whatever the TPS, and `Engine.Draw` renders the whole queue each time, so a lower TPS alone saves little.
The session therefore picks the tick rate (idle, active, the game's own in Play, hidden) and is a `game.DrawGate` that draws only the first frame after a tick in edit mode, and only when that tick changed the picture (`Engine.FrameChanged` compares the extracted queue with the last drawn one, which is cheaper than drawing it); `editor/host.Run` sets `SetScreenClearedEveryFrame(false)` so a skipped frame keeps its image, and Ebitengine stops presenting after a few unchanged frames.
`FPSModeVsyncOffMinimum` with `ScheduleFrame` is not used: it is deprecated and forces TPS to follow the frame rate.
The rate changes from other goroutines go through `ebiten.SetTPS`, which is safe there; the pacer compares with the actual rate each tick instead of its own last value.
Pacing is on in every editor build; the rates and the states are in the [guide](../guide/engine/editor.md#pacing).
The cost that remains follows the drawn frames, not the ticks: Ebitengine presents for a few frames after each modified one, and under software rendering each present is most of the work.
Measured in the studio under Xvfb (llvmpipe), the test game's animated document in edit mode went from about 250% of one core to about 130%; the same document at 1 idle tick a second used under 30%.
