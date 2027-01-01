package game

import (
	"image"
	"image/color"
	"io/fs"
	"log"
	"math"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/input/ebiteninput"
	"github.com/weakpixel/engine/input/inputsys"
	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/motion"
	"github.com/weakpixel/engine/runtime/particles"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/resolver"
	"github.com/weakpixel/engine/runtime/sound"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/tween"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// Engine implements ebiten.Game and owns the engine plumbing. Create it
// with [New], add systems, then run it with ebiten.RunGame (the window is yours to configure) and call
// [Engine.Close] afterwards.
// An Engine, like its World, is single-goroutine.
type Engine struct {
	cfg Config

	world       *ecs.World
	assets      *asset.Server
	resolver    *resolver.Resolver
	stores      render.Stores
	renderer    *render.Renderer // created lazily, see Renderer
	canvases    *render.Canvases // pre-rendered images (tilemap chunks)
	queue       *render.Queue
	camera      *render.Camera
	rig         *camera.Rig
	screen      *extract.Screen
	layers      *render.LayerConfig
	groups      *render.GroupConfig
	post        *render.PostChain
	postEffects postEffects // the effects of Config.Post, in post.Before
	layout      render.Layout
	// layoutPending is set by SetLayout until the next Layout call: the image
	// of a Draw in between has the old size.
	layoutPending bool

	audio *sound.AudioSystem
	// sampleRate is the rate sounds are decoded at: the audio context's,
	// or Config.SampleRate under NoAudio.
	sampleRate   int
	audioRunners []system.Runner // see AddAudioRunner
	extracts     []system.Runner // see AddExtract
	sounds       *sound.Queue
	mixer        *sound.Mixer
	listener     *sound.Listener

	cameraSys *camera.System

	hierarchySys *hierarchy.System
	// hierarchyDirty is set when a document spawned objects: the assets stage
	// then runs the hierarchy system early, so the children are in place in the
	// tick they spawn.
	hierarchyDirty bool

	tweens    *tween.Tweens
	tweensSys *tween.System
	// motionSys starts the tweens of the Tween Motion components, right
	// before tweensSys advances them.
	motionSys *motion.System

	input       *input.Router
	inputSys    *inputsys.InputSystem
	touchDrawer *inputsys.TouchControlsExtract
	// bindingsBootstrapFailed means the configured bindings file could not
	// provide actions and no explicit action table was available.
	bindingsBootstrapFailed bool

	sched system.Schedule
	// root is the root scene: the systems added to the Engine. stack holds
	// the scenes bottom to top, root first. sceneOps are the queued Push,
	// Pop and Replace calls. active and editing are, per stage, what the
	// stage runners run normally and while a Tool pauses; minLayer is the
	// render layer floor (see scene-stack.go).
	root  *Scene
	stack []*Scene
	// owners maps the entities of pushed scenes to their scene
	// (scene-owner.go).
	owners   sceneOwners
	sceneOps []sceneOp
	// named holds the scenes added with AddScene, by name
	// (scene-registry.go).
	named    map[string]*Scene
	active   [numStages][]*sceneRunner
	editing  [numStages][]*sceneRunner
	minLayer int16
	// pauseAt is the stack index of the topmost scene with PauseTime, 0
	// when there is none. realFrom and realEditFrom are, per stage, the
	// index in active and editing from which the runners belong to that
	// scene or one above it and see the unscaled delta (len when none
	// does).
	pauseAt      int
	realFrom     [numStages]int
	realEditFrom [numStages]int
	// ticks counts the Updates, matching the schedule's tick index.
	ticks uint64
	// pending are rooms that spawn in the assets stage of the tick in which
	// their assets become Ready.
	pending []*Room
	// packagePending are rooms waiting for the packs of their package to be
	// mounted before their assets load.
	packagePending []*Room
	// worlds are the world scopes of the loaded rooms, by world key, and
	// installed the world whose layers are in Layers and Groups (see
	// room-load.go).
	worlds map[string]*worldRef
	// data is the asset server's file system with the world texts of
	// SetWorldData; nil without Config.FS.
	data      *dataFS
	installed *installedWorld
	// cam records the camera settings a room applied (room-camera.go).
	cam roomCamera
	// effects is the active room of the layer effects.
	effects roomEffects
	// boot is the load of the library's global package, or nil.
	boot *library.Load
	// rooms are the loaded rooms, in load order (see Rooms).
	rooms []*Room
	// worldObjects is what belongs to the room director's current world.
	worldObjects worldObjects
	// taken are the records whose objects left their room alive, by the
	// room's path (see [Room.TakeObjects]).
	taken map[string][]takenRecord
	// built is set by the first Update; AddSystem and AddRunner are closed
	// after that because the schedule order is fixed then.
	built      bool
	starts     []func(*Engine)
	debug      bool
	statsPage  StatsPage
	overlay    render.StatsOverlay
	timingText timingPanel
	// timing is the stage and system timing (stage-timing.go).
	timing timingClock
	// stageRunners are the runners of the four game stages, for the
	// timing page.
	stageRunners [numStages]*stageRunner
	quit         bool
	closed       bool
	lastUpdate   time.Time
	// clock is the game clock, published as the gfx.Time resource; Update
	// advances it before the schedule runs (see time.go). Draw derives the
	// shader Time uniform from its Elapsed.
	clock gfx.Time
	// timeScale is the game's own scale (SetTimeScale).
	timeScale float32
	// freezeTicks is how many ticks of a Freeze are left.
	freezeTicks int
	// window is cfg.Window, or the default for the engine (Window).
	window Window
	// toolTime is the tool's input to the clock (ToolTime).
	toolTime ToolTime
	frameLog *frameLog // nil unless Config.FrameLog is set

	// toolPaused is set for ticks a Tool runs in TickPause; the stage
	// runners read it (run-gate.go).
	toolPaused bool
	// holds counts the active Holds; the simulate stage runner reads it.
	holds int
	// startup is the startup screen while it is up, or nil; starting is set
	// for the ticks it holds the game (the stage runners read it).
	startup  *startupRun
	starting bool
	// finalGeoM is the window transform of the last DrawFinalScreen, for
	// WindowToLogical.
	finalGeoM ebiten.GeoM
	// shots holds the screenshot requests and captures (screenshot-capture.go).
	shots shots
	// gate is cfg.Tool as a DrawGate, nil when it is none: the type
	// assertion is made once in New, not per frame.
	gate DrawGate
	// drawn is what the last drawn frame showed, kept only with a gate
	// (frame-change.go).
	drawn drawnFrame
}

// New creates an Engine: the World, the asset server with the render,
// animation, tilemap and sound loaders, the GOD asset resolver, the render
// resources (queue, camera, layers, groups, post chain), the audio resources (sound
// queue, mixer, listener) and the layout. It calls ebiten.SetTPS when cfg.TPS
// is set; it opens no window and needs no display. Unless cfg.NoAudio is set
// it creates Ebiten's audio context (or reuses the existing one), which opens
// the audio device only once the game loop runs.
//
// Panics with "game: ..." if the pieces cannot be wired, for example when
// cfg.World already has an incompatible resource.
func New(cfg Config) *Engine {
	if IsHidden() {
		cfg = cfg.hide()
		ebiten.SetWindowVisible(false)
		ebiten.SetRunnableOnUnfocused(true)
	}
	if os.Getenv(shotenv.Script) != "" {
		cfg = cfg.withoutDevices()
	}
	cfg = cfg.withDefaults()
	var shotsEnv shotEnv
	cfg.Screenshots, shotsEnv = resolveShotEnv(cfg.Screenshots, os.Getenv)
	cfg.CameraRig.Check()
	if cfg.AssetsOnDemand && cfg.Library == nil {
		panic("game: Config.AssetsOnDemand needs Config.Library")
	}
	if cfg.Library != nil {
		if cfg.FS != nil {
			panic("game: set Config.FS or Config.Library, not both")
		}
		cfg.FS = cfg.Library.FS()
	}
	if cfg.StatsOverlay > StatsTiming {
		panicf("invalid stats page")
	}
	e := &Engine{cfg: cfg, debug: cfg.Debug, statsPage: cfg.StatsOverlay, timeScale: 1}
	e.shots.env = shotsEnv
	e.shots.env.ended = func(code int) { shotenv.EndWithin(endGrace, code) }
	e.root = &Scene{name: "root", engine: e}
	e.stack = []*Scene{e.root}
	e.minLayer = math.MinInt16

	e.world = cfg.World
	if e.world == nil {
		e.world = ecs.NewWorld()
	}
	ecs.SetResource(e.world, &gfx.DebugDraw{On: cfg.Debug})

	onErr := cfg.OnAssetError
	if onErr == nil {
		onErr = func(err error) { log.Print(err) }
	}
	// The asset server reads through dataFS, so SetWorldData can put a
	// world's text in front of its file.
	var assetFS fs.FS
	if cfg.FS != nil {
		e.data = &dataFS{base: cfg.FS}
		assetFS = e.data
	}
	e.assets = asset.NewServer(asset.Options{
		FS:            assetFS,
		Workers:       cfg.Workers,
		CommitBudget:  cfg.CommitBudget,
		KeepAlive:     cfg.KeepAlive,
		WatchInterval: cfg.WatchInterval,
		OnError:       onErr,
	})
	render.RegisterLoaders(e.assets, render.LoaderOptions{TransparentPlaceholders: cfg.TransparentPlaceholders, NoTextures: cfg.NoTextures})
	anim.RegisterLoaders(e.assets)
	particles.RegisterLoaders(e.assets)
	tilemap.RegisterLoaders(e.assets)
	worldmap.RegisterLoaders(e.assets)
	prefab.RegisterLoader(e.assets, prefab.Options{World: e.world, Assets: func(sc *asset.Scope) god.AssetResolver {
		// Each prefab resolves its art into its own scope, released with it.
		r := resolver.New(e.assets)
		r.SetScope(sc)
		return r
	}, Place: e.placeInLayer})
	e.stores = render.StoresOf(e.assets)
	e.canvases = render.NewCanvases(e.stores)
	e.initAudio(onErr)
	e.mountLibrary()
	e.bootstrapInputActions()
	if cfg.Library != nil {
		actions := e.cfg.Input.Actions
		if e.bindingsBootstrapFailed {
			actions = nil
		}
		setLoaders(cfg.Library, actions)
	}
	e.initInput()
	e.bootLibrary()
	e.initStartup(onErr)

	e.resolver = resolver.New(e.assets)
	resolver.Install(e.world, e.resolver)
	// Documents load their prefabs into the scope their assets resolve into
	// (the room's), so the room holds them.
	god.SetPrefabSource(e.world, prefab.Source(e.assets, e.resolver.Scope))

	cam := cfg.Camera
	e.camera = &cam
	rig := cfg.CameraRig
	e.rig = &rig
	e.cameraSys = camera.NewSystem(e.world)
	e.hierarchySys = hierarchy.NewSystem(e.world)
	e.tweens = tween.New(e.world)
	e.tweensSys = tween.NewSystem(e.tweens)
	e.motionSys = motion.NewSystem(e.world, e.tweens, onErr)
	e.queue = &render.Queue{}
	e.layers = &render.LayerConfig{}
	e.groups = &render.GroupConfig{}
	e.post = &render.PostChain{}
	e.installPost()
	e.screen = &extract.Screen{Size: image.Pt(cfg.Width, cfg.Height)}
	e.layout = render.Layout{Width: cfg.Width, Height: cfg.Height, Integer: cfg.IntegerScale}
	e.registerResources()
	e.window = cfg.Window
	if e.window == nil {
		if cfg.Tool != nil {
			e.window = NewMemoryWindow(cfg.Width, cfg.Height)
		} else {
			e.window = ebitenWindow{}
		}
	}

	fl, err := openFrameLog(cfg)
	if err != nil {
		log.Printf("game: frame log: %v", err)
	}
	e.frameLog = fl
	e.updateTiming()

	if cfg.TPS > 0 {
		ebiten.SetTPS(cfg.TPS)
	}
	if cfg.Tool != nil {
		e.gate, _ = cfg.Tool.(DrawGate)
		cfg.Tool.Init(e)
	}
	return e
}

// initAudio registers the sound loaders at the device's sample rate and
// creates the audio system and its resources.
func (e *Engine) initAudio(onErr func(error)) {
	rate := e.cfg.SampleRate
	var backend sound.Backend = sound.NullBackend{}
	if !e.cfg.NoAudio {
		// Ebiten allows one context per process (a second NewContext
		// panics), and sounds must be decoded at its rate.
		ctx := audio.CurrentContext()
		if ctx == nil {
			ctx = audio.NewContext(rate)
		}
		rate = ctx.SampleRate()
		backend = sound.NewEbitenBackend(ctx)
	}
	e.sampleRate = rate
	sound.RegisterLoaders(e.assets, rate)
	e.audio = sound.NewAudioSystem(e.world, backend)
	e.audio.OnError = onErr
	e.sounds = &sound.Queue{}
	e.mixer = sound.NewMixer()
	e.listener = &sound.Listener{}
}

// initInput creates the router on the configured (or Ebiten) source, the
// system that updates it and the touch controls extract, and starts loading
// the default bindings.
func (e *Engine) initInput() {
	ic := e.cfg.Input
	acts := ic.Actions
	if acts == nil {
		acts = &input.Actions{}
	}
	acts.Freeze()
	inputsys.RegisterLoaders(e.assets, acts)
	src := ic.Source
	if src == nil {
		src = ebiteninput.New(func() (int, int) { return e.screen.Size.X, e.screen.Size.Y })
	}
	if e.cfg.Tool != nil {
		src = e.cfg.Tool.Input(src)
	}
	tps := e.cfg.TPS
	if tps <= 0 {
		tps = e.tps()
	}
	e.input = input.NewRouter(src, input.Options{
		Actions: acts, Players: ic.Players, Assign: ic.Assign,
		JoinAction: ic.JoinAction, TPS: tps, OnError: ic.OnError,
	})
	e.inputSys = inputsys.New(e.input)
	e.inputSys.OnError = ic.OnError
	if ic.Bindings != "" && !e.bindingsBootstrapFailed {
		e.inputSys.Watch(e.assets, inputsys.LoadBindings(e.assets.Global(), ic.Bindings))
	}
	e.touchDrawer = inputsys.NewTouchControlsExtract()
}

// Input returns the input router: player states, mapping stacks, devices,
// rebinding. It is also the World resource *input.Router, and the router's
// events are the resource *input.Events. The engine updates it first in
// [StageInput], so every game system of a tick reads the same state.
func (e *Engine) Input() *input.Router { return e.input }

// TouchControls returns the system that draws the touch regions, to set its
// colors or AlwaysShow.
func (e *Engine) TouchControls() *inputsys.TouchControlsExtract { return e.touchDrawer }

// World returns the World the engine runs. Spawn entities and create views
// on it as usual.
func (e *Engine) World() *ecs.World { return e.world }

// Assets returns the asset server. Load with render.LoadSprite,
// render.LoadFont, anim.LoadClip or tilemap.LoadMap (asset.Load for other
// types) on its Global scope or a scope of your own.
func (e *Engine) Assets() *asset.Server { return e.assets }

// Sound returns the sound queue: systems play effects with Play and switch
// music with PlayMusic. It is also the world resource *sound.Queue.
func (e *Engine) Sound() *sound.Queue { return e.sounds }

// Mixer returns the mixer, for bus and master volumes and voice limits. It
// is also the world resource *sound.Mixer.
func (e *Engine) Mixer() *sound.Mixer { return e.mixer }

// Listener returns the audio listener. The engine moves it to the camera
// every tick (Pos, and HalfWidth from the screen width and zoom); set Range
// to make distant positional sounds quieter.
func (e *Engine) Listener() *sound.Listener { return e.listener }

// Audio returns the audio system, for its Stats.
func (e *Engine) Audio() *sound.AudioSystem { return e.audio }

// SampleRate returns the audio sample rate in Hz: the audio context's, or
// Config.SampleRate (sound.DefaultSampleRate by default) under NoAudio. A
// stream source (sound.AudioSystem.AddStream) must produce PCM at this rate.
func (e *Engine) SampleRate() int { return e.sampleRate }

// Camera returns the camera. Mutate it from [StageCamera] systems; the
// engine records its view in Camera.Prev at the start of every tick.
func (e *Engine) Camera() *render.Camera { return e.camera }

// CameraRig returns the follow-camera configuration, initially
// Config.CameraRig. It is also the World resource *camera.Rig. The engine's
// camera.System runs first in [StageCamera] and moves the camera after the
// camera.Target entity as the Rig says; change its fields at any time, and
// call Snap after a teleport or room load. Without a Target entity it does
// nothing. See doc/guide/engine/camera.md.
func (e *Engine) CameraRig() *camera.Rig { return e.rig }

// Tick returns the index of the current tick, ctx.Time.Tick of the
// systems that run in it: 0 during the first Update, then 1, 2, and so on.
// Code that runs outside a system, such as a tween's OnDone, reads it.
func (e *Engine) Tick() uint64 { return e.ticks }

// Tweens returns the running tweens. It is also the World resource
// *tween.Tweens, which systems use to start them:
//
//	tween.To(ecs.GetResource[tween.Tweens](ctx.World), e, tween.Pos, to, 0.4)
//
// The engine's tween.System advances them first in [StageCamera], so they
// stop while a Tool pauses the game. See doc/guide/engine/tweens.md.
func (e *Engine) Tweens() *tween.Tweens { return e.tweens }

// Layers returns the layer configuration, for example to Y-sort a layer:
//
//	e.Layers().Set(1, render.LayerOptions{YSort: true})
func (e *Engine) Layers() *render.LayerConfig { return e.layers }

// Groups returns the layer groups the renderer draws offscreen and
// composites, for example to run layers 2..3 through a water shader:
//
//	water := e.Groups().Add(render.GroupOptions{From: 2, To: 3, Shader: wave})
//
// It is also a World resource (ecs.GetResource[render.GroupConfig]), so systems can animate
// a group with Set.
func (e *Engine) Groups() *render.GroupConfig { return e.groups }

// Post returns the post-processing chain: full-screen shader passes over the
// finished frame and an optional final pass at window resolution, for
// example
//
//	e.Post().Passes = append(e.Post().Passes, render.Pass{Shader: vignette, Params: [4]float32{0.6}})
//	e.Post().Final = &render.Pass{Shader: crt}
//
// It holds what the game adds. The effects of [Config.Post] are a chain of
// their own in its Before, which runs first; change them with [Engine.SetPost],
// [Engine.UpdatePost] and [Engine.ReconfigurePost], never through Before, which
// they replace.
//
// It is also a World resource (ecs.GetResource[render.PostChain]), so
// systems can change a pass's Params or Off between frames.
func (e *Engine) Post() *render.PostChain { return e.post }

// Canvases returns the pre-rendered images the renderer draws for
// render.KindCanvas items: the chunks of tilemap layers with
// TileLayer.Chunked. It is also a World resource.
func (e *Engine) Canvases() *render.Canvases { return e.canvases }

// Renderer returns the renderer. It is created on first use because
// render.NewRenderer allocates Ebiten images, which must happen on the
// game goroutine; call this from Update, Draw or a Start hook.
func (e *Engine) Renderer() *render.Renderer {
	if e.renderer == nil {
		e.renderer = render.NewRenderer(e.stores)
		e.renderer.SetGroups(e.groups)
		e.renderer.SetPost(e.post)
		e.renderer.SetCanvases(e.canvases)
	}
	return e.renderer
}

// SetBackground sets the colour the screen is cleared with before each
// frame (see Config.Background); nil is opaque black. An editor uses it to
// change the look of a stage while the game runs.
func (e *Engine) SetBackground(c color.Color) {
	if c == nil {
		c = color.Black
	}
	e.cfg.Background = c
}

// Background returns the colour the screen is cleared with (Config.Background,
// or what SetBackground set last).
func (e *Engine) Background() color.Color { return e.cfg.Background }

// SetDebug turns the debug-shape extract (gfx.DebugShape, gfx.DebugDraw)
// on or off. The World's gfx.DebugDraw collects shapes only while it is on.
func (e *Engine) SetDebug(on bool) {
	e.debug = on
	d := ecs.GetResource[gfx.DebugDraw](e.world)
	d.On = on
	d.Clear()
}

// Debug reports whether debug shapes are drawn.
func (e *Engine) Debug() bool { return e.debug }

// StatsPage selects what the stats overlay shows in the top-left corner at
// the end of every Draw. The zero value draws no overlay.
type StatsPage uint8

const (
	// StatsOff draws no overlay.
	StatsOff StatsPage = iota
	// StatsRender shows Renderer.Stats, FPS and TPS (render.StatsOverlay).
	StatsRender
	// StatsTiming shows how long each stage of a tick took, Update and
	// Draw, and the slowest game systems, averaged over the last second
	// with the worst tick. The Engine records the timing while this page
	// is shown (or the frame log is open).
	StatsTiming
)

// SetStatsOverlay selects the stats overlay's page; [StatsOff] hides it.
// Panics with "game: invalid stats page" for an unknown page.
func (e *Engine) SetStatsOverlay(p StatsPage) {
	if p > StatsTiming {
		panicf("invalid stats page")
	}
	e.statsPage = p
	e.updateTiming()
}

// StatsOverlay returns the stats overlay's page.
func (e *Engine) StatsOverlay() StatsPage { return e.statsPage }

// AddSystem appends the system sys, named name, to a stage slot; systems
// run in the order added. The name is what the stats overlay's timing page
// shows ([StatsTiming]); it need not be unique. Plain functions get no Init
// call: use [Engine.AddRunner] for systems that implement [Initializer].
//
// They are the systems of the root scene ([Engine.Root]).
//
// Panics with "game: AddSystem after the first Update" once the engine has
// started, with "game: invalid stage" for an unknown stage, with
// "game: AddSystem with an empty name" and with "game: nil system".
func (e *Engine) AddSystem(st Stage, name string, sys System) {
	if sys == nil {
		panicf("nil system")
	}
	e.AddRunner(st, name, sys)
}

// AddRunner is like [Engine.AddSystem] for a [Runner]. A runner that
// implements [Initializer] is initialized before its first Run. Add a
// system.Runner (an engine package's system) with [Wrap]:
//
//	e.AddRunner(game.StageSimulate, "physics", game.Wrap(phys))
//	e.AddRunner(game.StageSimulate, "hero", &HeroSystem{})
//
// Panics like [Engine.AddSystem].
func (e *Engine) AddRunner(st Stage, name string, r Runner) {
	if e.built {
		panicf("AddSystem after the first Update")
	}
	e.root.AddRunner(st, name, r)
}

// AddAudioRunner adds runners to the audio stage, before the audio system.
// They run every tick, whatever the scene stack, a Tool's pause or Hold do
// to the game's stages, so an audio source can tell that the game froze
// and silence what it holds (package speech releases its notes when its own
// StagePost system did not run). A runner that implements
// system.Initializer is initialized before its first Run. Use it for that,
// never for game logic.
//
// Panics with "game: AddSystem after the first Update" once the schedule is
// built, and with "game: nil system".
func (e *Engine) AddAudioRunner(runners ...system.Runner) {
	if e.built {
		panicf("AddSystem after the first Update")
	}
	for _, r := range runners {
		if r == nil {
			panicf("nil system")
		}
	}
	e.audioRunners = append(e.audioRunners, runners...)
}

// AddExtract adds runners to the extract stage, after the engine's own
// extract systems (tiles, sprites, nine-slices, particles, screen items,
// labels, touch controls) and before the debug shapes and the sort. They
// fill the render.Queue (a world resource) with items of their own, such as
// shapes, text or sprites drawn through a shader, and the engine sorts them
// with the rest. Like the other extract systems they run every tick,
// whatever the scene stack, a Tool's pause or Hold do, so what they queue
// also shows in the editor. A runner that implements system.Initializer is
// initialized before its first Run. Use it for drawing only, never for game
// logic. See doc/guide/engine/rendering.md#writing-your-own.
//
// Panics with "game: AddSystem after the first Update" once the schedule is
// built, and with "game: nil system".
func (e *Engine) AddExtract(runners ...system.Runner) {
	if e.built {
		panicf("AddSystem after the first Update")
	}
	for _, r := range runners {
		if r == nil {
			panicf("nil system")
		}
	}
	e.extracts = append(e.extracts, runners...)
}

// Start registers fn to run once, at the first Update, after the schedule
// is built and before the first tick runs. Use it to spawn entities and
// load rooms. Hooks run in registration order. A hook may call Quit.
func (e *Engine) Start(fn func(*Engine)) {
	if fn == nil {
		panicf("nil start hook")
	}
	e.starts = append(e.starts, fn)
}

// Quit makes the next Update return ebiten.Termination, which ends
// ebiten.RunGame without an error.
func (e *Engine) Quit() { e.quit = true }

// Update implements ebiten.Game: it runs one tick of the schedule. The first
// call builds the schedule and runs the Start hooks. The tick length is
// 1s/TPS, constant; the stages see it times the time scale (see
// [Engine.SetTimeScale] and gfx.Time).
func (e *Engine) Update() error {
	e.deliverShots()
	if wait, err := e.shots.env.update(e); wait || err != nil {
		return err
	}
	if e.quit {
		return ebiten.Termination
	}
	if !e.built {
		e.buildSchedule()
		e.built = true
		for _, fn := range e.starts {
			fn(e)
		}
		e.starts = nil
	}
	e.toolPaused = false
	if e.cfg.Tool != nil {
		e.toolPaused = e.cfg.Tool.Tick(e) == TickPause
	}
	began := time.Now()
	e.timing.rec = e.timing.on
	if e.timing.rec {
		e.beginTimedTick()
	}
	tick := time.Second / time.Duration(e.tps())
	e.applySceneOps(tick)
	e.applyPost()
	e.queue.SetMinLayer(e.minLayer)
	e.starting = e.updateStartup(tick)
	dt := e.clock.Advance(tick, e.effectiveScale())
	e.sched.Run(e.world, dt)
	schedEnd := time.Now()
	e.updateShots()
	e.ticks++
	if e.gate != nil {
		e.noteAssetEvents()
	}
	e.lastUpdate = time.Now()
	if e.timing.rec {
		e.endTimedTick(began, schedEnd, e.lastUpdate)
	}
	e.frameLog.tick(e.lastUpdate.Sub(began), &e.timing)
	if e.quit && !e.shots.env.quit {
		return ebiten.Termination
	}
	return nil
}

// drainAssetChanges passes every pending Config.AssetChanges batch to the
// asset server without blocking. A closed channel is treated as empty.
func (e *Engine) drainAssetChanges() {
	for ch := e.cfg.AssetChanges; ch != nil; {
		select {
		case paths, ok := <-ch:
			if !ok {
				return
			}
			e.assets.Changed(paths...)
		default:
			return
		}
	}
}

// tps is the update rate; ebiten.TPS is negative with ebiten.SyncWithFPS.
func (e *Engine) tps() int {
	if t := ebiten.TPS(); t > 0 {
		return t
	}
	return 60
}

// Draw implements ebiten.Game: it clears the screen and draws the queue the
// last Update extracted. It never reads the World. Entities are drawn
// interpolated between their last two ticks, and the shader Time uniform is
// the simulation time interpolated the same way (see [shaderTime]). A
// [Tool] that is a [DrawGate] can skip frames; Draw then leaves screen as
// it is.
func (e *Engine) Draw(screen *ebiten.Image) {
	if e.layoutPending || e.skipDraw() {
		return
	}
	now := time.Now()
	alpha := 1.0
	if !e.lastUpdate.IsZero() && !e.shots.env.framing {
		alpha = min(now.Sub(e.lastUpdate).Seconds()*float64(e.tps()), 1)
	}
	if e.startup != nil {
		// DrawFinalScreen draws the startup screen; nothing of the game
		// shows while it loads.
		screen.Fill(color.Black)
		return
	}
	if e.gate != nil {
		e.rememberFrame()
	}
	r := e.drawGame(screen, alpha)
	if len(e.shots.queue) > 0 {
		// Before the stats overlay, which a capture never contains.
		e.captureFrame(screen)
	}
	drawDur := time.Since(now)
	if e.timing.on {
		e.timing.drawTiming.add(drawDur, e.timing.window)
	}
	switch e.statsPage {
	case StatsRender:
		e.overlay.Draw(screen, r.Stats())
	case StatsTiming:
		e.drawTimingPage(screen)
	}
	e.frameLog.draw(now, e.lastUpdate, alpha, e.camera, e.screen.Size, drawDur)
}

// drawGame draws the background and the queue of the last Update into screen,
// at alpha between its tick and the one before.
func (e *Engine) drawGame(screen *ebiten.Image, alpha float64) *render.Renderer {
	screen.Fill(e.cfg.Background)
	r := e.Renderer()
	// The last tick moved Time by its scaled delta, so at scale 0 Time
	// stands at Elapsed instead of moving between two ticks.
	r.SetTime(shaderTime(e.clock.Elapsed, e.clock.Delta, alpha))
	r.Draw(screen, e.queue, e.camera, alpha)
	return r
}

// shaderTime is the value of the shader Time uniform for a Draw with the
// given alpha: the simulation time elapsed after all Updates so far, moved
// back by the part of the last (scaled) tick that alpha has not reached yet. At
// alpha 0 it is the time of the previous tick, at alpha 1 the time of the
// last one, matching how entities interpolate their previous pose to the current one. So Time stops
// when the game stops updating (paused window, Termination) and does not
// jump with frame rate changes. It is never negative.
func shaderTime(elapsed, tick time.Duration, alpha float64) time.Duration {
	return max(elapsed-time.Duration((1-alpha)*float64(tick)), 0)
}

// DrawFinalScreen implements ebiten.FinalScreenDrawer: it draws the frame
// onto the window through the post chain's final pass, or with Ebiten's
// default scaling when there is none (see render.Renderer.DrawFinal), then
// lets the Tool, if any, draw over it. Pending ShotWindow captures are
// taken first, from the frame copy without the stats overlay. While the startup screen is up it
// draws that instead, at window resolution.
func (e *Engine) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, geoM ebiten.GeoM) {
	e.finalGeoM = geoM
	if e.startup != nil {
		e.drawStartup(screen)
		return
	}
	if len(e.shots.window) > 0 {
		e.captureWindow(screen.Bounds(), geoM)
	}
	e.Renderer().DrawFinal(screen, offscreen, geoM)
	if e.cfg.Tool != nil && !e.layoutPending {
		e.cfg.Tool.DrawFinal(e, screen)
	}
}

