package script

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
)

// ebitenRig is a test engine with the manual input source and the memory
// window, and a way to run one function of a script.
type ebitenRig struct {
	*testEngine
	src *input.ManualSource
	win *game.MemoryWindow
}

func newEbitenRig(t *testing.T) *ebitenRig {
	t.Helper()
	te := newTestEngine(t, nil)
	src, _ := te.e.Input().Source().(*input.ManualSource)
	win, _ := te.e.Window().(*game.MemoryWindow)
	if src == nil || win == nil {
		t.Fatalf("gametest.Config must give a ManualSource and a MemoryWindow, got %T and %T", te.e.Input().Source(), te.e.Window())
	}
	return &ebitenRig{te, src, win}
}

// tick runs one input update, like the input stage does.
func (r *ebitenRig) tick() { r.e.Input().Update() }

// run compiles body as the body of f() and returns what it returns.
func (r *ebitenRig) run(t *testing.T, body string) []goscript.Value {
	t.Helper()
	m := r.load(t, "func f() {\n"+body+"\n}")
	res, err := r.call(t, m, "f")
	if err != nil {
		t.Fatalf("f: %v", err)
	}
	return res
}

func (r *ebitenRig) runErr(t *testing.T, body string) error {
	t.Helper()
	prog, err := goscript.Compile("t.gs", testScript("t.gs", "func f() {\n"+body+"\n}"), r.rt.Env())
	if err != nil {
		return err
	}
	m, err := r.rt.VM().Load(prog)
	if err != nil {
		return err
	}
	_, err = r.call(t, m, "f")
	return err
}

func TestEbitenKeyConstantsMatchEbiten(t *testing.T) {
	r := newEbitenRig(t)
	var src strings.Builder
	src.WriteString("var all = list{\n")
	n := 0
	for k := ebiten.Key(0); k <= ebiten.KeyMax; k++ {
		name := k.String()
		if name == "" || strings.HasPrefix(name, "Key(") {
			continue
		}
		fmt.Fprintf(&src, "\tebiten.Key%s,\n", name)
		n++
	}
	src.WriteString("}\nfunc f() { return len(all) }")
	m := r.load(t, src.String())
	res, err := r.call(t, m, "f")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := res[0].AsInt(); int(got) != n || n < 120 {
		t.Fatalf("%d key constants compiled, Ebiten has %d", got, n)
	}
	if want := input.KeyCount + len(eitherKeys); n != want {
		t.Errorf("Ebiten has %d keys, the script namespace %d: a key was added to one side", n, want)
	}
}

func TestEbitenEnumValuesMatchEbiten(t *testing.T) {
	// The bits are the engine's, so the order of each table is what the
	// names promise: check it against Ebiten's own constants.
	pads := map[ebiten.StandardGamepadButton]input.PadButton{
		ebiten.StandardGamepadButtonRightBottom: input.PadSouth, ebiten.StandardGamepadButtonRightRight: input.PadEast,
		ebiten.StandardGamepadButtonRightLeft: input.PadWest, ebiten.StandardGamepadButtonRightTop: input.PadNorth,
		ebiten.StandardGamepadButtonFrontTopLeft: input.PadLB, ebiten.StandardGamepadButtonFrontTopRight: input.PadRB,
		ebiten.StandardGamepadButtonFrontBottomLeft: input.PadLT, ebiten.StandardGamepadButtonFrontBottomRight: input.PadRT,
		ebiten.StandardGamepadButtonCenterLeft: input.PadSelect, ebiten.StandardGamepadButtonCenterRight: input.PadStart,
		ebiten.StandardGamepadButtonLeftStick: input.PadLS, ebiten.StandardGamepadButtonRightStick: input.PadRS,
		ebiten.StandardGamepadButtonLeftTop: input.PadUp, ebiten.StandardGamepadButtonLeftBottom: input.PadDown,
		ebiten.StandardGamepadButtonLeftLeft: input.PadLeft, ebiten.StandardGamepadButtonLeftRight: input.PadRight,
		ebiten.StandardGamepadButtonCenterCenter: input.PadHome,
	}
	if want := int(ebiten.StandardGamepadButtonMax) + 1; len(pads) != want { // Max is the last button, not the count
		t.Fatalf("test covers %d pad buttons, Ebiten has %d", len(pads), want)
	}
	for e, in := range pads {
		if int(e) != int(in) {
			t.Errorf("Ebiten button %d is input button %d", e, in)
		}
	}
	for i, e := range []ebiten.StandardGamepadAxis{
		ebiten.StandardGamepadAxisLeftStickHorizontal, ebiten.StandardGamepadAxisLeftStickVertical,
		ebiten.StandardGamepadAxisRightStickHorizontal, ebiten.StandardGamepadAxisRightStickVertical,
	} {
		if int(e) != i {
			t.Errorf("axis %s is %d, want %d", axisNames[i], e, i)
		}
	}
	for _, m := range []struct {
		mouse ebiten.MouseButton
		in    input.MouseButton
	}{{ebiten.MouseButtonLeft, input.MouseLeft}, {ebiten.MouseButtonMiddle, input.MouseMiddle}, {ebiten.MouseButtonRight, input.MouseRight}} {
		if int(m.mouse) != int(m.in) {
			t.Errorf("mouse button %d is input %d", m.mouse, m.in)
		}
	}
}

