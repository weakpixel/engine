package room

import (
	"errors"
	"fmt"
	"log"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/extract"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/hierarchy"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/tilemap"
	"github.com/weakpixel/engine/worldmap"
	"github.com/weakpixel/engine/xmath"
)

// Default transition timing, in seconds, for a zero Config.Out or Config.In.
const (
	DefaultOut = 0.25
	DefaultIn  = 0.25
)

// Config configures the director [Install] adds. The zero value works: rooms
// spawn with zero tilemap.SpawnOptions, exits fade through black for 0.25 s
// each way, errors are logged.
type Config struct {
	// Spawn returns the tilemap spawn options for the room id; nil uses the
	// zero options.
	Spawn func(id string) tilemap.SpawnOptions
	// OnEnter runs after every swap (and after Start, and for a teleport),
	// while the screen is still covered and before the travelers are
	// placed: per-room setup such as music, render layers or saving. It may
	// add levels to the room with SetCurrent (a GOD level loaded beside the
	// room's base level); the director waits for them to spawn and looks for the spawn
	// point in them too. The camera bounds are already set to the room's
	// maps; set CameraRig().Bounds here to replace them, and the director
	// keeps yours. For a room of a native world the engine has also applied
	// the camera blocks of the world and the room (CameraRig().Settings,
	// see game.Engine.CameraBase); change them here and the engine keeps
	// yours until its world reloads.
	OnEnter func(Entered)
	// OnLeave runs when a GoTo leaves a room for another one, while the
	// screen is covered and before the old room's levels unload: the last
	// moment to read their objects, for example to save the room's state.
	// It does not run for Start (no room yet) or a teleport inside a room.
	OnLeave func(Left)
	// OnError receives what goes wrong in a transition (an unknown room,
	// spawn, transition or action, a room that fails to load); nil logs it.
	OnError func(error)
	// Default names the transition of exits and GoTo calls that name none;
	// empty means "fade".
	Default string
	// Out and In are the default durations of covering and uncovering, in
	// seconds. Zero means DefaultOut / DefaultIn; negative means none.
	Out, In float32
	// KeepSimulating, when set, leaves StageSimulate running during
	// transitions. By default the director holds it (game.Engine.Hold), so
	// the hero cannot walk on while the screen is covered.
	KeepSimulating bool
	// NoExits keeps exits from firing (they still get their debug shapes);
	// GoTo still works. Editor builds set it, so playing a level in the
	// editor never unloads it.
	NoExits bool
	// Scene, when set, makes the director a system of that scene instead of
	// the root, and loads rooms through it (game.Scene.LoadLevelBase), so
	// popping or replacing the scene unloads the current room. The scene
	// must not have been pushed yet; the room loads need it pushed, so the
	// first GoTo comes from its OnEnter or a system. Nil: the root.
	Scene *game.Scene
}

// Entered describes a swap, for Config.OnEnter. The director also sends it
// as an event (system.EventsOf[Entered]) after OnEnter, for systems that
// react to room changes (music, a room name in the HUD).
type Entered struct {
	// From and To are the room ids ("" before the first room). They are
	// equal for a teleport inside a room.
	From, To string
	// World is the native world of the room entered, "" for a room that is
	// a level base key.
	World string
	// Spawn is the spawn name the travelers were placed on.
	Spawn string
	// Levels are the levels of the room now current (Rooms.Current).
	Levels []*game.Level
}

// Left describes a room the travelers leave, for Config.OnLeave.
type Left struct {
	// From is the room being left, To the room being entered.
	From, To string
	// Levels are the levels of the room being left; they unload right after
	// OnLeave returns.
	Levels []*game.Level
}

// Rooms is the director: it watches exits, runs transitions and swaps
// rooms. Get it from [Install]. Use it from systems and Start hooks (the
// World is single-goroutine).
type Rooms struct {
	e   *game.Engine
	w   *ecs.World
	cfg Config

	transitions map[string]Transition
	room        string
	// world is the native world key of the current room, "" when the room
	// is a level base key.
	world   string
	current []*game.Level

	exits     ecs.View2[gfx.Transform, Exit]
	spawns    ecs.View2[gfx.Transform, Spawn]
	travelers ecs.View2[gfx.Transform, Traveler]
	marks     []ecs.Entity // exits and spawns that get a debug shape this tick

	actions  map[string]input.Action
	reported map[string]bool // errors already reported once (names)

	seq seq
	run *run

	// held owns the assets of the travelers since the last swap (see
	// holdTravelerAssets).
	held *asset.Scope
	// auto is the camera bounds the last swap set; place recomputes them
	// only while the rig still has them, so bounds that OnEnter set stay.
	auto gfx.Rect
	// enteredAt is the tick of the last swap, valid when entered is set
	// (see EnteredTick).
	enteredAt uint64
	entered   bool
}

