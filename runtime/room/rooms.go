package room

import (
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/tilemap"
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
	// placed: per-room setup such as music, render layers or saving. The
	// camera bounds are already set to the room's rectangle; set
	// CameraRig().Bounds here to replace them, and the director keeps
	// yours. The engine has also applied the camera blocks of the world and
	// the room (CameraRig().Settings, see game.Engine.CameraBase); change
	// them here and the engine keeps yours until its world reloads.
	//
	// With open borders it also runs when a traveler walks into the next
	// room (Entered.Scrolled): then nothing is covered, nothing is placed
	// and the game runs on.
	OnEnter func(Entered)
	// OnLeave runs when a GoTo leaves a room for another one, while the
	// screen is covered, and with open borders when a traveler walks into
	// the next room. The room may stay loaded: save its state in OnUnload.
	// It does not run for Start (no room yet) or a teleport inside a room.
	OnLeave func(Left)
	// OnLoad runs once for every room the director loads, after its objects
	// spawned and before OnEnter: the place to bring back saved state. With
	// open borders a room loads before the travelers reach it, and maybe
	// they never do.
	OnLoad func(*game.Room)
	// OnUnload runs right before the director unloads a room, also one that
	// was never entered: the last moment to read its objects, for example to
	// save the room's state. The travelers are out of the room's objects by
	// then. It does not run when the game closes or Scene is popped.
	OnUnload func(*game.Room)
	// OnError receives what goes wrong in a transition (an unknown room,
	// spawn, transition or action, a room that fails to load); nil logs it.
	OnError func(error)
	// Default names the transition of exits and GoTo calls that name none;
	// empty means "fade".
	Default string
	// Out and In are the durations of covering and uncovering, in seconds,
	// for transitions without their own (Rooms.RegisterTimed). Zero means
	// DefaultOut / DefaultIn; negative means none.
	Out, In float32
	// OnEnterWorld runs when the game enters a world: the first one, another
	// one, or the same again (Rooms.RestartWorld). The room entered is the
	// current one, nothing of the world before is left, and the screen is
	// covered. The Enter of the world's script runs right after it, then the
	// travelers are looked for and OnEnter runs. Spawn what belongs to the
	// world here, with game.Scene.Own or a Context's Spawn, and it goes with
	// the world.
	OnEnterWorld func(WorldEntered)
	// OnLeaveWorld runs when the game leaves a world, after OnLeave and before
	// the Leave of the world's script, while everything of the world still
	// lives and its layers are installed. Only save data here: when the next
	// room then fails to spawn, the game stays in the world. It does not run
	// when the game closes.
	OnLeaveWorld func(WorldLeft)
	// Slide is how long, in seconds, the view slides into the next room at
	// a border with "borders": "slide". Zero means DefaultSlide; negative
	// means none, so the view jumps there.
	Slide float32
	// EffectEase is how long, in seconds, the layer effects take to change
	// to the next room's at an open border (game.Engine.EaseRoomEffects).
	// Zero means DefaultEffectEase; negative means none, so they change at
	// once. At a border that slides they take as long as the slide.
	EffectEase float32
	// KeepSimulating, when set, leaves StageSimulate running during
	// transitions and slides. By default the director holds it (game.Engine.Hold), so
	// the hero cannot walk on while the screen is covered.
	KeepSimulating bool
	// NoExits keeps exits from firing (they still get their debug shapes)
	// and closes every border, so no other room loads; GoTo still works.
	// In an editor build it keeps Play inside the open room (PlayFrom).
	NoExits bool
	// Scene, when set, makes the director a system of that scene instead of
	// the root, and loads rooms through it (game.Scene.LoadRoom), so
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
	// World is the key of the world of the room entered.
	World string
	// Spawn is the spawn name the travelers were placed on.
	Spawn string
	// Room is the room now current (Rooms.Current).
	Room *game.Room
	// Scrolled is set when a traveler walked in across an open border,
	// without a transition.
	Scrolled bool
}

// Left describes a room the travelers leave, for Config.OnLeave. The
// director also sends it as an event (system.EventsOf[Left]) after OnLeave;
// Room may be unloaded by the time a system reads it.
type Left struct {
	// From is the room being left, To the room being entered.
	From, To string
	// Room is the room being left, still loaded while OnLeave runs.
	Room *game.Room
	// Scrolled is set when a traveler walked out across an open border.
	Scrolled bool
}

