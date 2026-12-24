package scriptgame

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
)

func loadSource(t *testing.T, main string) (*Game, error) {
	t.Helper()
	return Load("game.gs", []byte("package main\n\n"+main))
}

func TestMainRecordsWindowSetters(t *testing.T) {
	g, err := loadSource(t, `
func main() {
	engine.Title("first")
	ebiten.SetWindowTitle("second")
	ebiten.SetWindowSize(800, 450)
	ebiten.SetWindowPosition(10, 20)
	ebiten.SetWindowPosition(30, 40)
	ebiten.SetFullscreen(true)
	ebiten.SetCursorMode(ebiten.CursorModeHidden)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	engine.StartWorld("start.world.json", "", "")
}`)
	if err != nil {
		t.Fatal(err)
	}
	if g.Title() != "second" {
		t.Errorf("Title = %q: the later call wins", g.Title())
	}
	if w, h := g.WindowSize(); w != 800 || h != 450 {
		t.Errorf("WindowSize = %dx%d", w, h)
	}
	win := game.NewMemoryWindow(1, 1)
	g.ApplyWindow(win, nil)
	if win.X != 30 || win.Y != 40 || !win.IsFullscreen || win.Cursor != game.CursorHidden || win.Resizing != game.ResizingEnabled {
		t.Errorf("window = %+v", *win)
	}
	if win.Title != "" || win.Width != 1 {
		t.Error("the title and the size are applied by the runtime from Title and WindowSize, not by ApplyWindow")
	}
}

func TestApplyWindowSkipsWhatDidNotChange(t *testing.T) {
	const tmpl = `
func main() {
	ebiten.SetWindowPosition(10, 20)
	ebiten.SetFullscreen(%s)
	engine.StartWorld("start.world.json", "", "")
}`
	first, err := loadSource(t, strings.Replace(tmpl, "%s", "false", 1))
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadSource(t, strings.Replace(tmpl, "%s", "true", 1))
	if err != nil {
		t.Fatal(err)
	}
	win := game.NewMemoryWindow(1, 1)
	win.SetPosition(99, 99) // the player moved the window after the first start
	second.ApplyWindow(win, first)
	if win.X != 99 || win.Y != 99 {
		t.Errorf("a restart moved the window to %d,%d: the unchanged setter must be skipped", win.X, win.Y)
	}
	if !win.IsFullscreen {
		t.Error("the changed setter must be applied")
	}
}

func TestMainRejectsCallsThatNeedARunningGame(t *testing.T) {
	for _, call := range []string{
		`ebiten.IsKeyPressed(ebiten.KeySpace)`,
		`ebiten.WindowSize()`,
		`ebiten.Quit()`,
		`ebiten.MaximizeWindow()`,
	} {
		_, err := loadSource(t, "func main() {\n\t"+call+"\n\tengine.StartWorld(\"x.world.json\", \"\", \"\")\n}")
		if err == nil || !strings.Contains(err.Error(), "not available in main") {
			t.Errorf("%s: error = %v, want one saying it is not available in main", call, err)
		}
	}
}

func TestMainImportsNamespacesUnderAliases(t *testing.T) {
	g, err := loadSource(t, `import (
	e "engine"
	eb "ebiten"
)

func main() {
	eb.SetWindowTitle("aliased")
	e.StartWorld("start.world.json", "", "")
}`)
	if err != nil {
		t.Fatal(err)
	}
	if world, _ := g.FirstWorld(); g.Title() != "aliased" || world != "start.world.json" {
		t.Errorf("title %q, first world %q", g.Title(), world)
	}
}
