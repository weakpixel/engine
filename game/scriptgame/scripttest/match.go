package scripttest

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/internal/headless"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

const (
	// defaultTPS is the tick rate of a game that sets none, so that the rate
	// another game of the process chose does not stay.
	defaultTPS = 60
	// maxLoadPasses bounds how long the package of the tests may take to
	// load. Assets load inside an update, so a few passes are enough.
	maxLoadPasses = 1000
	// maxStartTicks is how long t.Start waits for the first room: 10 seconds
	// at 60 ticks per second.
	maxStartTicks = 600
)

// errStopped ends the script call of a test that failed, was skipped or
// starts again. Scripts cannot catch it, and it is never shown: what happened
// is in the T.
var errStopped = errors.New("the test has ended")

// match is one game made for one test.
type match struct {
	r      *runner
	pkg    string
	game   *scriptgame.Game
	engine *game.Engine
	rt     *script.Runtime
	// tType and playerType are the types of t and t.Player(i).
	tType, playerType *goscript.Type

	log output
	tps int

	input controls
	ticks int
	// start is the room of StartWorld when the game was made for it.
	start scriptgame.Start
	// restart is the room to make the game again for.
	restart *scriptgame.Start
	started bool // Start or StartWorld was called

	// parts are the results of the t.RunNew parts that ran in earlier games
	// of this test, one list per call, and nextPart counts the calls in this
	// game. ran is the result of the part that ran in this game: the test
	// then runs again, in a new game, for the next one.
	parts    [][]Result
	nextPart int
	ran      []Result

	// top is the running test function. current is the innermost test that runs, which gets the errors of the
	// game; nil while the package loads, when they go to loadErrs.
	top      *testT
	current  *testT
	loadErrs []error
	results  []Result
	restore  func() // gives the standard log its output back
}

// newMatch makes the game g with nothing running yet.
func newMatch(r *runner, g *scriptgame.Game, pkg string, start scriptgame.Start) (*match, error) {
	m := &match{r: r, pkg: pkg, game: g, start: start}
	m.captureLog()
	cfg := game.Config{}
	if r.o.Config != nil {
		cfg = r.o.Config(cfg)
	}
	cfg, err := g.Config(cfg, r.o.Assets)
	if err != nil {
		m.restore()
		return nil, err
	}
	if cfg.TPS == 0 {
		cfg.TPS = defaultTPS
	}
	m.tps = cfg.TPS
	cfg.OnAssetError = m.gameError
	cfg.Input.OnError = m.gameError
	cfg.Input.Source = nil
	cfg.NoTextures = true
	cfg, src := headless.Config(cfg)
	m.engine = game.New(cfg)
	m.input = newControls(m.engine.Input(), src)
	g.OnError(m.gameError)
	m.rt = g.Setup(m.engine, m.scriptConfig(pkg))
	if r.o.Setup != nil {
		r.o.Setup(m.engine)
	}
	return m, nil
}

// captureLog sends the standard log into m.log until close.
func (m *match) captureLog() {
	w, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	log.SetOutput(&m.log)
	log.SetFlags(0)
	log.SetPrefix("")
	m.restore = func() {
		log.SetOutput(w)
		log.SetFlags(flags)
		log.SetPrefix(prefix)
	}
}

func (m *match) close() {
	m.engine.Close()
	m.rt.Close()
	m.tType.Release()
	m.playerType.Release()
	m.restore()
}

// load loads the package of the tests with what it imports. No tick runs.
func (m *match) load() error {
	e := m.engine
	lib := e.Library()
	scope := e.Assets().NewScope("tests")
	load := lib.HoldPackage(scope, library.PackageOf(m.pkg+"/x"))
	ready := func() bool { return load.Mounted() }
	if err := m.pump(ready); err != nil {
		return err
	}
	if err := m.rt.LoadTests(); err != nil {
		return err
	}
	return m.pump(m.rt.TestsReady)
}