// Rooms is the director: it watches exits, runs transitions and swaps
// rooms. Get it from [Install]. Use it from systems and Start hooks (the
// World is single-goroutine).
type Rooms struct {
	e   *game.Engine
	w   *ecs.World
	cfg Config

	transitions registry
	room        string
	// world is the world key of the current room.
	world   string
	current *game.Room
	// scroll is the state of open borders: the rooms loaded beside the
	// current one.
	scroll scroll

	exits     ecs.View2[gfx.Transform, Exit]
	spawns    ecs.View2[gfx.Transform, Spawn]
	travelers ecs.View2[gfx.Transform, Traveler]
	targets   ecs.View1[camera.Target]
	marks     []ecs.Entity // exits and spawns that get a debug shape this tick

	actions  map[string]input.Action
	reported map[string]bool // errors already reported once (names)

	seq seq
	run *run

	// carried are the objects taken out of the rooms they came from because
	// they hang on a traveler.
	carried []ecs.Entity

	// held owns the assets of the travelers since the last swap (see
	// holdTravelerAssets).
	held *asset.Scope
	// enteredAt is the tick of the last swap, valid when entered is set
	// (see EnteredTick); scrolled is its Entered.Scrolled.
	enteredAt uint64
	entered   bool
	scrolled  bool
	// script is the script of the current world, as it was when the world was
	// entered.
	script string
	// anyRoom is set while a level editor plays the room it has open
	// (PlayFrom), which may be one the hero is not placed in.
	anyRoom bool

	// The last Entered and Left and how many there were (see LastEntered).
	lastEntered     Entered
	lastLeft        Left
	entries, exited uint64
	// beforeLeave are the functions of BeforeLeave.
	beforeLeave []func(Left)

	memory memory
}

// run is the transition in progress.
type run struct {
	target, spawn string
	// world is the world key of the target room.
	world string
	tr    Transition
	frame Frame
	next  *game.Room // the target room, once loading started
	// loaded is set when next was loaded as a neighbor before the run.
	loaded bool
	// cameraAtSwap is set when next spawned with KeepCamera only so that it
	// takes the camera at the swap (see loadRoom).
	cameraAtSwap bool
	swapped      bool // the rooms are swapped
	placed       bool // the travelers are placed; the rooms around them load
	failed       error
	release      func()
	// from is the room the run left, set at the swap.
	from string
	// entered is set once OnEnter ran for the target room.
	entered bool

	// fromWorld is the world the run left, "" for the first one.
	fromWorld string
	// enters is set when the run enters a world: another one, the first one,
	// or the current one again (RestartWorld).
	enters bool
	// left is set once the old world was left for next.
	left bool
	// search is the room that findHero looks for travelers in, nil for none.
	search *game.Room
	// newcomer is set when the travelers came with the world entered: its
	// script spawned them, or they were found in its default room. They
	// arrive on a spawn point also when the run names none.
	newcomer bool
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
		exits:     ecs.NewView2[gfx.Transform, Exit](w),
		spawns:    ecs.NewView2[gfx.Transform, Spawn](w),
		travelers: ecs.NewView2[gfx.Transform, Traveler](w),
		targets:   ecs.NewView1[camera.Target](w),
		actions:   map[string]input.Action{},
		reported:  map[string]bool{},
	}
	r.Register("fade", Fade(gfx.Black))
	// A cut shows nothing, so time to cover would only hold the game still.
	r.RegisterTimed("cut", Cut(), 0, 0)
	ecs.SetResource(w, r)
	if cfg.Scene != nil {
		cfg.Scene.AddRunner(game.StagePost, "rooms", game.Wrap(r))
	} else {
		e.AddRunner(game.StagePost, "rooms", game.Wrap(r))
	}
	return r
}

// Option changes one GoTo call.
type Option func(*options)

type options struct {
	transition string
	out, in    float32
	timed      bool
	world      string
	inWorld    bool
	restart    bool
}

// With names the transition of the GoTo call.
func With(name string) Option { return func(o *options) { o.transition = name } }

