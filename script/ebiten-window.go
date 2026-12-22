package script

import (
	"fmt"
	"strings"
	"sync"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
)

// WindowOpKind says which window setter a [WindowOp] is.
type WindowOpKind uint8

// The window setters. Maximize, Minimize, Restore and RequestAttention are
// not setters of a setting, so game.gs's main does not offer them.
const (
	WindowTitle WindowOpKind = iota + 1
	WindowSize
	WindowPosition
	WindowSizeLimits
	WindowResizing
	WindowDecorated
	WindowFloating
	WindowFullscreen
	WindowClosingHandled
	WindowCursorMode
	WindowCursorShape
	WindowVsync
	WindowRunUnfocused
	WindowMaximize
	WindowMinimize
	WindowRestore
	WindowAttention
)

// WindowOp is one call of a window setter with its arguments: a plain
// comparable value, so game.gs's main can record its calls and the runtime
// can apply only the ones that changed after a restart.
type WindowOp struct {
	Kind WindowOpKind
	N    [4]int // sizes, positions, limits and modes
	S    string // the title
	On   bool
}

// Apply performs the call on w.
func (op WindowOp) Apply(w game.Window) {
	switch op.Kind {
	case WindowTitle:
		w.SetTitle(op.S)
	case WindowSize:
		w.SetSize(op.N[0], op.N[1])
	case WindowPosition:
		w.SetPosition(op.N[0], op.N[1])
	case WindowSizeLimits:
		w.SetSizeLimits(op.N[0], op.N[1], op.N[2], op.N[3])
	case WindowResizing:
		w.SetResizingMode(game.ResizingMode(op.N[0]))
	case WindowDecorated:
		w.SetDecorated(op.On)
	case WindowFloating:
		w.SetFloating(op.On)
	case WindowFullscreen:
		w.SetFullscreen(op.On)
	case WindowClosingHandled:
		w.SetClosingHandled(op.On)
	case WindowCursorMode:
		w.SetCursorMode(game.CursorMode(op.N[0]))
	case WindowCursorShape:
		w.SetCursorShape(game.CursorShape(op.N[0]))
	case WindowVsync:
		w.SetVsync(op.On)
	case WindowRunUnfocused:
		w.SetRunnableOnUnfocused(op.On)
	case WindowMaximize:
		w.Maximize()
	case WindowMinimize:
		w.Minimize()
	case WindowRestore:
		w.Restore()
	case WindowAttention:
		w.RequestAttention()
	}
}

// windowSetter is one setter of a setting: its name, parameters and how its
// arguments make the op.
type windowSetter struct {
	name   string
	doc    string // for tools, see [EbitenSymbols]
	params []goscript.ValueType
	make   func(c *goscript.Call) (WindowOp, error)
}

func intArgs(c *goscript.Call, n int) (v [4]int, err error) {
	for i := range n {
		x, err := c.Int(i)
		if err != nil {
			return v, err
		}
		v[i] = int(x)
	}
	return v, nil
}

func boolOp(kind WindowOpKind) func(c *goscript.Call) (WindowOp, error) {
	return func(c *goscript.Call) (WindowOp, error) {
		on, err := c.Bool(0)
		return WindowOp{Kind: kind, On: on}, err
	}
}

func enumOp(kind WindowOpKind, e *enum) func(c *goscript.Call) (WindowOp, error) {
	return func(c *goscript.Call) (WindowOp, error) {
		bits, err := e.arg(c, 0)
		return WindowOp{Kind: kind, N: [4]int{int(bits)}}, err
	}
}

func intsOp(kind WindowOpKind, n int) func(c *goscript.Call) (WindowOp, error) {
	return func(c *goscript.Call) (WindowOp, error) {
		v, err := intArgs(c, n)
		return WindowOp{Kind: kind, N: v}, err
	}
}

