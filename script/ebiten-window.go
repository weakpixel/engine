package script

import (
	"fmt"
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
	{"SetWindowTitle", []goscript.ValueType{tString}, func(c *goscript.Call) (WindowOp, error) {
		s, err := c.String(0)
		return WindowOp{Kind: WindowTitle, S: s}, err
	}},
	{"SetWindowSize", []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) (WindowOp, error) {
		op, err := intsOp(WindowSize, 2)(c)
		if err == nil && (op.N[0] <= 0 || op.N[1] <= 0) {
			err = fmt.Errorf("size %dx%d: want a positive size", op.N[0], op.N[1])
		}
		return op, err
	}},
	{"SetWindowPosition", []goscript.ValueType{tInt, tInt}, intsOp(WindowPosition, 2)},
	{"SetWindowSizeLimits", []goscript.ValueType{tInt, tInt, tInt, tInt}, intsOp(WindowSizeLimits, 4)},
	{"SetWindowResizingMode", []goscript.ValueType{resizingEnum.ValueType()}, enumOp(WindowResizing, resizingEnum)},
	{"SetWindowDecorated", []goscript.ValueType{tBool}, boolOp(WindowDecorated)},
	{"SetWindowFloating", []goscript.ValueType{tBool}, boolOp(WindowFloating)},
	{"SetFullscreen", []goscript.ValueType{tBool}, boolOp(WindowFullscreen)},
	{"SetWindowClosingHandled", []goscript.ValueType{tBool}, boolOp(WindowClosingHandled)},
	{"SetCursorMode", []goscript.ValueType{cursorEnum.ValueType()}, enumOp(WindowCursorMode, cursorEnum)},
	{"SetCursorShape", []goscript.ValueType{shapeEnum.ValueType()}, enumOp(WindowCursorShape, shapeEnum)},
	{"SetVsyncEnabled", []goscript.ValueType{tBool}, boolOp(WindowVsync)},
	{"SetRunnableOnUnfocused", []goscript.ValueType{tBool}, boolOp(WindowRunUnfocused)},
}

// AddEbitenSetup registers what game.gs's main and a running script share:
// the constants of the ebiten namespace and the window setters. A setter
// makes a [WindowOp] and hands it to sink: the running game applies it at
// once, game.gs's main records it (see package scriptgame).
func AddEbitenSetup(env *goscript.Env, sink func(c *goscript.Call, op WindowOp) error) {
	addEbitenConsts(env)
	for _, s := range windowSetters {
		ebitenFunc(env, s.name, s.params, nil, func(c *goscript.Call) error {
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
		reg := &ebitenReg{env: goscript.NewEnv(), names: &ebitenNames}
		reg.window()
		reg.input()
	})
	return ebitenNames
}

var (
	ebitenNamesOnce sync.Once
	ebitenNames     []string
)

// ebitenReg registers the calls that need a running game on env. With names
// set it also collects what it registers, for [EbitenRuntimeFuncs].
type ebitenReg struct {
	env   *goscript.Env
	names *[]string
}

// fn registers a call that needs the running game.
func (r *ebitenReg) fn(name string, params, results []goscript.ValueType, fn func(c *goscript.Call) error) {
	ebitenFunc(r.env, name, params, results, fn)
	if r.names != nil {
		*r.names = append(*r.names, name)
	}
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
	win := func(c *goscript.Call) (game.Window, error) {
		e, err := ebitenEngine(c)
		if err != nil {
			return nil, err
		}
		return e.Window(), nil
	}
	getBool := func(name string, read func(w game.Window) bool) {
		r.fn(name, nil, []goscript.ValueType{tBool}, func(c *goscript.Call) error {
			w, err := win(c)
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(read(w)))
			return nil
		})
	}
	getBool("IsWindowDecorated", game.Window.Decorated)
	getBool("IsWindowFloating", game.Window.Floating)
	getBool("IsWindowMaximized", game.Window.Maximized)
	getBool("IsWindowMinimized", game.Window.Minimized)
	getBool("IsFullscreen", game.Window.Fullscreen)
	getBool("IsWindowBeingClosed", game.Window.BeingClosed)
	getBool("IsVsyncEnabled", game.Window.Vsync)
	getBool("IsRunnableOnUnfocused", game.Window.RunnableOnUnfocused)

	r.fn("WindowSize", nil, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		x, y := w.Size()
		intsResult(c, x, y)
		return nil
	})
	r.fn("WindowPosition", nil, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		x, y := w.Position()
		intsResult(c, x, y)
		return nil
	})
	r.fn("WindowSizeLimits", nil, []goscript.ValueType{tInt, tInt, tInt, tInt}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		a, b, cc, d := w.SizeLimits()
		intsResult(c, a, b, cc, d)
		return nil
	})
	r.fn("CursorMode", nil, []goscript.ValueType{cursorEnum.ValueType()}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(cursorEnum.t.Make(uint64(w.CursorMode())))
		return nil
	})
	r.fn("CursorShape", nil, []goscript.ValueType{shapeEnum.ValueType()}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(shapeEnum.t.Make(uint64(w.CursorShape())))
		return nil
	})
	r.fn("Monitor", nil, []goscript.ValueType{goscript.HostValueType(monitorType)}, func(c *goscript.Call) error {
		c.Return(monitorType.Make(0))
		return nil
	})

	action := func(name string, do func(w game.Window)) {
		r.fn(name, nil, nil, func(c *goscript.Call) error {
			w, err := win(c)
			if err != nil {
				return err
			}
			do(w)
			return nil
		})
	}
	action("MaximizeWindow", game.Window.Maximize)
	action("MinimizeWindow", game.Window.Minimize)
	action("RestoreWindow", game.Window.Restore)
	action("RequestAttention", game.Window.RequestAttention)

	r.fn("ActualFPS", nil, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(w.ActualFPS()))
		return nil
	})
	r.fn("ActualTPS", nil, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		w, err := win(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(w.ActualTPS()))
		return nil
	})
	r.fn("TPS", nil, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		r, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(r.TPS())))
		return nil
	})
	r.fn("Tick", nil, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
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
	r.fn("Quit", nil, nil, func(c *goscript.Call) error {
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
