package scriptgame

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
)

// DefaultBudget bounds the loop iterations and calls of main (see
// goscript.Options.Budget): a description has no reason to loop long.
const DefaultBudget = 100_000

// GameFile is the name of the script that describes a game.
const GameFile = "game.gs"

// PackageMain is the package clause of game.gs.
const PackageMain = "main"

// Default settings of a game whose main leaves them out.
const (
	DefaultTitle        = "Weakpixel game"
	DefaultWindowWidth  = 1280
	DefaultWindowHeight = 720
	DefaultWidth        = 320
	DefaultHeight       = 180
)

// Game is what a game.gs main and the settings of a game.json described: window, resolution, input
// actions, the systems to add and their order, scenes and the first room.
// Load makes it; it is read-only afterwards and can configure any number
// of engines (the command makes a new one when game.gs changes).
type Game struct {
	title         string
	winW, winH    int
	width, height int
	integerScale  bool
	pixelSnap     string // one of gameconfig.PixelSnaps, "" for off
	tps           int
	zoom          float32
	background    gfx.Color
	hasBackground bool
	startup       bool
	actions       []action
	bindings      string
	players       int
	window        []script.WindowOp // the window setters of ebiten.* main called, one per kind, last call wins
	mappings      []string          // input mappings every player starts with
	// steps are the root systems, in the order of the calls.
	steps  []func(*game.Engine)
	scenes []*sceneDesc
	// first is the first room engine.StartWorld or game.json named.
	first Start
	// chosen is the room of Source.Start, the zero Start without one.
	chosen Start
	// post are the effects over the finished picture, from game.json.
	post []game.PostEffect
	// transitions are the shader transitions of game.json, then those
	// engine.Transition named, in the order of the calls; the director
	// registers them when installed.
	transitions []transitionDesc
	// tests keeps the files of the game's tests in the library.
	tests bool
	// asksDirect is set when main called engine.DirectRun.
	asksDirect bool
	// onError receives the problems of the rooms and the speech system; nil
	// logs them.
	onError func(error)
}

// transitionDesc is a room transition drawn by a post shader. out and in are
// its seconds, negative for those of the director's config.
type transitionDesc struct {
	name, shader string
	out, in      float32
}

// Start is a room of a native world a game opens with.
type Start struct {
	// World is the asset key of the world, "" for no start.
	World string
	// Room is the room's id, "" for the world's default room.
	Room string
	// Spawn is the spawn point the travelers arrive on, "" for none.
	Spawn string
}

// Source is what a script game is loaded from.
type Source struct {
	// Name names the text of game.gs in messages, such as its path.
	Name string
	// Text is the text of game.gs.
	Text []byte
	// ConfigName names the text of game.json in messages.
	ConfigName string
	// Config is the text of game.json, nil for a game without the file. A
	// setting has one home: one that main makes too is an error.
	Config []byte
	// Start, when its World is set, opens the game in that room instead of
	// the one the game names, which it then need not do: a direct run. The
	// startup screen stays away (room.Rooms.StartDirect).
	Start Start
	// Tests keeps the game's tests (library.TestFile) among its assets, for a
	// level editor and for the program that runs them. A Start in a world of
	// the tests does too.
	Tests bool
	// Direct makes engine.DirectRun() true without a Start, for a level
	// editor, which opens the room itself.
	Direct bool
}

// ReadSource reads the files of the script game at the root of fsys: game.gs
// and, when there is one, game.json. Their names in messages are the plain
// file names.
func ReadSource(fsys fs.FS) (Source, error) {
	text, err := fs.ReadFile(fsys, GameFile)
	if err != nil {
		return Source{}, err
	}
	config, err := fs.ReadFile(fsys, gameconfig.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		config, err = nil, nil
	}
	return Source{Name: GameFile, Text: text, ConfigName: gameconfig.FileName, Config: config}, err
}

// direct is what engine.DirectRun returns.
func (s Source) direct() bool { return s.Direct || s.Start.World != "" }

// action is one input action main declared.
type action struct {
	name, doc string
	kind      input.Kind
}

// sceneDesc is a scene main described: its name, options and systems.
type sceneDesc struct {
	name  string
	opts  game.SceneOptions
	steps []func(*game.Scene)
}

// Title is the window title (DefaultTitle when main set none).
func (g *Game) Title() string { return g.title }

// WindowSize is the size of the window in device-independent pixels.
func (g *Game) WindowSize() (width, height int) { return g.winW, g.winH }