// windowSetters are the setters game.gs's main and running scripts share.
var windowSetters = []windowSetter{
	{"SetWindowTitle", "Sets the title of the window.", []goscript.ValueType{tString}, func(c *goscript.Call) (WindowOp, error) {
		s, err := c.String(0)
		return WindowOp{Kind: WindowTitle, S: s}, err
	}},
	{"SetWindowSize", "Sets the size of the window in device-independent pixels; both must be positive.", []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) (WindowOp, error) {
		op, err := intsOp(WindowSize, 2)(c)
		if err == nil && (op.N[0] <= 0 || op.N[1] <= 0) {
			err = fmt.Errorf("size %dx%d: want a positive size", op.N[0], op.N[1])
		}
		return op, err
	}},
	{"SetWindowPosition", "Moves the window to x, y on the screen in device-independent pixels.", []goscript.ValueType{tInt, tInt}, intsOp(WindowPosition, 2)},
	{"SetWindowSizeLimits", "Sets the minimum and maximum width and height of the window; -1 means no limit.", []goscript.ValueType{tInt, tInt, tInt, tInt}, intsOp(WindowSizeLimits, 4)},
	{"SetWindowResizingMode", "Sets whether the player can resize the window: WindowResizingModeDisabled, WindowResizingModeOnlyFullscreenEnabled or WindowResizingModeEnabled.", []goscript.ValueType{resizingEnum.ValueType()}, enumOp(WindowResizing, resizingEnum)},
	{"SetWindowDecorated", "Shows or hides the window frame and title bar.", []goscript.ValueType{tBool}, boolOp(WindowDecorated)},
	{"SetWindowFloating", "Keeps the window on top of other windows, or not.", []goscript.ValueType{tBool}, boolOp(WindowFloating)},
	{"SetFullscreen", "Switches fullscreen on or off. Browsers allow it only after a user gesture.", []goscript.ValueType{tBool}, boolOp(WindowFullscreen)},
	{"SetWindowClosingHandled", "With true, closing the window does not end the game: IsWindowBeingClosed reports it, so the game can ask to save first.", []goscript.ValueType{tBool}, boolOp(WindowClosingHandled)},
	{"SetCursorMode", "Shows, hides or captures the mouse cursor: CursorModeVisible, CursorModeHidden or CursorModeCaptured.", []goscript.ValueType{cursorEnum.ValueType()}, enumOp(WindowCursorMode, cursorEnum)},
	{"SetCursorShape", "Sets the shape of the mouse cursor, such as CursorShapePointer.", []goscript.ValueType{shapeEnum.ValueType()}, enumOp(WindowCursorShape, shapeEnum)},
	{"SetVsyncEnabled", "Turns vertical sync on or off.", []goscript.ValueType{tBool}, boolOp(WindowVsync)},
	{"SetRunnableOnUnfocused", "Sets whether the game keeps running while its window does not have the focus.", []goscript.ValueType{tBool}, boolOp(WindowRunUnfocused)},
}

// AddEbitenSetup registers what game.gs's main and a running script share:
// the constants of the ebiten namespace and the window setters. A setter
// makes a [WindowOp] and hands it to sink: the running game applies it at
// once, game.gs's main records it (see package scriptgame).
func AddEbitenSetup(env *goscript.Env, sink func(c *goscript.Call, op WindowOp) error) {
	addEbitenConsts(env)
	for _, s := range windowSetters {
		ebitenFunc(env, s.name, s.doc, s.params, nil, func(c *goscript.Call) error {
			op, err := s.make(c)
			if err != nil {
				return err
			}
			return sink(c, op)
		})
	}
}

// EbitenRuntimeFuncs returns the names of the ebiten calls that exist only
// in a running game: getters, input reads, timing and the window actions.
// game.gs's main registers them to fail with a message that says so, and
// not with "undefined".
func EbitenRuntimeFuncs() []string {
	ebitenNamesOnce.Do(func() {
		reg := &ebitenReg{env: goscript.NewEnv()}
		reg.window()
		reg.input()
		for _, s := range reg.env.Symbols() {
			if name, ok := strings.CutPrefix(s.Name, "ebiten."); ok && s.Kind == goscript.SymbolFunc {
				ebitenNames = append(ebitenNames, name)
			}
		}
	})
	return ebitenNames
}

var (
	ebitenNamesOnce sync.Once
	ebitenNames     []string
)

// ebitenReg registers the calls that need a running game on env.
type ebitenReg struct {
	env *goscript.Env
}

// fn registers a call that needs the running game, with its doc for tools.
func (r *ebitenReg) fn(name, doc string, params, results []goscript.ValueType, fn func(c *goscript.Call) error) {
	ebitenFunc(r.env, name, doc, params, results, fn)
}

// monitorType is ebiten.MonitorType: ebiten.Monitor() returns it and its
// methods read the monitor of the engine's window. It holds no data, so it
// is an inline value.
var monitorType = &goscript.Type{Name: "ebiten.MonitorType", Inline: true}

func init() {
	monitor := func(c *goscript.Call) (game.MonitorInfo, error) {
		e, err := ebitenEngine(c)
		if err != nil {
			return game.MonitorInfo{}, err
		}
		return e.Window().Monitor(), nil
	}
	monitorType.Methods = map[string]func(*goscript.Call) error{
		"Name": func(c *goscript.Call) error {
			m, err := monitor(c)
			c.Return(goscript.String(m.Name))
			return err
		},
		"Size": func(c *goscript.Call) error {
			m, err := monitor(c)
			c.Return(goscript.Int(int64(m.Width)), goscript.Int(int64(m.Height)))
			return err
		},
		"DeviceScaleFactor": func(c *goscript.Call) error {
			m, err := monitor(c)
			c.Return(goscript.Float(m.Scale))
			return err
		},
	}
}

func intsResult(c *goscript.Call, v ...int) {
	var out [4]goscript.Value
	for i, x := range v {
		out[i] = goscript.Int(int64(x))
	}
	c.Return(out[:len(v)]...)
}