func TestEbitenWindow(t *testing.T) {
	r := newEbitenRig(t)
	res := r.run(t, `
	ebiten.SetWindowTitle("hello")
	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowPosition(10, 20)
	ebiten.SetWindowSizeLimits(100, 50, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowDecorated(false)
	ebiten.SetWindowFloating(true)
	ebiten.SetFullscreen(!ebiten.IsFullscreen())
	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	ebiten.SetCursorShape(ebiten.CursorShapeCrosshair)
	ebiten.SetVsyncEnabled(false)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.MaximizeWindow()
	x, y := ebiten.WindowPosition()
	w, h := ebiten.WindowSize()
	return x, y, w, h, ebiten.IsWindowDecorated(), ebiten.IsFullscreen(), ebiten.IsWindowMaximized(), ebiten.CursorMode() == ebiten.CursorModeCaptured
	`)
	w := r.win
	if w.Title != "hello" || w.Width != 800 || w.Height != 600 || w.X != 10 || w.Y != 20 || w.MinW != 100 || w.MinH != 50 || w.MaxW != -1 ||
		w.Resizing != game.ResizingEnabled || !w.NoDecoration || !w.Float || !w.IsFullscreen || w.Cursor != game.CursorCaptured ||
		w.Shape != game.CursorShapeCrosshair || !w.NoVsync || !w.RunUnfocused || !w.IsMaximized {
		t.Errorf("window after the script: %+v", *w)
	}
	got := format(res)
	if want := "10 20 800 600 false true true true"; got != want {
		t.Errorf("getters = %s, want %s", got, want)
	}
}

func TestEbitenQuitInsideAndOutsideATool(t *testing.T) {
	r := newEbitenRig(t)
	r.run(t, "ebiten.Quit()")
	if err := r.e.Update(); err != ebiten.Termination {
		t.Errorf("Update after ebiten.Quit() = %v, want ebiten.Termination", err)
	}
}

func TestEbitenKeys(t *testing.T) {
	r := newEbitenRig(t)
	const body = `return ebiten.IsKeyPressed(ebiten.KeySpace), ebiten.IsKeyJustPressed(ebiten.KeySpace), ebiten.IsKeyJustReleased(ebiten.KeySpace), ebiten.KeyPressDuration(ebiten.KeySpace), ebiten.IsKeyPressed(ebiten.KeyShift)`
	for _, s := range []struct {
		name  string
		space bool
		shift input.Key
		want  string
	}{
		{"up", false, 0, "false false false 0 false"},
		{"down", true, 0, "true true false 1 false"},
		{"held, right shift", true, input.KeyShiftRight, "true false false 2 true"},
		{"left shift", true, input.KeyShiftLeft, "true false false 3 true"},
		{"released", false, 0, "false false true 0 false"},
	} {
		t.Run(s.name, func(t *testing.T) {
			r.src.Frame.Keys = input.KeySet{}
			if s.space {
				r.src.Frame.Keys.Set(input.KeySpace)
			}
			r.src.Frame.Keys.Set(s.shift)
			r.tick()
			if got := format(r.run(t, body)); got != s.want {
				t.Errorf("got %s, want %s", got, s.want)
			}
		})
	}
	res := r.run(t, `return ebiten.KeyName(ebiten.KeyShift), ebiten.KeyName(ebiten.KeySpace)`)
	if got := format(res); got != "Shift Space" {
		t.Errorf("KeyName = %s", got)
	}
}

