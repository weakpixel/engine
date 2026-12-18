package game

import "github.com/hajimehoshi/ebiten/v2"

// ebitenWindow is the [Window] of the real Ebiten window, the default of an
// engine without a Tool. Every call is the Ebiten function of the same name;
// the modes convert by value because the constants have the same order.
type ebitenWindow struct{}

func (ebitenWindow) SetTitle(title string)        { ebiten.SetWindowTitle(title) }
func (ebitenWindow) SetSize(width, height int)    { ebiten.SetWindowSize(width, height) }
func (ebitenWindow) Size() (int, int)             { return ebiten.WindowSize() }
func (ebitenWindow) SetPosition(x, y int)         { ebiten.SetWindowPosition(x, y) }
func (ebitenWindow) Position() (int, int)         { return ebiten.WindowPosition() }
func (ebitenWindow) SetSizeLimits(a, b, c, d int) { ebiten.SetWindowSizeLimits(a, b, c, d) }
func (ebitenWindow) SizeLimits() (int, int, int, int) {
	return ebiten.WindowSizeLimits()
}
func (ebitenWindow) SetResizingMode(m ResizingMode) {
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeType(m))
}
func (ebitenWindow) SetDecorated(on bool)       { ebiten.SetWindowDecorated(on) }
func (ebitenWindow) Decorated() bool            { return ebiten.IsWindowDecorated() }
func (ebitenWindow) SetFloating(on bool)        { ebiten.SetWindowFloating(on) }
func (ebitenWindow) Floating() bool             { return ebiten.IsWindowFloating() }
func (ebitenWindow) Maximize()                  { ebiten.MaximizeWindow() }
func (ebitenWindow) Minimize()                  { ebiten.MinimizeWindow() }
func (ebitenWindow) Restore()                   { ebiten.RestoreWindow() }
func (ebitenWindow) Maximized() bool            { return ebiten.IsWindowMaximized() }
func (ebitenWindow) Minimized() bool            { return ebiten.IsWindowMinimized() }
func (ebitenWindow) SetFullscreen(on bool)      { ebiten.SetFullscreen(on) }
func (ebitenWindow) Fullscreen() bool           { return ebiten.IsFullscreen() }
func (ebitenWindow) SetClosingHandled(on bool)  { ebiten.SetWindowClosingHandled(on) }
func (ebitenWindow) BeingClosed() bool          { return ebiten.IsWindowBeingClosed() }
func (ebitenWindow) RequestAttention()          { ebiten.RequestAttention() }
func (ebitenWindow) SetCursorMode(m CursorMode) { ebiten.SetCursorMode(ebiten.CursorModeType(m)) }
func (ebitenWindow) CursorMode() CursorMode     { return CursorMode(ebiten.CursorMode()) }
func (ebitenWindow) SetCursorShape(s CursorShape) {
	ebiten.SetCursorShape(ebiten.CursorShapeType(s))
}
func (ebitenWindow) CursorShape() CursorShape { return CursorShape(ebiten.CursorShape()) }
func (ebitenWindow) SetVsync(on bool)         { ebiten.SetVsyncEnabled(on) }
func (ebitenWindow) Vsync() bool              { return ebiten.IsVsyncEnabled() }
func (ebitenWindow) SetRunnableOnUnfocused(on bool) {
	ebiten.SetRunnableOnUnfocused(on)
}
func (ebitenWindow) RunnableOnUnfocused() bool { return ebiten.IsRunnableOnUnfocused() }
func (ebitenWindow) ActualFPS() float64        { return ebiten.ActualFPS() }
func (ebitenWindow) ActualTPS() float64        { return ebiten.ActualTPS() }

func (ebitenWindow) Monitor() MonitorInfo {
	m := ebiten.Monitor()
	if m == nil {
		return MonitorInfo{Scale: 1}
	}
	w, h := m.Size()
	return MonitorInfo{Name: m.Name(), Width: w, Height: h, Scale: m.DeviceScaleFactor()}
}