// pump loads assets until ready.
func (m *match) pump(ready func() bool) error {
	for range maxLoadPasses {
		m.engine.Library().Update()
		m.engine.Assets().Update()
		done := ready()
		if len(m.loadErrs) > 0 {
			return errors.Join(m.loadErrs...)
		}
		if done {
			return nil
		}
	}
	return fmt.Errorf("the tests of %s did not load", m.pkg)
}

// run calls the test function and returns its result, then those of its
// subtests.
func (m *match) run(f testFunc) []Result {
	if f.name == "" {
		return []Result{{Package: m.pkg, Status: Failed, Problems: []Problem{{Message: "the tests do not compile"}}}}
	}
	t := &testT{m: m, res: Result{Package: m.pkg, Test: f.name, Key: f.key, Line: f.line}}
	m.top = t
	m.call(t, func() error { return m.rt.CallFunc(m.pkg, f.name, goscript.HostValue(m.tType, &hand{testT: t})) })
	t.res.Log, t.res.Ticks = m.log.String(), m.ticks
	return append([]Result{t.res}, m.results...)
}

// call runs the code of test t, which fn starts, and completes its result.
func (m *match) call(t *testT, fn func() error) {
	outer := m.current
	m.current = t
	err := guard(fn)
	m.current = outer
	var script *goscript.RuntimeError
	switch {
	case err == nil:
	case !t.stopped:
		t.res.Problems = append(t.res.Problems, problemOf(err))
	case t.failedCheck && errors.As(err, &script):
		// The check knew its own place only; the trace has the callers.
		t.res.Problems[len(t.res.Problems)-1].Callers = callers(script)
	}
	if !t.stopped {
		t.checkExpected()
	}
	switch {
	case len(t.res.Problems) > 0 || t.failedSub:
		t.res.Status = Failed
	case t.skipped:
		t.res.Status = Skipped
	default:
		t.res.Status = Passed
	}
}

// guard turns a panic of the engine into an error, so that one test does not
// end the run.
func guard(fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	return fn()
}

// gameError receives the errors of the game: of its scripts, assets, rooms
// and bindings. One that the test does not expect fails and ends it.
func (m *match) gameError(err error) {
	t := m.current
	switch {
	case t == nil:
		m.loadErrs = append(m.loadErrs, err)
	case t.stopped || t.expected(err):
	default:
		t.res.Problems = append(t.res.Problems, problemsOf(err)...)
		t.stopped = true
	}
}

// step runs n ticks, or fewer when the test ends in one.
func (m *match) step(t *testT, n int) error {
	err := m.rt.Outside(func() {
		for range n {
			m.input.beforeTick()
			if err := m.engine.Update(); err != nil {
				m.gameError(err)
			}
			m.ticks++
			m.input.afterTick()
			if t.stopped {
				return
			}
		}
	})
	if err == nil && t.stopped {
		return errStopped
	}
	return err
}

// rooms returns the game's room director.
func (m *match) rooms() *room.Rooms { return ecs.GetResource[room.Rooms](m.engine.World()) }

// startGame opens start, or the game's own first room when it is zero, and
// runs ticks until the room is there.
func (m *match) startGame(t *testT, start scriptgame.Start) error {
	if m.started {
		return errors.New("the game has already started: a test calls t.Start or t.StartWorld once")
	}
	if m.ticks > 0 {
		return errors.New("the game already ran ticks: call t.Start or t.StartWorld before t.Step")
	}
	direct := start.World != ""
	if direct && m.start != start && m.game.AsksDirectRun() {
		m.restart = &start
		t.stopped = true
		return errStopped
	}
	m.started = true
	if direct {
		m.game.StartIn(m.engine, start)
	} else {
		m.game.Start(m.engine)
		if world, _ := m.game.FirstWorld(); world == "" {
			return m.step(t, 1)
		}
	}
	for range maxStartTicks {
		if err := m.step(t, 1); err != nil {
			return err
		}
		if r := m.rooms(); r.Current() != nil && r.Current().Spawned() && !r.Busy() {
			return nil
		}
	}
	return fmt.Errorf("the first room is not there after %d ticks", maxStartTicks)
}

