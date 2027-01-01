package host

import (
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"log"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset/httpfs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/internal/assetlist"
	"github.com/weakpixel/engine/runtime/camera"
	// The engine's editor features and presets, sent in "ready". Only
	// editor builds link them (internal/deps).
	_ "github.com/weakpixel/engine/editor/feature"
	"github.com/weakpixel/engine/editor/headless"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script"
)

// Stage says what the editor is editing and so what runs around it.
type Stage string

const (
	// StagePrefab edits a prefab alone on a grid: no Game.Setup (only
	// Game.Prefab), no room and no game camera rig. Play runs the
	// engine's systems, those of Game.Prefab and the prefab's script
	// behaviors on the prefab alone.
	StagePrefab Stage = "prefab"
	// StageWorld edits a native world (*.world.json) among the game's
	// systems: an overview of its rooms and one room at a time. Game.Setup
	// runs, and the world's rooms spawn their own maps.
	StageWorld Stage = "world"
)

// Prefab stage look. The editor host's settings will override these.
var (
	prefabBackground = color.RGBA{R: 0x24, G: 0x24, B: 0x2a, A: 0xff}
)

// Game describes a game to the editor host.
type Game struct {
	// FS returns the game's own assets (in-memory extras, a folder on disk;
	// an editor build embeds nothing). In the host's web view the workspace's
	// files are read first and these fill in what the workspace lacks;
	// without a host page they are the assets. Nil, or a nil FS, is none.
	FS func() (fs.FS, error)
	// Config returns the engine config over fsys, the asset FS the host
	// built (open the asset library on it). The host sets Tool, and in the
	// prefab stage the background and an empty camera rig.
	Config func(fsys fs.FS) (game.Config, error)
	// Setup adds the game's systems and state to e. It runs in the world
	// stage only, after e exists.
	Setup func(e *game.Engine)
	// Prefab adds systems and state to e in the prefab stage only, after e
	// exists. Its systems run in the stage's Play and Step, and
	// game.EditRunner systems in edit mode too. A game's editor build and
	// its own wpix-editor (package editor/app) can share one function
	// here. Nil adds nothing; [PrefabGame] leaves it nil.
	//
	// After it the host installs the script runtime (script.Install with
	// the default script.Config) and adds script.Behaviors to
	// StageSimulate, unless Prefab installed a runtime itself: a game with
	// its own script bindings installs them here and adds its behaviors
	// runner where it fits.
	Prefab func(e *game.Engine)
	// World is the world key, with "#<room>" to open one room, opened when
	// there is no host page (go run -tags editor). It is also the session's
	// default Path.
	World string
	// DataOnly keeps the components of the page's GOD files that the
	// program does not link as data only (god.RegisterDataOnly): the
	// documents check and show them, but they are not in the world. The
	// zero value builds a real component type from each one's schema
	// instead (god.RegisterSchemaComponents), so tweens, scripts and Has
	// checks see them, while no code of their game runs. [PrefabGame]
	// leaves it unset.
	DataOnly bool
}

// Page is what the host page tells the game: which stage and file to open,
// where the workspace's assets are, and how to reach the editor host.
type Page struct {
	// Stage is the stage to run; "" means StageWorld.
	Stage Stage
	// Path is the asset key of the first file; "" means Game.World.
	Path string
	// GOD holds the texts of the project's GOD files. Build registers the
	// components they name that the program has not registered, so a
	// prefab that uses a component of the game opens without the game's
	// code: as types built from their schemas, or as data only with
	// [Game.DataOnly]. The problems of a file (one that does not parse, a
	// bad entry, which is skipped, or a schema no type can be built for,
	// whose component stays data only) are logged and sent to the host as
	// "error" messages.
	GOD []string
	// GameScript is the text of the project's game.gs, "" for none. A
	// script game's editor build (tools/wpix-runtime, tags editor) builds
	// its [Game] from it; the host itself does not read it. Like Files and
	// GOD it is a page field, not a message, so the protocol version does
	// not change.
	GameScript string
	// GameConfig is the text of the project's game.json, "" for none; a
	// page field for the same reader as GameScript.
	GameConfig string
	// AssetList is the URL of the host's listing endpoint, "" for none.
	// HTTP cannot list directories, so the host page serves the folders and
	// files of each folder on request (doc/design/tool-shell.md); the page
	// asks for the root first and a package's folder the first time it
	// looks inside it, never for the whole workspace at once. Without it
	// the page lists only the game's own files, and an asset library over
	// AssetBase needs an assets.catalog.json.
	AssetList string
	// AssetBase is the URL of the workspace's asset root, "" for none.
	AssetBase string
	// Headless runs without a visible window and without sound: [Build] sets
	// Config.NoAudio and, when the config has no input source, an
	// input.ManualSource, and [Run] uses [headless.Run], which still draws
	// where the machine has a display. It needs a bridge to a host (the game
	// ends with the connection).
	Headless bool
	// Play starts Play once the file is open. It is for a start without an
	// editor host; a host sends a message.
	Play bool
	// Ending, when set, runs when the game is over and before its window
	// closes, which on Linux may block (see shotenv.EndWithin).
	Ending func()
	// Connect connects the bridge to the editor host. Nil, or returning
	// false, runs a plain editor session.
	Connect func(editor.Config) (*bridge.Bridge, bool)
}