// InWorld makes the GoTo call's id a room of the world key
// ("caves/caves.world.json"; id "" is its default room). Without it, an id is
// a room of the current world. Another world than the current one is entered
// anew: see [Rooms.GoTo].
func InWorld(key string) Option { return func(o *options) { o.world, o.inWorld = key, true } }

// Seconds sets the durations of covering and uncovering for the GoTo call;
// zero is instant. Without it the transition's own count
// ([Rooms.RegisterTimed]), then Config.Out and Config.In.
func Seconds(out, in float32) Option {
	return func(o *options) { o.out, o.in, o.timed = out, in, true }
}

// Busy reports whether a transition runs or the view slides into the next
// room. Exits do not fire and GoTo does nothing while it does.
func (r *Rooms) Busy() bool { return r.run != nil || r.scroll.slide != nil }

// Phase returns the phase of the running transition, or Idle.
func (r *Rooms) Phase() Phase { return r.seq.phase }

// Room returns the id of the current room, "" before the first one.
func (r *Rooms) Room() string { return r.room }

// World returns the world key of the current room, "" before the first one.
func (r *Rooms) World() string { return r.world }

// Current returns the current room, nil before the first one. The next
// swap unloads it, unless the new room connects to it by open borders.
func (r *Rooms) Current() *game.Room { return r.current }

// Start enters the first room: it loads room ("" is the world's default
// room) of the world world ("forest/forest.world.json") with
// game.Engine.LoadRoom, places the travelers on spawn and calls OnEnter, with
// no visual transition. Use it instead of loading the room yourself; it
// returns false while a transition runs.
func (r *Rooms) Start(world, room, spawn string) bool {
	return r.GoTo(room, spawn, InWorld(world), With("cut"), Seconds(0, 0))
}