// run is the transition in progress.
type run struct {
	target, spawn string
	// world is the native world of the target room, "" for a base key.
	world   string
	tr      Transition
	frame   Frame
	next    *game.Level // the target room, once loading started
	swapped bool        // the rooms are swapped; placing waits for them to spawn
	failed  error
	release func()
}

// Install adds the director to e, in StagePost, and returns it (to
// Config.Scene instead of the root when set). It also sets the director as a
// World resource, so code that only has the World finds it with
// ecs.GetResource[Rooms]. Call it once, before the first
// Update (like Engine.AddRunner), or before Config.Scene is pushed. The director runs
// while a Tool pauses the game only to give exits and spawns their debug
// shapes; exits do not fire then.
func Install(e *game.Engine, cfg Config) *Rooms {
	w := e.World()
	r := &Rooms{
		e: e, w: w, cfg: cfg,
		transitions: map[string]Transition{},
		exits:       ecs.NewView2[gfx.Transform, Exit](w),
		spawns:      ecs.NewView2[gfx.Transform, Spawn](w),
		travelers:   ecs.NewView2[gfx.Transform, Traveler](w),
		actions:     map[string]input.Action{},
		reported:    map[string]bool{},
	}
	r.Register("fade", Fade(gfx.Black))
	r.Register("cut", Cut())
	ecs.SetResource(w, r)
	if cfg.Scene != nil {
		cfg.Scene.AddRunner(game.StagePost, "rooms", game.Wrap(r))
	} else {
		e.AddRunner(game.StagePost, "rooms", game.Wrap(r))
	}
	return r
}

// Register makes t available under name for Exit.Transition, With and
// Config.Default, replacing an earlier one of that name. "fade" and "cut"
// are registered by Install.
func (r *Rooms) Register(name string, t Transition) { r.transitions[name] = t }

// Option changes one GoTo call.
type Option func(*options)

type options struct {
	transition string
	out, in    float32
	timed      bool
	world      string
	inWorld    bool
}

// With names the transition of the GoTo call.
func With(name string) Option { return func(o *options) { o.transition = name } }

// InWorld makes the GoTo call's id a room of the native world key
// ("caves.world.json"; id "" is its default room). Without it, an id is a
// room of the current world when the current room is a world room, and a
// level base key otherwise.
func InWorld(key string) Option { return func(o *options) { o.world, o.inWorld = key, true } }

// Seconds sets the durations of covering and uncovering for the GoTo call;
// zero is instant.
func Seconds(out, in float32) Option {
	return func(o *options) { o.out, o.in, o.timed = out, in, true }
}

// Busy reports whether a transition runs. Exits do not fire and GoTo does
// nothing while it does.
func (r *Rooms) Busy() bool { return r.run != nil }

// Phase returns the phase of the running transition, or Idle.
func (r *Rooms) Phase() Phase { return r.seq.phase }

// Room returns the id of the current room ("" before the first one): a
// room id inside a native world, else a level base key.
func (r *Rooms) Room() string { return r.room }

// World returns the native world key of the current room, "" when the
// current room is a level base key or before the first room.
func (r *Rooms) World() string { return r.world }

// Current returns the levels the current room consists of: the base level
// a swap loaded, or what SetCurrent set. Leaving the room unloads them all.
func (r *Rooms) Current() []*game.Level { return r.current }

// SetCurrent makes levels the current room, with id room, for games that
// load their first room themselves (a base level plus an extra GOD level,
// say). The next swap unloads them.
func (r *Rooms) SetCurrent(room string, levels ...*game.Level) {
	r.room, r.current = room, levels
}

// Start enters the first room: it loads the level base id (LoadLevelBase), places the travelers on
// spawn and calls OnEnter, with no visual transition. Use it instead of
// loading the room yourself; it returns false while a transition runs.
func (r *Rooms) Start(id, spawn string) bool {
	return r.GoTo(id, spawn, With("cut"), Seconds(0, 0))
}

// StartWorld is Start for a room of a native world: it loads room (""
// is the world's default room) of worldKey with game.Engine.LoadRoom.
func (r *Rooms) StartWorld(worldKey, room, spawn string) bool {
	return r.GoTo(room, spawn, InWorld(worldKey), With("cut"), Seconds(0, 0))
}

