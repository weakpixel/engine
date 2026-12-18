package game

// CursorMode is how the mouse cursor behaves over the window.
type CursorMode uint8

// Cursor modes, in the order of Ebiten's CursorModeType.
const (
	// CursorVisible shows the cursor (the default).
	CursorVisible CursorMode = iota
	// CursorHidden hides it while it is over the window.
	CursorHidden
	// CursorCaptured hides it and keeps it inside the window, reporting
	// movement without a limit.
	CursorCaptured
)

// CursorShape is the picture of the mouse cursor.
type CursorShape uint8

// Cursor shapes, in the order of Ebiten's CursorShapeType.
const (
	CursorShapeDefault CursorShape = iota
	CursorShapeText
	CursorShapeCrosshair
	CursorShapePointer
	CursorShapeEWResize
	CursorShapeNSResize
	CursorShapeNESWResize
	CursorShapeNWSEResize
	CursorShapeMove
	CursorShapeNotAllowed
)

// ResizingMode says who may resize the window.
type ResizingMode uint8

// Resizing modes, in the order of Ebiten's WindowResizingModeType.
const (
	// ResizingDisabled lets nobody resize the window (the default).
	ResizingDisabled ResizingMode = iota
	// ResizingOnlyFullscreen allows only the fullscreen toggle.
	ResizingOnlyFullscreen
	// ResizingEnabled lets the user resize the window.
	ResizingEnabled
)

// MonitorInfo describes the monitor the window is on.
type MonitorInfo struct {
	Name string
	// Width and Height are the size in device-independent pixels.
	Width, Height int
	// Scale is the device scale factor (2 on a HiDPI display).
	Scale float64
}

// Window is the game window: what scripts and the runtime change through
// the ebiten namespace. The Engine owns one ([Engine.Window], set with
// [Config.Window]); the default is Ebiten's window, or a [MemoryWindow]
// when a [Tool] is attached, so an editor never moves, resizes or closes
// its own window for the game inside it. Sizes and positions are in
// device-independent pixels. Like the World it is used from the game
// goroutine only.
type Window interface {
	SetTitle(title string)
	SetSize(width, height int)
	Size() (width, height int)
	SetPosition(x, y int)
	Position() (x, y int)
	// SetSizeLimits limits the size a user can resize to; a negative value
	// means no limit.
	SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight int)
	SizeLimits() (minWidth, minHeight, maxWidth, maxHeight int)
	SetResizingMode(mode ResizingMode)
	SetDecorated(on bool)
	Decorated() bool
	// SetFloating keeps the window above the others.
	SetFloating(on bool)
	Floating() bool
	Maximize()
	Minimize()
	// Restore undoes Maximize and Minimize.
	Restore()
	Maximized() bool
	Minimized() bool
	SetFullscreen(on bool)
	Fullscreen() bool
	// SetClosingHandled makes a click on the close button no longer end the
	// game: BeingClosed turns true instead and the game decides.
	SetClosingHandled(on bool)
	BeingClosed() bool
	// RequestAttention asks the system to draw the user's attention to the
	// window (a flashing taskbar icon).
	RequestAttention()
	SetCursorMode(mode CursorMode)
	CursorMode() CursorMode
	SetCursorShape(shape CursorShape)
	CursorShape() CursorShape
	SetVsync(on bool)
	Vsync() bool
	SetRunnableOnUnfocused(on bool)
	RunnableOnUnfocused() bool
	Monitor() MonitorInfo
	// ActualFPS and ActualTPS are the measured frame and tick rates.
	ActualFPS() float64
	ActualTPS() float64
}

// MemoryWindow is a [Window] that only remembers what was set: the default
// of an engine with a [Tool], and the one headless tests use
// ([NewMemoryWindow], gametest.Config). Maximize, Minimize and Restore set
// the flags the getters return. Its fields are readable by tests.
type MemoryWindow struct {
	Title                  string
	Width, Height          int
	X, Y                   int
	MinW, MinH, MaxW, MaxH int
	Resizing               ResizingMode
	NoDecoration           bool
	Float                  bool
	IsMaximized            bool
	IsMinimized            bool
	IsFullscreen           bool
	ClosingHandled         bool
	Closing                bool // set by a test to simulate a click on the close button
	Attention              int  // the number of RequestAttention calls
	Cursor                 CursorMode
	Shape                  CursorShape
	NoVsync                bool
	RunUnfocused           bool
	Mon                    MonitorInfo
	FPS, TPS               float64
}