// GoTo starts a transition to the room id with the travelers arriving on
// spawn. The id is a room of the current world, or of another one with
// [InWorld], which the first room needs. An empty spawn leaves the travelers
// where they are (a menu room has none). An empty id means the current room: the
// travelers move behind the transition and nothing loads (with InWorld of
// another world it is that world's default room). It returns
// false, and does nothing, while another transition runs. Problems found
// later (an unknown room or spawn) go to Config.OnError and leave the
// travelers where they were.
//
// A room of another world starts that world empty. Everything of the old
// world is deleted: its rooms, its travelers, and what the director's scene
// spawned while the world was current (game.Engine.BeginWorld). Then the new
// world's script spawns what is in it. Without a traveler after that, the one
// placed in the world's default room comes into the room entered. Scenes above
// the director's scene, such as a pause menu, close when the change starts.
func (r *Rooms) GoTo(id, spawn string, opts ...Option) bool {
	if r.Busy() {
		return false
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	tr := r.transition(o.transition)
	if !o.timed {
		o.out, o.in = r.seconds(tr)
	}
	world := r.world
	if o.inWorld {
		world = o.world
	}
	run := &run{target: id, spawn: spawn, world: world, tr: tr.Transition, fromWorld: r.world, enters: o.restart || world != r.world}
	if run.enters && r.world != "" {
		r.closeScenes()
	}
	to := id
	if to == "" && !run.loads() {
		to = r.room
	}
	run.frame = Frame{Engine: r.e, Phase: Out, From: r.room, To: to, Spawn: spawn}
	r.releaseLate()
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
func (run *run) loads() bool { return run.target != "" || run.enters }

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
		if r.sliding() {
			return
		}
		if !r.cfg.NoExits {
			r.checkExits()
		}
		if r.run == nil {
			r.scrollRooms()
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
	if !run.loads() {
		return
	}
	if run.world == "" {
		run.failed = fmt.Errorf("room: GoTo %q: no current world: enter the first room with Start", run.target)
		return
	}
	if l := r.neighbor(run.world, run.target); l != nil && !run.enters {
		l.Hurry()
		run.next, run.loaded = l, true
		return
	}
	if r.current != nil && !run.enters && run.target == r.room {
		// The room is loaded again while it still stands, so its travelers
		// must be out of it before the new one spawns.
		r.takeTravelers(r.current)
		// The new one starts as the old one is now.
		r.save(r.current)
	}
	l, err := r.loadRoom(run.world, run.target, asTarget)
	if err != nil {
		run.failed = fmt.Errorf("room: GoTo %q: %w", run.name(), err)
		return
	}
	run.next = l
}

// loadPurpose is what the director loads a room for.
type loadPurpose int

const (
	// asTarget is the room a transition goes to.
	asTarget loadPurpose = iota
	// asNeighbor loads next to the current room: it must leave the camera
	// alone, and it takes its time, because the game goes on.
	asNeighbor
	// toSearch loads only to take the travelers out of it (findHero).
	toSearch
)

// loadRoom starts loading a room for purpose.
func (r *Rooms) loadRoom(world, id string, purpose loadPurpose) (*game.Room, error) {
	beside := purpose != asTarget
	var opts tilemap.SpawnOptions
	if r.cfg.Spawn != nil {
		opts = r.cfg.Spawn(id)
	}
	if !beside && !opts.KeepCamera && r.e.AutoRoomCamera() {
		// The target takes the camera at the swap, not when it spawns: until
		// the swap every frame must show the old room, and a shader
		// transition keeps the last of them as the old room's still. A room
		// can spawn ticks before the swap in spite of opts.Complete, while an
		// asset finishes that is only found at the spawn.
		opts.KeepCamera = true
		r.run.cameraAtSwap = true
	}
	opts.KeepCamera = opts.KeepCamera || beside
	if purpose == asTarget && r.run.enters {
		opts.Fresh = true
		opts.BeforeSpawn = r.leaveWorld
	}
	// Its effect values show from the swap, or once the hero walks in.
	opts.KeepEffects = true
	// A restarted world is as in its file. Its memory goes at the swap, since
	// the old rooms stay when the load fails.
	if restart := purpose == asTarget && r.run.enters && world == r.world; !restart {
		opts.Saved = func(room string) map[string]tilemap.SavedObject { return r.memory.saved(world, room) }
	}
	opts.Gradual = opts.Gradual || beside
	// The target spawns with its assets loaded, so in the tick of the swap: a
	// frame before it would show both rooms, and the layers and effects of
	// the new room's world over the old room.
	// A room to search spawns complete too, so it unloads in the same tick and
	// no frame shows it.
	opts.Complete = opts.Complete || purpose != asNeighbor
	if r.cfg.Scene != nil {
		return r.cfg.Scene.LoadRoom(world, id, opts)
	}
	return r.e.LoadRoom(world, id, opts)
}

// ready reports whether the screen can uncover, which ends Wait. It swaps
// the rooms as soon as the target room has spawned and its assets are done.
// With open borders it then places the travelers and waits for the rooms
// that show around them. A failed load ends the wait at once.
func (r *Rooms) ready() bool {
	run := r.run
	if run.failed != nil {
		return true
	}
	if run.placed {
		return r.settled()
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
		r.findHero()
	}
	if !run.entered {
		if r.searching() {
			return false
		}
		run.entered = true
		r.enterRoom()
	}
	if r.scrolls() {
		r.place(run.spawn)
		run.placed = true
		// Set before the camera's next tick, so it snaps to the right view.
		r.followReach(0)
		return false
	}
	return true
}

// swap replaces the current room with the loaded one, unless the transition
// stays in the room. At a world change it also ends the old world and enters
// the new one (world.go).
func (r *Rooms) swap() {
	run := r.run
	run.swapped = true
	run.from = r.room
	if run.next == nil {
		if r.current != nil {
			r.e.CameraRig().Bounds = r.current.Bounds()
		}
		return
	}
	if err := run.next.Err(); err != nil {
		r.report(fmt.Errorf("room: GoTo %q: %w", run.name(), err))
	}
	to := run.next.ID() // the default room's id, for an empty target
	if run.enters {
		r.changeWorld(run.next)
	} else {
		if to == r.room && run.next != r.current {
			r.stopSaving(r.current) // the new one has its state already
		}
		r.adopt(run.next)
		if r.room != "" {
			r.leave(Left{From: r.room, To: to, Room: r.current})
		}
		r.unloadApartFrom(run.next)
	}
	r.room, r.world, r.current = to, run.world, run.next
	run.frame.To = to
	if (run.loaded || run.cameraAtSwap) && r.e.AutoRoomCamera() {
		r.e.ApplyRoomCamera(r.current)
	}
	r.e.ApplyRoomEffects(r.current)
	// Set before the hooks of the world and the room, so they can replace them.
	r.e.CameraRig().Bounds = r.current.Bounds()
	if run.enters {
		r.enterWorld()
	}
}

// enterRoom calls OnEnter for the room the travelers arrive in.
func (r *Rooms) enterRoom() {
	run := r.run
	r.clearReach()
	r.syncBackdrops()
	r.enter(Entered{From: run.from, To: r.room, World: r.world, Spawn: run.spawn, Room: r.current})
}

// enter reports a room that became the current one.
func (r *Rooms) enter(ev Entered) {
	if r.cfg.OnEnter != nil {
		r.cfg.OnEnter(ev)
	}
	system.EventsOf[Entered](r.w).Send(ev)
	r.enteredAt, r.entered, r.scrolled = r.e.Tick(), true, ev.Scrolled
	r.lastEntered = ev
	r.entries++
}

// leave reports the current room, about to be left.
func (r *Rooms) leave(ev Left) {
	if r.cfg.OnLeave != nil {
		r.cfg.OnLeave(ev)
	}
	for _, f := range r.beforeLeave {
		f(ev)
	}
	system.EventsOf[Left](r.w).Send(ev)
	r.lastLeft = ev
	r.exited++
}

// BeforeLeave adds f to the functions that run when a room is left, right
// after Config.OnLeave: the room is still the current one and its objects
// still live, also when a transition is about to unload it. It is for engine
// packages that tell the room's objects, as the script behaviors do; a game
// has Config.OnLeave. f must not start a transition.
func (r *Rooms) BeforeLeave(f func(Left)) { r.beforeLeave = append(r.beforeLeave, f) }

// LastEntered returns the last [Entered] and how many there were, 0 before
// the first one. A system of StageSimulate compares the count with the one it
// saw last: the event itself can be gone when a transition stops holding the
// stage.
func (r *Rooms) LastEntered() (ev Entered, n uint64) { return r.lastEntered, r.entries }

// LastLeft is LastEntered for [Left].
func (r *Rooms) LastLeft() (ev Left, n uint64) { return r.lastLeft, r.exited }

// name is the target of the run for messages: "<world>#<room>".
func (run *run) name() string { return run.world + "#" + run.target }

// EnteredTick returns the tick ([game.Engine.Tick]) of the last swap (also
// Start, a teleport and a scroll into the next room), and false before the first one. Code that polls
// instead of reading the [Entered] event compares it with the current tick.
func (r *Rooms) EnteredTick() (tick uint64, ok bool) { return r.enteredAt, r.entered }

// Scrolled reports whether the travelers came into the current room across
// an open border, without a transition.
func (r *Rooms) Scrolled() bool { return r.scrolled }

// arrive ends Wait: it places the travelers, or reports why the transition
// failed (the old room stays as it was).
func (r *Rooms) arrive() {
	run := r.run
	if run.failed != nil {
		if run.next != nil && !run.swapped {
			r.discard(run.next)
		}
		r.report(run.failed)
		return
	}
	if !run.placed {
		r.place(run.spawn)
	}
}

// takeTravelers takes the travelers out of l's objects, together with
// every object attached below a traveler (the parts of a traveler's
// prefab, a lamp attached to the hero), so UnloadRoom keeps them and l does
// not spawn them again while the traveler lives.
func (r *Rooms) takeTravelers(l *game.Room) {
	taken := map[ecs.Entity][]ecs.Entity{} // by traveler
	for _, o := range l.Objects() {
		if t, ok := r.travelerOf(o.Entity); ok {
			taken[t] = append(taken[t], o.Entity)
			if o.Entity != t {
				r.carried = append(r.carried, o.Entity)
			}
		}
	}
	for t, ents := range taken {
		l.TakeObjects(t, ents...)
		r.e.AddWorldObjects(ents...) // no room deletes them anymore
		for _, en := range ents {
			delete(r.scroll.roomOf, en)
		}
	}
}

// travelingEntities lists the travelers and the objects attached below one:
// those of the loaded rooms and those carried from earlier rooms. It forgets
// carried objects that died or were detached.
func (r *Rooms) travelingEntities() []ecs.Entity {
	var out []ecs.Entity
	for en := range r.travelers.Each() {
		out = append(out, en)
	}
	r.carried = slices.DeleteFunc(r.carried, func(en ecs.Entity) bool { return !r.Travels(en) })
	out = append(out, r.carried...)
	for i := range r.scroll.loaded {
		for _, o := range r.scroll.loaded[i].room.Objects() {
			// A room keeps the objects that died (a coin picked up) in its
			// list, and HasComp panics on a dead entity.
			if r.w.IsAlive(o.Entity) && !ecs.HasComp[Traveler](r.w, o.Entity) && r.Travels(o.Entity) {
				out = append(out, o.Entity)
			}
		}
	}
	return out
}

// maxParentDepth bounds the walk up a hierarchy chain, so a cycle (which
// hierarchy.CheckCycles reports) cannot hang the swap.
const maxParentDepth = 64

// Travels reports whether en is a traveler or attached to one, so that it
// goes from room to room.
func (r *Rooms) Travels(en ecs.Entity) bool {
	_, ok := r.travelerOf(en)
	return ok
}

// travelerOf returns the traveler that en is, or is attached to through
// hierarchy.Parent links.
func (r *Rooms) travelerOf(en ecs.Entity) (ecs.Entity, bool) {
	for range maxParentDepth {
		if !r.w.IsAlive(en) {
			break
		}
		if ecs.HasComp[Traveler](r.w, en) {
			return en, true
		}
		p := ecs.GetCompOrNil[hierarchy.Parent](r.w, en)
		if p == nil {
			break
		}
		en = p.Entity
	}
	return ecs.Entity{}, false
}

// place moves every traveler onto the spawn point name and the camera with
// them; "" leaves the travelers where they are, except those that came with
// the world, which then arrive on arrival.
func (r *Rooms) place(name string) {
	if name == "" && !r.run.newcomer {
		r.e.CameraRig().Snap()
		return
	}
	pos, ok := r.findSpawn(name)
	if name == "" {
		pos = r.arrival()
	} else if !ok {
		r.report(fmt.Errorf("room: room %q has no spawn %q", r.room, name))
		if !r.run.newcomer {
			return
		}
		pos = r.arrival()
	}
	for _, c := range r.travelers.Each() {
		t, _ := c.Unpack()
		t.Teleport(pos)
	}
	r.e.CameraRig().Snap()
}

// findSpawn returns the position of the SpawnPoint named name: the current
// room's, or else one that belongs to no loaded room (made by code). Other
// rooms may be loaded and use the same names.
func (r *Rooms) findSpawn(name string) (gfx.Vec2, bool) {
	inOther := map[ecs.Entity]bool{}
	for _, l := range r.e.Rooms() {
		for _, o := range l.Objects() {
			if l != r.current {
				inOther[o.Entity] = true
			} else if !r.w.IsAlive(o.Entity) {
				continue // a room keeps its dead objects in the list
			} else if s := ecs.GetCompOrNil[Spawn](r.w, o.Entity); s != nil && s.Name == name {
				if t := ecs.GetCompOrNil[gfx.Transform](r.w, o.Entity); t != nil {
					return t.Pos, true
				}
			}
		}
	}
	for en, c := range r.spawns.Each() {
		t, s := c.Unpack()
		if s.Name == name && !inOther[en] {
			return t.Pos, true
		}
	}
	return gfx.Vec2{}, false
}

// updateFrame refreshes the frame of the running transition from the
// sequence and the first traveler.
func (r *Rooms) updateFrame() {
	r.run.frame.follow(&r.seq)
	r.run.frame.Focus = r.focus()
}

// follow takes the phase and the progress of s.
func (f *Frame) follow(s *seq) {
	f.Phase, f.T = s.phase, s.progress()
	f.Progress = xmath.EaseInOutSine(f.T)
}

// focus is Frame.Focus: the first traveler on the screen, or its centre.
func (r *Rooms) focus() gfx.Vec2 {
	for _, c := range r.travelers.Each() {
		t, _ := c.Unpack()
		return r.e.Camera().WorldToScreen(t.Pos, ecs.GetResource[extract.Screen](r.w).Size)
	}
	return r.screenCenter()
}

func (r *Rooms) screenCenter() gfx.Vec2 {
	screen := ecs.GetResource[extract.Screen](r.w).Size
	return gfx.Vec2{X: float32(screen.X) / 2, Y: float32(screen.Y) / 2}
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