// Layout implements ebiten.Game: it returns the logical size for the window
// size and keeps extract.Screen in sync, so culling and screen-space sprites
// follow resizes.
func (e *Engine) Layout(outW, outH int) (int, int) {
	w, h := e.layout.Size(outW, outH)
	e.screen.Size = image.Pt(w, h)
	e.drawn.layout = image.Pt(outW, outH)
	e.layoutPending = false
	return w, h
}

// SetLayout replaces the logical resolution and scaling that
// Config.Width, Height and IntegerScale set, and returns the one before. It
// is for a [Tool] that works at the size of its window and plays the game at
// the game's own resolution, as the level editor does.
//
// The systems of the current tick already see the new size. The window
// follows at the next [Engine.Layout], which Ebitengine calls before the next
// tick; a Draw before it is skipped, because its image still has the old
// size (see [DrawGate] for keeping the last frame meanwhile). Setting the
// layout that is in use does nothing.
//
// It panics with `game: SetLayout: width and height must be positive`.
func (e *Engine) SetLayout(l render.Layout) render.Layout {
	if l.Width <= 0 || l.Height <= 0 {
		panicf("SetLayout: width and height must be positive")
	}
	old := e.layout
	if l == old {
		return old
	}
	e.layout = l
	e.drawn.dirty = true // the same scene looks different at another size
	out := e.drawn.layout
	if out == (image.Point{}) {
		// No window yet: the size New starts with, too.
		e.screen.Size = image.Pt(l.Width, l.Height)
		return old
	}
	w, h := l.Size(out.X, out.Y)
	e.screen.Size = image.Pt(w, h)
	e.layoutPending = true
	return old
}

// Close stops every sound and the asset workers. Call it after
// ebiten.RunGame returns. It is idempotent.
func (e *Engine) Close() {
	if e.closed {
		return
	}
	e.closed = true
	e.closeShots()
	e.audio.Close()
	e.assets.Close()

	if err := e.frameLog.close(); err != nil {
		log.Printf("game: frame log: %v", err)
	}
}

func panicf(msg string) { panic("game: " + msg) }

// EngineOf returns the Engine that runs ctx's World. Game systems have it
// as ctx.Engine ([Context]); EngineOf is for the runners that get the ECS's
// system.Context: extract and audio runners and those added through [Wrap].
func EngineOf(ctx *system.Context) *Engine {
	return ecs.GetResource[Engine](ctx.World)
}