// PageFromHost reads the page the game runs in: the stage, first file and
// asset root the editor host put on globalThis.weakpixelHost. Outside a browser
// it returns a Page that connects to nothing.
func PageFromHost() Page {
	base, _ := hostlink.AssetBase()
	list, _ := hostlink.AssetList()
	return Page{
		Stage:      Stage(hostlink.Stage()),
		Path:       hostlink.Path(),
		AssetList:  list,
		GOD:        hostlink.GOD(),
		GameScript: hostlink.GameScript(),
		GameConfig: hostlink.GameConfig(),
		AssetBase:  base,
		Headless:   hostlink.Headless(),
		Connect:    bridge.ConnectHost,
	}
}

// runHeadless is headless.Run; tests replace it, because a process can open one
// window only and ends with it.
var runHeadless = headless.Run

// Run is the main of an editor build: it builds the game for the page it
// runs in and runs it until the window closes.
//
// With WPIX_HEADLESS=1 there is no visible window ([Page.Headless]); see
// [headless.Run].
func Run(g Game) error { return RunPage(g, PageFromHost()) }

// RunPage is [Run] for a page the caller built, such as one whose stage the
// program fixes.
func RunPage(g Game, p Page) error {
	connected := false
	if connect := p.Connect; connect != nil {
		p.Connect = func(cfg editor.Config) (*bridge.Bridge, bool) {
			b, ok := connect(cfg)
			connected = connected || ok
			return b, ok
		}
	}
	e, sess, err := Build(g, p)
	if err != nil {
		return err
	}
	if p.Headless {
		defer e.Close()
		if !connected {
			return fmt.Errorf("host: %s=1 needs a host to run for: set %s", hostlink.EnvHeadless, hostlink.EnvBridge)
		}
		return runHeadless(e)
	}
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle("Weakpixel Engine editor")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	// The session skips frames when nothing changed (game.DrawGate): the
	// screen must keep the last frame instead of being cleared. Every drawn
	// frame fills the whole screen, so nothing else changes.
	ebiten.SetScreenClearedEveryFrame(false)
	wakeOnInput(sess.Wake)
	// In a web page the screen is transparent, so the bars around the
	// game's letterboxed screen show the page's background (the host's
	// light or dark look) instead of black.
	runErr := ebiten.RunGameWithOptions(&endingGame{e, p.Ending}, &ebiten.RunGameOptions{ScreenTransparent: transparentScreen})
	e.Close()
	return runErr
}

// endingGame is an engine that calls ending, unless it is nil, when its Update
// ends the game.
type endingGame struct {
	*game.Engine
	ending func()
}

// Update implements ebiten.Game.
func (g *endingGame) Update() error {
	err := g.Engine.Update()
	if err != nil && g.ending != nil {
		g.ending()
		g.ending = nil
	}
	return err
}