func TestEbitenAppendKeys(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.Keys.Set(input.KeyA)
	r.src.Frame.Keys.Set(input.KeyEnter)
	r.tick()
	got := format(r.run(t, `
	keys := list{}
	keys = ebiten.AppendPressedKeys(keys)
	return len(keys), keys[0] == ebiten.KeyA, keys[1] == ebiten.KeyEnter, len(ebiten.AppendJustPressedKeys(list{})), len(ebiten.AppendJustReleasedKeys(list{}))`))
	if want := "2 true true 2 0"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestEbitenMouse(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.Mouse.X, r.src.Frame.Mouse.Y = 12.7, 30
	r.src.Frame.Mouse.WheelY = 1.5
	r.src.Frame.Mouse.SetDown(input.MouseRight, true)
	r.tick()
	got := format(r.run(t, `
	x, y := ebiten.CursorPosition()
	_, wy := ebiten.Wheel()
	return x, y, wy, ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight), ebiten.IsMouseButtonJustPressed(ebiten.MouseButtonRight), ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), ebiten.MouseButtonPressDuration(ebiten.MouseButtonRight)`))
	if want := "12 30 1.5 true true false 1"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestEbitenGamepads(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Changes.Connected = []input.DeviceInfo{{ID: input.FirstPadDevice, Class: input.Gamepad, Name: "Test Pad", Family: input.FamilyXbox}}
	r.src.Frame.NPads = 1
	r.src.Frame.Pads[0] = input.PadFrame{Device: input.FirstPadDevice, Standard: true, Axes: [4]float32{0.5, -1}}
	r.src.Frame.Pads[0].SetDown(input.PadSouth, true)
	r.tick()
	got := format(r.run(t, `
	ids := ebiten.AppendGamepadIDs(list{})
	id := ids[0]
	return len(ids), len(ebiten.AppendJustConnectedGamepadIDs(list{})), ebiten.GamepadName(id), ebiten.IsStandardGamepadLayoutAvailable(id),
		ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightBottom),
		ebiten.IsStandardGamepadButtonJustPressed(id, ebiten.StandardGamepadButtonRightBottom)`))
	if want := "1 1 Test Pad true true true"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	got = format(r.run(t, `
	id := ebiten.AppendGamepadIDs(list{})[0]
	return ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightRight),
		ebiten.StandardGamepadButtonPressDuration(id, ebiten.StandardGamepadButtonRightBottom),
		ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal),
		ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical),
		ebiten.IsStandardGamepadButtonPressed(99, ebiten.StandardGamepadButtonRightBottom)`))
	if want := "false 1 0.5 -1 false"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	r.run(t, `ebiten.VibrateGamepad(ebiten.AppendGamepadIDs(list{})[0], 1, 0.5, 0.25)`)
	if v := r.src.Vibrations; len(v) != 1 || v[0].Device != input.FirstPadDevice || v[0].Strong != 1 || v[0].Weak != 0.5 {
		t.Errorf("Vibrations = %+v", v)
	}
	r.src.Changes.Disconnected = []input.DeviceID{input.FirstPadDevice}
	r.src.Frame.NPads = 0
	r.tick()
	got = format(r.run(t, `return ebiten.IsGamepadJustDisconnected(16), len(ebiten.AppendGamepadIDs(list{}))`))
	if want := "true 0"; got != want {
		t.Errorf("after disconnect: got %s, want %s", got, want)
	}
}

func TestEbitenTouches(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.NTouches = 1
	r.src.Frame.Touches[0] = input.TouchFrame{ID: 5, X: 40, Y: 50}
	r.tick()
	got := format(r.run(t, `
	ids := ebiten.AppendTouchIDs(list{})
	x, y := ebiten.TouchPosition(ids[0])
	return len(ids), ids[0], x, y, len(ebiten.AppendJustPressedTouchIDs(list{})), ebiten.TouchPressDuration(5)`))
	if want := "1 5 40 50 1 1"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	r.src.Frame.NTouches = 0
	r.tick()
	got = format(r.run(t, `return ebiten.IsTouchJustReleased(5), len(ebiten.AppendJustReleasedTouchIDs(list{})), len(ebiten.AppendTouchIDs(list{}))`))
	if want := "true 1 0"; got != want {
		t.Errorf("after release: got %s, want %s", got, want)
	}
}

func TestEbitenErrors(t *testing.T) {
	r := newEbitenRig(t)
	for _, tc := range []struct{ name, body, want string }{
		{"mouse button as key", `ebiten.IsKeyPressed(ebiten.MouseButtonLeft)`, "ebiten.MouseButton"},
		{"string as key", `ebiten.IsKeyPressed("space")`, "ebiten.Key"},
		{"number as key", `ebiten.IsKeyPressed(3)`, "ebiten.Key"},
		{"not a list", `ebiten.AppendPressedKeys(3)`, "as list"},
		{"zero size", `ebiten.SetWindowSize(0, 10)`, "positive size"},
		{"unknown name", `ebiten.IsKeyPressd(ebiten.KeyA)`, "IsKeyPressd"},
		{"deprecated name", `ebiten.CurrentFPS()`, "CurrentFPS"},
		{"unknown constant", `return ebiten.Key0`, "Key0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := r.runErr(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

func TestEbitenCallsDoNotAllocate(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.Keys.Set(input.KeySpace)
	r.src.Frame.NPads = 1
	r.src.Frame.Pads[0] = input.PadFrame{Device: input.FirstPadDevice, Standard: true}
	r.src.Frame.NTouches = 1
	r.src.Frame.Touches[0] = input.TouchFrame{ID: 1}
	m := r.load(t, `
func f() {
	n := 0
	if ebiten.IsKeyPressed(ebiten.KeySpace) { n++ }
	if ebiten.IsKeyJustPressed(ebiten.KeyShift) { n++ }
	n += ebiten.KeyPressDuration(ebiten.KeySpace)
	x, y := ebiten.CursorPosition()
	n += x + y
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) { n++ }
	if ebiten.IsStandardGamepadButtonPressed(16, ebiten.StandardGamepadButtonRightBottom) { n++ }
	n += ebiten.StandardGamepadButtonPressDuration(16, ebiten.StandardGamepadButtonRightBottom)
	x2, y2 := ebiten.TouchPosition(1)
	n += x2 + y2 + ebiten.TouchPressDuration(1)
	w, h := ebiten.WindowSize()
	n += w + h
	ebiten.SetWindowPosition(n, n)
	return n
}`)
	r.tick()
	f, res := m.Func("f"), make([]goscript.Value, 8)
	r.rt.begin(r.ctx())
	defer r.rt.end()
	call := func() {
		if _, err := f.Call(nil, res); err != nil {
			t.Fatal(err)
		}
	}
	call() // grows the lists
	if n := testing.AllocsPerRun(100, call); n != 0 {
		t.Errorf("ebiten calls allocate %v per script call, want 0", n)
	}
}

// TestEbitenAppendCallsOnlyGrowTheList checks the cost of the Append calls:
// goscript has no way to empty a list without a new one (a slice copies), so
// a script that calls one every tick pays for its list literal and the one
// growth of the list, and the call adds nothing else.
func TestEbitenAppendCallsOnlyGrowTheList(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.Keys.Set(input.KeySpace)
	r.tick()
	measure := func(body string) float64 {
		m := r.load(t, "func f() {\n"+body+"\n}")
		f, res := m.Func("f"), make([]goscript.Value, 8)
		r.rt.begin(r.ctx())
		defer r.rt.end()
		return testing.AllocsPerRun(50, func() { f.Call(nil, res) })
	}
	base := measure("keys := list{1}\nreturn len(keys)")
	with := measure("keys := ebiten.AppendPressedKeys(list{})\nreturn len(keys)")
	if with > base+1 {
		t.Errorf("AppendPressedKeys(list{}) allocates %v, a list with one item %v: want at most one more", with, base)
	}
}

func TestEbitenImportUnderAnAlias(t *testing.T) {
	r := newEbitenRig(t)
	r.src.Frame.Keys.Set(input.KeySpace)
	r.tick()
	m := r.load(t, `import eb "ebiten"

func f() {
	eb.SetWindowPosition(3, 4)
	var k eb.Key = eb.KeySpace
	return eb.IsKeyPressed(k), ebiten.IsKeyPressed(eb.KeySpace)
}`)
	res, err := r.call(t, m, "f")
	if err != nil {
		t.Fatal(err)
	}
	if got := format(res); got != "true true" {
		t.Errorf("got %s, want true true", got)
	}
	if r.win.X != 3 || r.win.Y != 4 {
		t.Errorf("window at %d,%d", r.win.X, r.win.Y)
	}
}

// TestEbitenTypesAreCheckedAtCompileTime checks that a wrong constant or a
// wrong argument type fails to compile, not when the call runs.
func TestEbitenTypesAreCheckedAtCompileTime(t *testing.T) {
	r := newEbitenRig(t)
	for _, body := range []string{
		`ebiten.IsKeyPressed(ebiten.MouseButtonLeft)`,
		`ebiten.IsMouseButtonPressed(ebiten.KeySpace)`,
		`ebiten.SetCursorMode(ebiten.CursorShapeText)`,
		`ebiten.SetWindowSize("a", 2)`,
		`ebiten.SetFullscreen(1)`,
		`var b bool = ebiten.WindowPosition()`,
	} {
		_, err := goscript.Compile("t.gs", testScript("t.gs", "func f() {\n"+body+"\n}"), r.rt.Env())
		if err == nil {
			t.Errorf("%q compiled", body)
		}
	}
}