// NewMemoryWindow returns a MemoryWindow of the given size, decorated, with
// vsync on, no size limits and a 1920x1080 monitor.
func NewMemoryWindow(width, height int) *MemoryWindow {
	return &MemoryWindow{
		Width: width, Height: height,
		MinW: -1, MinH: -1, MaxW: -1, MaxH: -1,
		Mon: MonitorInfo{Name: "memory", Width: 1920, Height: 1080, Scale: 1},
	}
}

func (w *MemoryWindow) SetTitle(title string)     { w.Title = title }
func (w *MemoryWindow) SetSize(width, height int) { w.Width, w.Height = width, height }
func (w *MemoryWindow) Size() (int, int)          { return w.Width, w.Height }
func (w *MemoryWindow) SetPosition(x, y int)      { w.X, w.Y = x, y }
func (w *MemoryWindow) Position() (int, int)      { return w.X, w.Y }
func (w *MemoryWindow) SetSizeLimits(minW, minH, maxW, maxH int) {
	w.MinW, w.MinH, w.MaxW, w.MaxH = minW, minH, maxW, maxH
}
func (w *MemoryWindow) SizeLimits() (int, int, int, int) { return w.MinW, w.MinH, w.MaxW, w.MaxH }
func (w *MemoryWindow) SetResizingMode(m ResizingMode)   { w.Resizing = m }
func (w *MemoryWindow) SetDecorated(on bool)             { w.NoDecoration = !on }
func (w *MemoryWindow) Decorated() bool                  { return !w.NoDecoration }
func (w *MemoryWindow) SetFloating(on bool)              { w.Float = on }
func (w *MemoryWindow) Floating() bool                   { return w.Float }
func (w *MemoryWindow) Maximize()                        { w.IsMaximized, w.IsMinimized = true, false }
func (w *MemoryWindow) Minimize()                        { w.IsMinimized, w.IsMaximized = true, false }
func (w *MemoryWindow) Restore()                         { w.IsMaximized, w.IsMinimized = false, false }
func (w *MemoryWindow) Maximized() bool                  { return w.IsMaximized }
func (w *MemoryWindow) Minimized() bool                  { return w.IsMinimized }
func (w *MemoryWindow) SetFullscreen(on bool)            { w.IsFullscreen = on }
func (w *MemoryWindow) Fullscreen() bool                 { return w.IsFullscreen }
func (w *MemoryWindow) SetClosingHandled(on bool)        { w.ClosingHandled = on }
func (w *MemoryWindow) BeingClosed() bool                { return w.Closing }
func (w *MemoryWindow) RequestAttention()                { w.Attention++ }
func (w *MemoryWindow) SetCursorMode(m CursorMode)       { w.Cursor = m }
func (w *MemoryWindow) CursorMode() CursorMode           { return w.Cursor }
func (w *MemoryWindow) SetCursorShape(s CursorShape)     { w.Shape = s }
func (w *MemoryWindow) CursorShape() CursorShape         { return w.Shape }
func (w *MemoryWindow) SetVsync(on bool)                 { w.NoVsync = !on }
func (w *MemoryWindow) Vsync() bool                      { return !w.NoVsync }
func (w *MemoryWindow) SetRunnableOnUnfocused(on bool)   { w.RunUnfocused = on }
func (w *MemoryWindow) RunnableOnUnfocused() bool        { return w.RunUnfocused }
func (w *MemoryWindow) Monitor() MonitorInfo             { return w.Mon }
func (w *MemoryWindow) ActualFPS() float64               { return w.FPS }
func (w *MemoryWindow) ActualTPS() float64               { return w.TPS }

// Window returns the game window ([Config.Window]).
func (e *Engine) Window() Window { return e.window }

// InTool reports whether a [Tool] is attached: the game runs inside an
// editor, which owns the window and the process.
func (e *Engine) InTool() bool { return e.cfg.Tool != nil }