// Build creates the engine and the editor session for page p without
// running it, so tests can tick it. In the world stage the session starts
// paused on p.Path; with a bridge the document comes from the editor host,
// without one the host opens the file from the assets.
func Build(g Game, p Page) (*game.Engine, *editor.Session, error) {
	if g.Config == nil {
		return nil, nil, fmt.Errorf("host: Game.Config is nil")
	}
	stage := p.Stage
	if stage == "" {
		stage = StageWorld
	}
	if stage != StagePrefab && stage != StageWorld {
		return nil, nil, fmt.Errorf("host: unknown stage %q", stage)
	}
	godErrs := registerGOD(p.GOD, g.DataOnly)
	fsys, err := assetFS(g, p)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := g.Config(fsys)
	if err != nil {
		return nil, nil, err
	}
	path := p.Path
	if path == "" {
		path = g.World
	}
	// Nobody watches a headless run or one that takes pictures: no pacing.
	ecfg := editor.Config{Path: path, FixedRate: p.Headless || game.IsHidden(), Screen: gameScreen(cfg), IntegerScale: cfg.IntegerScale}
	if stage == StagePrefab {
		ecfg.Stage = &editor.Stage{}
		cfg.Background = prefabBackground
		cfg.CameraRig = camera.Rig{}
	}
	// The editor stages use the whole view, whatever the game's configured
	// resolution; only Play in a world switches to that (editor.Config.Screen).
	// IntegerScale makes the logical screen the window itself at
	// scale 1, with no letterbox bars.
	cfg.Width, cfg.Height, cfg.IntegerScale = fillWindow, fillWindow, true
	var (
		sess *editor.Session
		br   *bridge.Bridge
	)
	if p.Connect != nil {
		if b, ok := p.Connect(ecfg); ok {
			br = b
			if inv, ok := fsys.(interface{ Invalidate(...string) }); ok {
				br.OnAssetsChanged(func(keys []string) { inv.Invalidate(keys...) })
			}
			cfg.Tool, sess = br, br.Session
			cfg.OnAssetError = reportTo(br, cfg.OnAssetError)
			for _, err := range godErrs {
				br.ReportError(err)
			}
		}
	}
	plain := sess == nil
	if plain {
		sess = editor.New(ecfg)
		cfg.Tool = sess
	}
	// An editor page opens one file of a library of any size: it must not
	// preload the entries of global/ (the game does, in its own build).
	cfg.AssetsOnDemand = cfg.Library != nil
	if p.Headless {
		cfg.NoAudio = true
		if cfg.Input.Source == nil {
			cfg.Input.Source = &input.ManualSource{}
		}
	}
	e := game.New(cfg)
	if stage == StagePrefab {
		if g.Prefab != nil {
			g.Prefab(e)
		}
		installStageScripts(e)
	} else if g.Setup != nil {
		g.Setup(e)
	}
	if rt := script.Of(e.World()); rt != nil && br != nil {
		rt.AlsoReport(br.ReportScriptError)
	}
	if plain && path != "" {
		file := path
		if key, _, ok := editor.WorldPath(path); ok {
			file = key // "<world>#<room>" opens a room of the world's file
		}
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			e.Close()
			return nil, nil, err
		}
		if err := sess.Open(data); err != nil {
			e.Close()
			return nil, nil, err
		}
		if p.Play {
			sess.Play()
		}
	}
	return e, sess, nil
}

// installStageScripts gives the prefab stage the script runtime and the
// behaviors runner in StageSimulate, so a prefab's behaviors run in Play,
// unless Game.Prefab installed a runtime itself (then the game runs its
// behaviors where it wants them). The runtime uses the default
// script.Config.
func installStageScripts(e *game.Engine) {
	if script.Of(e.World()) != nil {
		return
	}
	script.Install(e, script.Config{})
	e.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
}

// registerGOD registers the components of the page's GOD files, as data
// only or as schema components (see [Game.DataOnly]), and returns their
// problems, each prefixed with the file's index, after logging them. A
// file with a bad entry still registers the rest.
func registerGOD(files []string, dataOnly bool) []error {
	register := god.RegisterSchemaComponents
	if dataOnly {
		register = god.RegisterDataOnly
	}
	var errs []error
	for i, text := range files {
		if err := register(strings.NewReader(text)); err != nil {
			err = fmt.Errorf("host: GOD file %d: %w", i, err)
			log.Print(err)
			errs = append(errs, err)
		}
	}
	return errs
}

// reportTo returns an OnAssetError that sends every asset error to the
// extension through br, so a broken file (a shader that does not compile
// after a save) shows up in the host, and then calls next, or logs when next is
// nil as the engine does by default.
func reportTo(br *bridge.Bridge, next func(error)) func(error) {
	if next == nil {
		next = func(err error) { log.Print(err) }
	}
	return func(err error) {
		br.ReportError(err)
		next(err)
	}
}

// assetFS is the FS the game reads: the workspace over HTTP when the page
// has one, layered over the game's own files.
func assetFS(g Game, p Page) (fs.FS, error) {
	var own fs.FS
	if g.FS != nil {
		var err error
		if own, err = g.FS(); err != nil {
			return nil, err
		}
	}
	if p.AssetBase == "" {
		return own, nil
	}
	web, err := httpfs.New(p.AssetBase, nil)
	if err != nil {
		return nil, err
	}
	var list dirLister = noList{}
	if p.AssetList != "" {
		l, err := assetlist.New(p.AssetList, nil)
		if err != nil {
			return nil, err
		}
		list = l
	}
	return newLayeredFS(web, own, list), nil
}

// noList is the lister of a page without a listing endpoint: the workspace
// has no folders, so only the game's own files list.
type noList struct{}

func (noList) IsDir(name string) bool                { return name == "." }
func (noList) ReadDir(string) ([]fs.DirEntry, error) { return nil, nil }
func (noList) ListTree(string) error                 { return nil }
func (noList) Invalidate(...string)                  {}

// gameScreen is the logical resolution the game runs at on its own:
// game.Config's, or its default where the config leaves it out.
func gameScreen(cfg game.Config) image.Point {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return image.Pt(640, 360)
	}
	return image.Pt(cfg.Width, cfg.Height)
}

// fillWindow is the logical size a stage is configured with. With
// IntegerScale the engine picks the largest whole scale that fits that size
// in the window, which is 1 for any window smaller than this: the logical
// screen is then the window itself, and the viewport, the mouse and the
// overlays all work in the same pixels.
const fillWindow = 1 << 14