// GoTo starts a transition to the room id with the travelers arriving on
// spawn. The id is a room of the current native world when the current
// room is a world room, a room of another world with [InWorld], and a level
// base key ("cave/cave") otherwise. An empty id means the current room: the
// travelers move behind the transition and nothing loads (with InWorld of
// another world it is that world's default room). It returns
// false, and does nothing, while another transition runs. Problems found
// later (an unknown room or spawn) go to Config.OnError and leave the
// travelers where they were.
func (r *Rooms) GoTo(id, spawn string, opts ...Option) bool {
	if r.run != nil {
		return false
	}
	o := options{out: r.cfg.Out, in: r.cfg.In}
	if o.out == 0 {
		o.out = DefaultOut
	}
	if o.in == 0 {
		o.in = DefaultIn
	}
	for _, opt := range opts {
		opt(&o)
	}
	world := r.world
	if o.inWorld {
		world = o.world
	}
	run := &run{target: id, spawn: spawn, world: world, tr: r.transition(o.transition)}
	to := id
	if to == "" && !run.loads(r) {
		to = r.room
	}
	run.frame = Frame{Engine: r.e, Phase: Out, From: r.room, To: to, Spawn: spawn}
	if !r.cfg.KeepSimulating {
		run.release = r.e.Hold()
	}
	r.run = run
	r.seq.start(o.out, o.in)
	r.updateFrame()
	run.tr.Begin(&run.frame)
	return true
}

// loads reports whether the transition loads a room: anything but an empty
// target in the current world (a teleport).
func (run *run) loads(r *Rooms) bool { return run.target != "" || run.world != r.world }

// transition returns the registered transition name, the default for "",
// and the default (reporting once) for an unknown name.
func (r *Rooms) transition(name string) Transition {
	def := r.cfg.Default
	if def == "" {
		def = "fade"
	}
	if name == "" {
		name = def
	}
	if t, ok := r.transitions[name]; ok {
		return t
	}
	r.reportOnce("transition "+name, fmt.Errorf("room: unknown transition %q, using %q", name, def))
	if t, ok := r.transitions[def]; ok {
		return t
	}
	return r.transitions["fade"]
}

// RunsWhilePaused makes the director run under a Tool's TickPause, where it
// only marks exits and spawns (see Install).
func (r *Rooms) RunsWhilePaused() bool { return true }

// Run marks new exits and spawns, then fires exits or advances the running
// transition.
func (r *Rooms) Run(ctx *system.Context) {
	r.markShapes()
	if r.e.ToolPaused() {
		return
	}
	if r.run == nil {
		if !r.cfg.NoExits {
			r.checkExits()
		}
		return
	}
	// Fades run on real time: a slow-motion or paused clock does not
	// stretch a room change.
	r.step(float32(r.e.Time().Unscaled.Seconds()))
}

// step advances the running transition by dt seconds.
func (r *Rooms) step(dt float32) {
	run := r.run
	// ready swaps the rooms, so it runs only in Wait.
	ready := r.seq.phase == Wait && r.ready()
	switch r.seq.tick(dt, ready) {
	case evCovered:
		r.load()
	case evSwap:
		r.arrive()
	case evDone:
		run.frame.Phase, run.frame.T, run.frame.Progress = Idle, 0, 0
		run.tr.End(&run.frame)
		if run.release != nil {
			run.release()
		}
		r.run = nil
		return
	}
	r.updateFrame()
	run.tr.Update(&run.frame)
}

// load starts loading the target room once the screen is covered.
func (r *Rooms) load() {
	run := r.run
	if !run.loads(r) {
		return
	}
	var opts tilemap.SpawnOptions
	if r.cfg.Spawn != nil {
		opts = r.cfg.Spawn(run.target)
	}
	var l *game.Level
	var err error
	switch {
	case run.world != "" && r.cfg.Scene != nil:
		l, err = r.cfg.Scene.LoadRoom(run.world, run.target, opts)
	case run.world != "":
		l, err = r.e.LoadRoom(run.world, run.target, opts)
	case r.cfg.Scene != nil:
		l, err = r.cfg.Scene.LoadLevelBase(run.target, opts)
	default:
		l, err = r.e.LoadLevelBase(run.target, opts)
	}
	if err != nil {
		run.failed = fmt.Errorf("room: GoTo %q: %w", run.name(), err)
		return
	}
	run.next = l
}