// ApplyWindow sets the title and the size of the window w and performs the
// window setters game.gs's main called (ebiten.SetWindowPosition,
// SetFullscreen, SetCursorMode ...) on it. prev is the description that was
// running before a restart, or nil at the start: what is the same in prev is
// skipped, so a restart leaves a window the player moved or resized alone.
// The level editor does not call it.
func (g *Game) ApplyWindow(w game.Window, prev *Game) {
	if prev == nil || prev.title != g.title {
		w.SetTitle(g.title)
	}
	if prev == nil || prev.winW != g.winW || prev.winH != g.winH {
		w.SetSize(g.winW, g.winH)
	}
	for _, op := range g.window {
		if prev != nil && slices.Contains(prev.window, op) {
			continue
		}
		op.Apply(w)
	}
}

// FirstWorld is the world key and room id of the game's first room (room ""
// is the world's default room).
func (g *Game) FirstWorld() (world, room string) { return g.first.World, g.first.Room }

// FirstRoomPath is [Game.FirstWorld] as one path, "<world>#<room>", without
// the "#" part for the world's default room and "" without a first world: the
// document an editor opens at start.
func (g *Game) FirstRoomPath() string {
	world, room := g.FirstWorld()
	if room == "" {
		return world
	}
	return world + "#" + room
}

// Load takes the settings of game.json, compiles the text of game.gs and
// runs its main to get the description. The file must start with package main
// and define func main(); it sees only the engine namespace and the value
// constructors vec2, rgb and rgba, so it cannot read the world or import
// libraries. Errors carry name:line:col; those of the compiler come
// together. A host call main makes with a bad argument stops main there
// with its position, and the problems only the whole description shows
// (no first room, say) are reported together after it, with every setting
// that main makes and game.json has too.
func Load(src Source) (*Game, error) {
	name := src.Name
	d := newDescriber(src)
	configErr := d.readConfig(src)
	prog, err := goscript.Compile(name, src.Text, d.env())
	if err := errors.Join(append(problems(configErr), problems(err)...)...); err != nil {
		return nil, err
	}
	if prog.Package() != PackageMain {
		return nil, fmt.Errorf("%s: package %s: game.gs starts with package %s", name, prog.Package(), PackageMain)
	}
	vm := goscript.New(goscript.Options{Output: io.Discard, Budget: DefaultBudget})
	mod, err := vm.Load(prog)
	if err != nil {
		return nil, err
	}
	main := mod.Func("main")
	if main == nil {
		return nil, fmt.Errorf("%s: game.gs needs a func main(): it describes the game", name)
	}
	if _, err := main.Call(nil, nil); err != nil {
		return nil, errors.Join(append(d.conflicts, err)...)
	}
	if err := d.finish(name); err != nil {
		return nil, err
	}
	return d.g, nil
}

// problems returns the errors that err joins, err alone, or nothing for nil,
// so that joining them again keeps one flat list.
func problems(err error) []error {
	if err == nil {
		return nil
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

// finish checks the description as a whole and fills in the defaults.
func (d *describer) finish(name string) error {
	errs := d.conflicts
	if d.g.first.World == "" && d.g.chosen.World == "" {
		errs = append(errs, fmt.Errorf("%s: the game needs a first room: call engine.StartWorld(world, room, spawn) in main or set \"start\" in %s", name, gameconfig.FileName))
	}
	if err := d.checkDefaultTransition(); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	g := d.g
	d.addDefaultBehaviors()
	if !d.rooms {
		// main has no settings for the rooms: the defaults.
		d.addRooms(roomConfig{})
	}
	if g.title == "" {
		g.title = DefaultTitle
	}
	if g.winW == 0 {
		g.winW, g.winH = DefaultWindowWidth, DefaultWindowHeight
	}
	if g.width == 0 {
		g.width, g.height = DefaultWidth, DefaultHeight
	}
	return nil
}

// addDefaultBehaviors adds the root's behaviors runner when main did not call
// engine.Behaviors: in the stage of "scripts.objects" in game.json, else in
// StageSimulate; "none" adds nothing. It comes after every step of main, so
// the behaviors see what the systems and the collision of their stage did in
// the same tick, as a call at the end of main would place them.
func (d *describer) addDefaultBehaviors() {
	if d.behaviors {
		return
	}
	stage, run := game.StageSimulate, true
	if name := d.config.Scripts.Objects; name != nil {
		stage, run = behaviorStage(*name)
	}
	if run {
		d.g.steps = append(d.g.steps, func(e *game.Engine) { e.AddRunner(stage, "behaviors", script.Behaviors()) })
	}
}
