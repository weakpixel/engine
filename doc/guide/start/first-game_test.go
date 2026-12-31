// Package start_test plays the game of first-game.md and checks that the
// page shows the files that run.
package start_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/xmath"
)

// project holds the finished files of the tutorial.
const project = "first-game"

// namedBlock matches a fenced block of the page whose introduction ends
// with the file it belongs to: "`assets/start/gem.gs`:".
var namedBlock = regexp.MustCompile("(?ms)`([\\w./-]+)`:\n\n```(?:go|json)\n(.*?)^```$")

// block matches every go and json block.
var block = regexp.MustCompile("(?ms)^```(?:go|json)\n")

// TestPageShowsProject checks that each go and json block of the page
// stands, line for line, in the project file the text names before it.
func TestPageShowsProject(t *testing.T) {
	page, err := os.ReadFile("first-game.md")
	if err != nil {
		t.Fatal(err)
	}
	named := namedBlock.FindAllSubmatch(page, -1)
	if all := block.FindAll(page, -1); len(named) != len(all) || len(all) == 0 {
		t.Errorf("%d of %d blocks name their file; end the text before a block with `path`:", len(named), len(all))
	}
	shown := map[string]bool{}
	for _, m := range named {
		name := string(m[1])
		shown[name] = true
		file, err := os.ReadFile(filepath.Join(project, name))
		if err != nil {
			t.Error(err)
			continue
		}
		if !strings.Contains(trimLines(string(file)), trimLines(string(m[2]))) {
			t.Errorf("a block of %s is not in the project file:\n%s", name, m[2])
		}
	}
	err = filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, _ := filepath.Rel(project, path)
		if name == "game.json" {
			return nil // as wpix new writes it: the page only describes it
		}
		if !shown[filepath.ToSlash(name)] {
			t.Errorf("the page never shows %s", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// trimLines drops the indentation of every line and the blank lines around
// the text, so an excerpt matches at any depth.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// assets returns the project's assets with the placeholder image that
// wpix new writes.
func assets(t *testing.T) fs.FS {
	t.Helper()
	files := fstest.MapFS{}
	root := os.DirFS(filepath.Join(project, "assets"))
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, path)
		files[path] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	files["global/sprites/player.png"] = &fstest.MapFile{Data: buf.Bytes()}
	return files
}

// player drives the finished game by its keys.
type player struct {
	t     *testing.T
	e     *game.Engine
	keys  *input.ManualSource
	rooms *room.Rooms
}

// start runs the project until its first room is up. Every asset and script
// error fails the test.
func start(t *testing.T) *player {
	t.Helper()
	src, err := scriptgame.ReadSource(os.DirFS(project))
	if err != nil {
		t.Fatal(err)
	}
	g, err := scriptgame.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	fail := func(err error) { t.Error(err) }
	cfg, err := g.Config(game.Config{OnAssetError: fail}, assets(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg, keys := gametest.Config(cfg)
	e := game.New(cfg)
	t.Cleanup(e.Close)
	g.Setup(e, script.Config{OnError: fail})
	g.Start(e)
	p := &player{t: t, e: e, keys: keys, rooms: ecs.GetResource[room.Rooms](e.World())}
	p.arrive("start")
	return p
}

// arrive waits until the room id is the current one and its transition is
// over.
func (p *player) arrive(id string) {
	p.t.Helper()
	gametest.StepUntil(p.t, p.e, 300, "room "+id, func() bool { return p.rooms.Room() == id && !p.rooms.Busy() })
	gametest.Step(p.t, p.e, 2)
}

// hero returns the position of the hero.
func (p *player) hero() xmath.Vec2 {
	p.t.Helper()
	for e := range ecs.NewView2[gfx.Transform, room.Traveler](p.e.World()).Each() {
		return ecs.GetComp[gfx.Transform](p.e.World(), e).Pos
	}
	p.t.Fatal("no hero")
	return xmath.Vec2{}
}

// put moves the hero, as a shortcut for walking there.
func (p *player) put(x, y float32) {
	p.t.Helper()
	for e := range ecs.NewView2[gfx.Transform, room.Traveler](p.e.World()).Each() {
		ecs.GetComp[gfx.Transform](p.e.World(), e).Pos = xmath.Vec2{X: x, Y: y}
	}
	gametest.Step(p.t, p.e, 3)
}

// text reports whether a label shows s.
func (p *player) text(s string) bool {
	for _, l := range ecs.NewView1[gfx.Label](p.e.World()).Each() {
		if l.Text == s {
			return true
		}
	}
	return false
}

func (p *player) wantText(s string) {
	p.t.Helper()
	if !p.text(s) {
		p.t.Errorf("no label shows %q", s)
	}
}

func TestWalk(t *testing.T) {
	p := start(t)
	from := p.hero()
	p.keys.Frame.Keys.Set(input.KeyD)
	gametest.Step(t, p.e, 30)
	if d := p.hero().X - from.X; d < 25 || d > 35 {
		t.Errorf("walked %v units in half a second, want about 30", d)
	}
	p.keys.Frame.Keys.Set(input.KeyShiftLeft)
	from = p.hero()
	gametest.Step(t, p.e, 30)
	if d := p.hero().X - from.X; d < 55 || d > 65 {
		t.Errorf("ran %v units in half a second, want about 60", d)
	}
	p.keys.Frame.Keys = input.Frame{}.Keys
	p.put(-50, 96)
	if x := p.hero().X; x != 8 {
		t.Errorf("the hero left the room: x = %v", x)
	}
}

// TestPlayThrough collects the gems, goes through the door and starts over.
func TestPlayThrough(t *testing.T) {
	p := start(t)
	p.wantText("Gems 0 of 3")
	p.put(300, 96)
	if gametest.Step(t, p.e, 60); p.rooms.Room() != "start" {
		t.Fatal("the door opened without the gems")
	}
	for _, at := range []xmath.Vec2{{X: 100, Y: 40}, {X: 160, Y: 150}, {X: 226, Y: 40}} {
		p.put(at.X, at.Y)
	}
	p.wantText("Gems 3 of 3")
	p.put(300, 96)
	p.arrive("end")
	p.wantText("You made it! Press Enter to play again.")

	p.keys.Frame.Keys.Set(input.KeyEnter)
	p.arrive("start")
	p.wantText("Gems 0 of 3")
}

// TestGuard walks into the guard and lands on the spawn point.
func TestGuard(t *testing.T) {
	p := start(t)
	p.put(190, 100)
	gametest.StepUntil(t, p.e, 300, "the guard touches the hero", p.rooms.Busy)
	p.arrive("start")
	if got := p.hero(); got != (xmath.Vec2{X: 40, Y: 96}) {
		t.Errorf("the hero is at %v, want the spawn point", got)
	}
}