// ready reports whether the travelers can be placed, which ends Wait. It
// swaps the rooms as soon as the target room has spawned and its assets
// are done, then waits for every level of the new room (OnEnter may add
// some with SetCurrent) to spawn. A failed load ends the wait at once.
func (r *Rooms) ready() bool {
	run := r.run
	if run.failed != nil {
		return true
	}
	if !run.swapped {
		if l := run.next; l != nil {
			if l.Done() && !l.Spawned() {
				run.failed = fmt.Errorf("room: GoTo %q: %w", run.name(), errors.Join(l.Err(), errors.New("the room did not spawn")))
				return true
			}
			if !l.Spawned() || !l.Done() {
				return false
			}
		}
		r.swap()
	}
	for _, l := range r.current {
		if !l.Spawned() && !(l.Done() && l.Err() != nil) {
			return false
		}
	}
	return true
}

// swap replaces the current room with the loaded one (unless the
// transition stays in the room) and calls OnEnter.
func (r *Rooms) swap() {
	run := r.run
	run.swapped = true
	from := r.room
	if run.next != nil {
		if err := run.next.Err(); err != nil {
			r.report(fmt.Errorf("room: GoTo %q: %w", run.name(), err))
		}
		to := run.target
		if _, id := run.next.Room(); run.world != "" {
			to = id // the default room's id, for an empty target
		}
		if r.cfg.OnLeave != nil && r.room != "" {
			r.cfg.OnLeave(Left{From: r.room, To: to, Levels: r.current})
		}
		travelers := r.travelingEntities()
		r.holdTravelerAssets(travelers)
		r.moveTravelerLayers(travelers, run.next.LayerTable())
		for _, l := range r.current {
			r.detachTravelers(l)
			r.e.UnloadLevel(l)
		}
		r.room, r.world, r.current = to, run.world, []*game.Level{run.next}
		run.frame.To = to
	}
	// The bounds are set before OnEnter, so OnEnter can replace them (see
	// place).
	r.auto = r.roomBounds()
	r.e.CameraRig().Bounds = r.auto
	ev := Entered{From: from, To: r.room, World: r.world, Spawn: run.spawn, Levels: r.current}
	if r.cfg.OnEnter != nil {
		r.cfg.OnEnter(ev)
	}
	// Other systems learn of the swap from the event; Levels may grow by
	// what OnEnter added with SetCurrent, which the callback sees and the
	// event does not.
	system.EventsOf[Entered](r.w).Send(ev)
	r.enteredAt, r.entered = r.e.Tick(), true
}

// name is the target of the run for messages: the base key, or
// "<world>#<room>" for a world room.
func (run *run) name() string {
	if run.world == "" {
		return run.target
	}
	return run.world + "#" + run.target
}

// moveTravelerLayers moves the travelers' draw layers into the bands of the
// new room's world (worldmap.MoveLayers) when the world changes; a layer
// the new world does not have is reported and kept.
func (r *Rooms) moveTravelerLayers(travelers []ecs.Entity, to worldmap.LayerTable) {
	var from worldmap.LayerTable
	for _, l := range r.current {
		if t := l.LayerTable(); t.Len() > 0 {
			from = t
			break
		}
	}
	if from.Len() == 0 || to.Len() == 0 || sameTable(from, to) {
		return
	}
	for _, en := range travelers {
		if err := worldmap.MoveLayers(r.w, en, from, to); err != nil {
			r.report(fmt.Errorf("room: traveler %v: %w", en, err))
		}
	}
}

// sameTable reports whether two tables list the same ids in the same order.
func sameTable(a, b worldmap.LayerTable) bool {
	if a.Len() != b.Len() {
		return false
	}
	for i := range a.Len() {
		if a.ID(i) != b.ID(i) {
			return false
		}
	}
	return true
}

// EnteredTick returns the tick ([game.Engine.Tick]) of the last swap (also
// Start and a teleport), and false before the first one. Code that polls
// instead of reading the [Entered] event compares it with the current tick.
func (r *Rooms) EnteredTick() (tick uint64, ok bool) { return r.enteredAt, r.entered }

// arrive ends Wait: it places the travelers, or reports why the transition
// failed (the old room stays as it was).
func (r *Rooms) arrive() {
	run := r.run
	if run.failed != nil {
		if run.next != nil && !run.swapped {
			r.e.UnloadLevel(run.next)
		}
		r.report(run.failed)
		return
	}
	r.place(run.spawn)
}

// detachTravelers drops the travelers from l's objects, together with
// every object attached below a traveler (the parts of a traveler's
// prefab, a lamp attached to the hero), so UnloadLevel keeps them.
func (r *Rooms) detachTravelers(l *game.Level) {
	objs := l.Objects()
	kept := make([]god.Object, 0, len(objs))
	for _, o := range objs {
		if !r.travels(o.Entity) {
			kept = append(kept, o)
		}
	}
	if len(kept) != len(objs) {
		l.SetObjects(kept)
	}
}