// object returns the object id of the current room, or the one that came with
// a traveler from another room and is in the current one now.
func (m *match) object(id string) (goscript.Value, error) {
	r := m.rooms().Current()
	if r == nil || !r.Spawned() {
		return goscript.Value{}, fmt.Errorf("no object %q: no room is open", id)
	}
	for _, o := range r.Objects() {
		if o.ID != id {
			continue
		}
		if !m.engine.World().IsAlive(o.Entity) {
			return goscript.Value{}, fmt.Errorf("object %q was in room %s but is gone", id, r.ID())
		}
		return m.rt.EntityValue(o.Entity), nil
	}
	came := slices.DeleteFunc(m.engine.TakenObjects(id), func(en ecs.Entity) bool { return m.rooms().Of(en) != r })
	switch len(came) {
	case 0:
	case 1:
		return m.rt.EntityValue(came[0]), nil
	default:
		return goscript.Value{}, fmt.Errorf("%d objects %q came to room %s from other rooms: give them different ids", len(came), id, r.ID())
	}
	return goscript.Value{}, fmt.Errorf("room %s has no object %q; it has %s", r.ID(), id, someIDs(r))
}

// someIDs lists the first objects of r, to show what an id looks like.
func someIDs(r *game.Room) string {
	const most = 10
	var ids []string
	for _, o := range r.Objects() {
		if o.ID == "" {
			continue
		}
		if len(ids) == most {
			ids = append(ids, "...")
			break
		}
		ids = append(ids, o.ID)
	}
	if len(ids) == 0 {
		return "none with an id"
	}
	return strings.Join(ids, ", ")
}

// controls are the keys and sticks a test holds, in the input source of its
// game.
type controls struct {
	router *input.Router
	src    *input.ManualSource
	empty  input.Frame // nothing is down
	// held are the actions and keys that are down until released; pressed
	// those of the next tick only.
	held    []held
	pressed []held
	ticked  bool
}

// held is one action or key with the controls that are down for it.
type held struct {
	player int
	name   string // the action, or "key " and the key
	values []input.ControlValue
}

// newControls connects a gamepad for every player.
func newControls(r *input.Router, src *input.ManualSource) controls {
	for i := range min(r.Players(), input.MaxPads) {
		src.Changes.Connected = append(src.Changes.Connected, input.DeviceInfo{ID: padOf(i), Name: fmt.Sprintf("Test gamepad %d", i+1)})
	}
	return controls{router: r, src: src, empty: src.Frame}
}

// padOf is the gamepad of player i.
func padOf(i int) input.DeviceID { return input.FirstPadDevice + input.DeviceID(i) }

func (c *controls) beforeTick() {
	c.src.Frame = c.empty
	for i := range min(c.router.Players(), input.MaxPads) {
		c.src.Frame.Connect(padOf(i))
	}
	for _, list := range [][]held{c.held, c.pressed} {
		for _, h := range list {
			for _, cv := range h.values {
				c.src.Frame.Move(cv, padOf(h.player))
			}
		}
	}
}

func (c *controls) afterTick() {
	c.pressed = c.pressed[:0]
	c.ticked = true
}

// player returns player i with a device to play with.
func (c *controls) player(i int) *input.Player {
	p := c.router.Player(i)
	if len(p.Devices()) == 0 && i < input.MaxPads {
		p.Assign(padOf(i))
	}
	return p
}

// action returns the controls that give action name of a player its value.
func (c *controls) action(player int, name string, x, y float32) (held, error) {
	if !c.ticked {
		return held{}, errors.New("no tick has run yet, so the controls are not there: call t.Start or t.Step first")
	}
	a, err := c.lookup(name)
	if err != nil {
		return held{}, err
	}
	values, err := c.player(player).ControlsFor(a, x, y)
	return held{player: player, name: name, values: values}, err
}

func (c *controls) lookup(name string) (input.Action, error) {
	a, ok := c.router.Actions().Lookup(name)
	if !ok {
		return 0, fmt.Errorf("the game has no action %q", name)
	}
	return a, nil
}

func (c *controls) release(player int, name string) {
	kept := c.held[:0]
	for _, h := range c.held {
		if h.player != player || h.name != name {
			kept = append(kept, h)
		}
	}
	c.held = kept
}