// window registers the window getters and actions, the timing
// calls and Quit.
func (r *ebitenReg) window() {
	env := r.env
	env.Type(monitorType)
	env.Doc(monitorType.Name, "The monitor the window is on, as ebiten.Monitor() returns it.")
	env.Doc(monitorType.Name+".Name", "Returns the name of the monitor.")
	env.Doc(monitorType.Name+".Size", "Returns the width and height of the monitor in device-independent pixels.")
	env.Doc(monitorType.Name+".DeviceScaleFactor", "Returns how many device pixels one device-independent pixel has on the monitor.")
	win := func(c *goscript.Call) (game.Window, error) {
		e, err := ebitenEngine(c)
		if err != nil {
			return nil, err
		}
		return e.Window(), nil
	}
	getBool := func(name, doc string, read func(w game.Window) bool) {
		r.fn(name, doc, nil, []goscript.ValueType{tBool}, func(c *goscript.Call) error {
			w, err := win(c)
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(read(w)))
			return nil
		})
	}
	getBool("IsWindowDecorated", "Reports whether the window has its frame and title bar.", game.Window.Decorated)
	getBool("IsWindowFloating", "Reports whether the window stays on top of other windows.", game.Window.Floating)
	getBool("IsWindowMaximized", "Reports whether the window is maximized.", game.Window.Maximized)
	getBool("IsWindowMinimized", "Reports whether the window is minimized.", game.Window.Minimized)
	getBool("IsFullscreen", "Reports whether the game is fullscreen.", game.Window.Fullscreen)
	getBool("IsWindowBeingClosed", "Reports whether the player is closing the window, after SetWindowClosingHandled(true).", game.Window.BeingClosed)
	getBool("IsVsyncEnabled", "Reports whether vertical sync is on.", game.Window.Vsync)
	getBool("IsRunnableOnUnfocused", "Reports whether the game keeps running while its window does not have the focus.", game.Window.RunnableOnUnfocused)

	r.fn("WindowSize", "Returns the width and height of the window in device-independent pixels.", nil, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		x, y := w.Size()
		intsResult(c, x, y)
		return nil
	})
	r.fn("WindowPosition", "Returns the position of the window on the screen in device-independent pixels.", nil, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		x, y := w.Position()
		intsResult(c, x, y)
		return nil
	})
	r.fn("WindowSizeLimits", "Returns the minimum width and height and the maximum width and height of the window; -1 means no limit.", nil, []goscript.ValueType{tInt, tInt, tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		a, b, cc, d := w.SizeLimits()
		intsResult(c, a, b, cc, d)
		return nil
	})
	r.fn("CursorMode", "Returns how the mouse cursor shows.", nil, []goscript.ValueType{cursorEnum.ValueType()}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(cursorEnum.t.Make(uint64(w.CursorMode())))
		return nil
	})
	r.fn("CursorShape", "Returns the shape of the mouse cursor.", nil, []goscript.ValueType{shapeEnum.ValueType()}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(shapeEnum.t.Make(uint64(w.CursorShape())))
		return nil
	})
	r.fn("Monitor", "Returns the monitor the window is on, with Name(), Size() and DeviceScaleFactor().", nil, []goscript.ValueType{goscript.HostValueType(monitorType)}, func(c *goscript.Call) error {
		c.Return(monitorType.Make(0))
		return nil
	})

	action := func(name, doc string, do func(w game.Window)) {
		r.fn(name, doc, nil, nil, func(c *goscript.Call) error {
			w, err := win(c)
			if err != nil {
				return err
			}
			do(w)
			return nil
		})
	}
	action("MaximizeWindow", "Maximizes the window.", game.Window.Maximize)
	action("MinimizeWindow", "Minimizes the window.", game.Window.Minimize)
	action("RestoreWindow", "Restores a maximized or minimized window to its normal size.", game.Window.Restore)
	action("RequestAttention", "Asks the system to draw the player's attention to the window, such as a bouncing icon.", game.Window.RequestAttention)

	r.fn("ActualFPS", "Returns the measured frames per second.", nil, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(w.ActualFPS()))
		return nil
	})
	r.fn("ActualTPS", "Returns the measured ticks per second.", nil, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(w.ActualTPS()))
		return nil
	})
	r.fn("TPS", "Returns the ticks per second the game runs at.", nil, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		r, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(r.TPS())))
		return nil
	})
	r.fn("Tick", "Returns the number of the current engine tick; it counts the same in replays.", nil, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		e, err := ebitenEngine(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(e.Tick())))
		return nil
	})
	// Quit is the one call Ebiten lacks: Ebiten ends a game by returning
	// ebiten.Termination from Update. Inside an editor the game cannot end
	// the process, so it does nothing there.
	r.fn("Quit", "Ends the game after this tick. It does nothing inside an editor.", nil, nil, func(c *goscript.Call) error {
		e, err := ebitenEngine(c)
		if err != nil {
			return err
		}
		if !e.InTool() {
			e.Quit()
		}
		return nil
	})
}