// travelingEntities lists the travelers and the objects of the current
// room attached below one.
func (r *Rooms) travelingEntities() []ecs.Entity {
	var out []ecs.Entity
	for en := range r.travelers.Each() {
		out = append(out, en)
	}
	for _, l := range r.current {
		for _, o := range l.Objects() {
			if !ecs.HasComp[Traveler](r.w, o.Entity) && r.travels(o.Entity) {
				out = append(out, o.Entity)
			}
		}
	}
	return out
}

// maxParentDepth bounds the walk up a hierarchy chain, so a cycle (which
// hierarchy.CheckCycles reports) cannot hang the swap.
const maxParentDepth = 64

// travels reports whether en is a traveler or attached, through
// hierarchy.Parent links, to one.
func (r *Rooms) travels(en ecs.Entity) bool {
	for range maxParentDepth {
		if !r.w.IsAlive(en) {
			return false
		}
		if ecs.HasComp[Traveler](r.w, en) {
			return true
		}
		p := ecs.GetCompOrNil[hierarchy.Parent](r.w, en)
		if p == nil {
			return false
		}
		en = p.Entity
	}
	return false
}

// place moves every traveler onto the spawn point name and the camera with
// them.
func (r *Rooms) place(name string) {
	pos, ok := r.findSpawn(name)
	if !ok {
		r.report(fmt.Errorf("room: room %q has no spawn %q", r.room, name))
		return
	}
	for _, c := range r.travelers.Each() {
		t, _ := c.Unpack()
		t.Teleport(pos)
	}
	rig := r.e.CameraRig()
	if rig.Bounds == r.auto {
		// Nobody changed the bounds the swap set: include the levels
		// OnEnter added, which have spawned by now.
		rig.Bounds = r.roomBounds()
	}
	rig.Snap()
}

// roomBounds is the union of the current room's map rectangles, zero
// (no bounds) for a room without maps or before they spawned.
func (r *Rooms) roomBounds() gfx.Rect {
	var bounds gfx.Rect
	for _, l := range r.current {
		bounds = union(bounds, l.Bounds())
	}
	return bounds
}

// findSpawn looks for a SpawnPoint named name, then for a Tiled object of
// that name in the current room's maps.
func (r *Rooms) findSpawn(name string) (gfx.Vec2, bool) {
	for _, c := range r.spawns.Each() {
		t, s := c.Unpack()
		if s.Name == name {
			return t.Pos, true
		}
	}
	maps := r.e.Stores().Maps()
	for _, l := range r.current {
		for _, lm := range l.Maps() {
			if layer, o, ok := maps.Get(lm.Map).Tiled.FindObject(name); ok {
				return tilemap.ObjectPos(layer, o, lm.Pos), true
			}
		}
	}
	return gfx.Vec2{}, false
}

// union is the smallest rect holding a and b; a zero rect is empty.
func union(a, b gfx.Rect) gfx.Rect {
	if a == (gfx.Rect{}) {
		return b
	}
	if b == (gfx.Rect{}) {
		return a
	}
	return gfx.Rect{
		Min: gfx.Vec2{X: min(a.Min.X, b.Min.X), Y: min(a.Min.Y, b.Min.Y)},
		Max: gfx.Vec2{X: max(a.Max.X, b.Max.X), Y: max(a.Max.Y, b.Max.Y)},
	}
}

// updateFrame refreshes the frame of the running transition from the
// sequence and the first traveler.
func (r *Rooms) updateFrame() {
	f := &r.run.frame
	f.Phase = r.seq.phase
	f.T = r.seq.progress()
	f.Progress = xmath.EaseInOutSine(f.T)
	screen := ecs.GetResource[extract.Screen](r.w).Size
	f.Focus = gfx.Vec2{X: float32(screen.X) / 2, Y: float32(screen.Y) / 2}
	for _, c := range r.travelers.Each() {
		t, _ := c.Unpack()
		f.Focus = r.e.Camera().WorldToScreen(t.Pos, screen)
		break
	}
}

// report sends err to Config.OnError, or logs it.
func (r *Rooms) report(err error) {
	if r.cfg.OnError != nil {
		r.cfg.OnError(err)
		return
	}
	log.Print(err)
}

// reportOnce reports err the first time key is seen.
func (r *Rooms) reportOnce(key string, err error) {
	if !r.reported[key] {
		r.reported[key] = true
		r.report(err)
	}
}
