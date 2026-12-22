package host

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/asset/httpfs"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/editor/internal/assetlist"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/script"
)

// emptyLevel is a level document with no objects.
const emptyLevel = `{"objects":[]}`

// testGame is a Game over an in-memory FS that records what the host calls.
type testGame struct {
	Game
	setup int
}

func newTestGame() *testGame {
	files := fstest.MapFS{"a/one.level.json": {Data: []byte(emptyLevel)}}
	g := &testGame{}
	g.Game = Game{
		FS:    func() (fs.FS, error) { return files, nil },
		Level: "a/one.level.json",
		Config: func(fsys fs.FS) (game.Config, error) {
			return game.Config{NoAudio: true, InlineAssets: true, FS: fsys, Width: 320, Height: 180, Input: game.InputConfig{Source: &input.ManualSource{}}}, nil
		},
		Setup: func(*game.Engine) { g.setup++ },
	}
	return g
}

type nullHost struct{}

func (nullHost) Send([]byte) {}

// connector is a Page.Connect that attaches a bridge with no extension and
// keeps it.
type connector struct{ b *bridge.Bridge }

func (c *connector) connect(cfg editor.Config) (*bridge.Bridge, bool) {
	c.b = bridge.New(cfg, nullHost{})
	return c.b, true
}

func TestLevelStage(t *testing.T) {
	g := newTestGame()
	e, s, err := Build(g.Game, Page{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if g.setup != 1 {
		t.Errorf("setup %d calls, want 1", g.setup)
	}
	if s.Level() == nil {
		t.Error("the level is not open without a host page")
	}
	if w, h := e.Layout(960, 640); w != 320 || h != 180 {
		t.Errorf("level stage layout %dx%d, want configured 320x180", w, h)
	}
	s.Play()
	if !s.Playing() {
		t.Error("the level stage cannot play")
	}
}

func TestPrefabStage(t *testing.T) {
	g := newTestGame()
	e, s, err := Build(g.Game, Page{Stage: StagePrefab, Path: "a/one.level.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if g.setup != 0 {
		t.Errorf("setup %d calls, want 0", g.setup)
	}
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if !e.ToolPaused() {
		t.Error("the prefab stage is not paused in edit mode")
	}
	s.Play()
	if !s.Playing() {
		t.Fatal("the prefab stage cannot play")
	}
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if e.ToolPaused() {
		t.Error("the prefab stage is paused in Play")
	}
	if script.Of(e.World()) == nil {
		t.Error("the prefab stage has no script runtime")
	}
}

// TestWorldStage: the world stage runs Game.Setup like the level stage but
// loads no backdrop: a world's rooms spawn their own maps.
func TestWorldStage(t *testing.T) {
	g := newTestGame()
	g.Backdrop = func(*game.Engine, string) func() {
		t.Error("the world stage loaded a backdrop")
		return nil
	}
	c := &connector{}
	e, _, err := Build(g.Game, Page{Stage: StageWorld, Path: "a/forest.world.json", Connect: c.connect})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if g.setup != 1 {
		t.Errorf("setup %d calls, want 1", g.setup)
	}
	if w, h := e.Layout(960, 640); w != 960 || h != 640 {
		t.Errorf("world stage layout %dx%d, want full view 960x640", w, h)
	}
}

func TestUnknownStage(t *testing.T) {
	if _, _, err := Build(newTestGame().Game, Page{Stage: "bogus"}); err == nil {
		t.Error("an unknown stage was accepted")
	}
}

// TestBackdropFollowsPackage: the backdrop loads for the first file and is
// replaced only when an opened file belongs to another package.
func TestBackdropFollowsPackage(t *testing.T) {
	g := newTestGame()
	var log []string
	g.Backdrop = func(_ *game.Engine, key string) func() {
		log = append(log, "load "+key)
		return func() { log = append(log, "unload "+key) }
	}
	var c connector
	e, _, err := Build(g.Game, Page{Connect: c.connect, Path: "a/one.level.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, key := range []string{"a/two.level.json", "b/one.level.json", "b/two.level.json", "loose.level.json"} {
		msg, _ := json.Marshal(map[string]string{"type": "open", "path": key, "text": emptyLevel})
		c.b.Receive(msg)
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"load a/one.level.json",
		"unload a/one.level.json", "load b/one.level.json",
		"unload b/one.level.json",
	}
	if !slices.Equal(log, want) {
		t.Errorf("backdrop calls %q, want %q", log, want)
	}
}

// TestDefaultBackdropPerFile: the default backdrop is the sibling map of the
// edited level file, else the package's base level, and follows the file.
func TestDefaultBackdropPerFile(t *testing.T) {
	files := fstest.MapFS{
		"start/level-1.level.json": {Data: []byte(emptyLevel)},
		"start/level-1.tmj":        {Data: []byte(`{}`)},
		"start/level-2.level.json": {Data: []byte(emptyLevel)},
		"start/start.world":        {Data: []byte(`{"maps":[]}`)},
		"start/start.level.json":   {Data: []byte(emptyLevel)},
	}
	g := newTestGame()
	g.FS = func() (fs.FS, error) { return files, nil }
	g.Config = func(fsys fs.FS) (game.Config, error) {
		lib, err := library.Open(fsys)
		if err != nil {
			return game.Config{}, err
		}
		return game.Config{NoAudio: true, Library: lib, Width: 320, Height: 180, Input: game.InputConfig{Source: &input.ManualSource{}}}, nil
	}
	var c connector
	e, _, err := Build(g.Game, Page{Connect: c.connect, Path: "start/level-1.level.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	backdrop := func() string {
		var got []string
		for _, l := range e.Levels() {
			if !strings.HasSuffix(l.Path(), ".json") {
				got = append(got, l.Path())
			}
		}
		return strings.Join(got, ",")
	}
	open := func(key string) {
		msg, _ := json.Marshal(map[string]string{"type": "open", "path": key, "text": emptyLevel})
		c.b.Receive(msg)
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ key, want string }{
		{"start/level-1.level.json", "start/level-1.tmj"},
		{"start/level-1.level.json", "start/level-1.tmj"},
		{"start/level-2.level.json", "start/start"},
		{"start/start.level.json", "start/start.world"},
		{"start/level-1.level.json", "start/level-1.tmj"},
		{"global/x.prefab.json", ""},
	} {
		open(tc.key)
		if got := backdrop(); got != tc.want {
			t.Errorf("after %s: backdrop %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestNoBackdrop(t *testing.T) {
	g := newTestGame()
	g.NoBackdrop = true
	g.Backdrop = func(*game.Engine, string) func() {
		t.Error("the backdrop was loaded despite NoBackdrop")
		return nil
	}
	e, _, err := Build(g.Game, Page{})
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
}

// TestLayeredFSDirectories: directories come from the page's file index and
// the game's own files even when the HTTP side answers them with 401, as
// VSCode's webview server does.
func TestLayeredFSDirectories(t *testing.T) {
	web := http.StatusUnauthorized
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(web) // directories, and everything else the test asks
	}))
	defer srv.Close()
	h, err := httpfs.New(srv.URL+"/assets/", nil)
	if err != nil {
		t.Fatal(err)
	}
	l := newLayeredFS(h, fstest.MapFS{"a/b.txt": {Data: []byte("x")}}, listOver(t, fstest.MapFS{"a/c.txt": {}, "d/e.txt": {}}))
	for _, dir := range []string{".", "a", "d"} {
		if _, err := fs.ReadDir(l, dir); err != nil {
			t.Errorf("ReadDir(%q): %v", dir, err)
		}
	}
	var walked []string
	err = fs.WalkDir(l, ".", func(p string, _ fs.DirEntry, err error) error {
		walked = append(walked, p)
		return err
	})
	if err != nil || len(walked) != 6 { // ., a, a/b.txt, a/c.txt, d, d/e.txt
		t.Errorf("WalkDir: %v, %v", walked, err)
	}
}

// listOver serves the listing endpoint over files and returns the client of it.
func listOver(t *testing.T, files fs.FS) *assetlist.FS {
	t.Helper()
	srv := httptest.NewServer(assetlist.Handler(files))
	t.Cleanup(srv.Close)
	l, err := assetlist.New(srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// workspace serves files like a host page does: the files at /assets/ and
// the listing endpoint at /list. It returns the server and the page fields
// that point at them.
func workspace(t *testing.T, files fstest.MapFS) (base, list string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/assets/", http.StripPrefix("/assets", http.FileServer(http.FS(files))))
	mux.Handle("/list", assetlist.Handler(files))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL + "/assets/", srv.URL + "/list"
}

// TestLayeredFSNoOwn: with no game files the index alone lists, and files
// read through HTTP.
func TestLayeredFSNoOwn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/assets/a/c.txt" {
			w.Write([]byte("hi"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	h, err := httpfs.New(srv.URL+"/assets/", nil)
	if err != nil {
		t.Fatal(err)
	}
	l := newLayeredFS(h, nil, listOver(t, fstest.MapFS{"a/c.txt": {}}))
	if es, err := fs.ReadDir(l, "a"); err != nil || len(es) != 1 {
		t.Fatalf("ReadDir: %v, %v", es, err)
	}
	if data, err := fs.ReadFile(l, "a/c.txt"); err != nil || string(data) != "hi" {
		t.Fatalf("ReadFile: %q, %v", data, err)
	}
	if _, err := fs.ReadFile(l, "missing"); err == nil {
		t.Fatal("ReadFile of a missing file succeeded")
	}
}

// recordHost keeps what the bridge sends to the extension.
type recordHost struct{ msgs []map[string]any }

func (h *recordHost) Send(data []byte) {
	var m map[string]any
	if json.Unmarshal(data, &m) == nil {
		h.msgs = append(h.msgs, m)
	}
}

// TestAssetErrorsReachExtension: a failed asset is sent as an "error"
// message, and the game's own OnAssetError still runs.
func TestAssetErrorsReachExtension(t *testing.T) {
	g := newTestGame()
	game0 := g.Config
	var own []error
	g.Config = func(fsys fs.FS) (game.Config, error) {
		cfg, err := game0(fsys)
		cfg.OnAssetError = func(err error) { own = append(own, err) }
		return cfg, err
	}
	rec := &recordHost{}
	connect := func(cfg editor.Config) (*bridge.Bridge, bool) { return bridge.New(cfg, rec), true }
	e, _, err := Build(g.Game, Page{Connect: connect, Path: "a/one.level.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	render.LoadShader(e.Assets().Global(), "fx/missing.kage")
	// The load runs inline: tick until its failure is reported.
	for range 60 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		if len(own) > 0 {
			break
		}
	}
	var got []string
	for _, m := range rec.msgs {
		if m["type"] == "error" {
			got = append(got, m["message"].(string))
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "fx/missing.kage") {
		t.Fatalf("error messages = %v", got)
	}
	if len(own) != 1 {
		t.Fatalf("the game's OnAssetError ran %d times, want 1", len(own))
	}
}

// TestHeadless runs the host the way an MCP server starts a game: environment
// variables name the listener, the stage and the file, and the game ticks
// without a window until the host closes the connection.
func TestHeadless(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv(bridge.EnvBridge, ln.Addr().String())
	t.Setenv(bridge.EnvBridgeToken, "tok")
	t.Setenv(hostlink.EnvHeadless, "1")
	t.Setenv(hostlink.EnvPath, "a/one.level.json")
	g := newTestGame()
	g.Config = func(fsys fs.FS) (game.Config, error) {
		return game.Config{FS: fsys, Width: 320, Height: 180}, nil // no input source, audio on
	}
	done := make(chan error, 1)
	go func() { done <- Run(g.Game) }()

	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	next := func() map[string]any {
		t.Helper()
		line, err := readLine(r)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if line, _ := readLine(r); string(line) != "tok" {
		t.Fatalf("token line %q", line)
	}
	if m := next(); m["type"] != "ready" {
		t.Fatalf("first message %v", m)
	}
	doc, _ := json.Marshal(map[string]string{"type": "document", "text": emptyLevel})
	conn.Write(append(doc, '\n'))
	for m := next(); m["type"] != "applied"; m = next() {
	}
	conn.Write([]byte(`{"type":"play"}` + "\n"))
	for m := next(); m["type"] != "mode"; m = next() {
		if m["type"] == "error" {
			t.Fatalf("error from the game: %v", m)
		}
	}
	conn.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil after the host left", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the headless game did not end with the connection")
	}
}

// TestHeadlessNeedsHost: a headless run with nobody to serve is an error, not
// an engine ticking forever.
func TestHeadlessNeedsHost(t *testing.T) {
	t.Setenv(hostlink.EnvHeadless, "1")
	t.Setenv(bridge.EnvBridge, "")
	g := newTestGame()
	if err := Run(g.Game); err == nil || !strings.Contains(err.Error(), bridge.EnvBridge) {
		t.Errorf("Run = %v, want an error naming %s", err, bridge.EnvBridge)
	}
}

func TestBuildHeadless(t *testing.T) {
	g := newTestGame()
	g.Config = func(fsys fs.FS) (game.Config, error) { return game.Config{FS: fsys}, nil }
	e, s, err := Build(g.Game, Page{Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	// RunHeadless ticks on its own clock: the session must not pace it.
	if s.Rates() != (editor.Rates{}) || !s.DrawFrame(e) {
		t.Errorf("a headless session paces the game: rates %+v", s.Rates())
	}
}

// TestBuildPaces: a session in a window paces the game with the default
// rates.
func TestBuildPaces(t *testing.T) {
	g := newTestGame()
	e, s, err := Build(g.Game, Page{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if s.Rates() != editor.DefaultRates {
		t.Errorf("rates %+v, want the defaults", s.Rates())
	}
}

// readLine reads one message line.
func readLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadBytes('\n')
	return bytes.TrimRight(line, "\r\n"), err
}

// armorGOD names the component host.<name>, which no package registers.
func armorGOD(name string) string {
	return `{"version":0,"components":[{"group":"host","name":"` + name + `","schema":{"type":"object",
"properties":{"Value":{"type":"integer","format":"int32","minimum":-2147483648,"maximum":2147483647}},"required":["Value"]}}]}`
}

// armorDoc is a prefab with a transform, a sprite and host.<name>.
func armorDoc(name string) string {
	return `{"objects":[{"id":"k","components":{
"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},
"Sprite":{"Layer":0,"Origin":{"X":0,"Y":0},"FlipX":false,"FlipY":false,"Tint":"#00000000","Blend":0,"Hidden":false},
"host.` + name + `":{"Value":3}}}]}`
}

// TestPrefabGameGODComponents: the built-in game opens a prefab that holds
// a component only a GOD file of the page names, served over HTTP like the
// workspace of a host page, without any game code. By default the
// component is a schema component in the world; with Game.DataOnly it is
// data only and the world does not have it. Each case uses its own key, as
// the registries are process-wide.
func TestPrefabGameGODComponents(t *testing.T) {
	tests := []struct {
		name, key string
		dataOnly  bool
	}{
		{"schema component", "Armor", false},
		{"data only", "Plate", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := PrefabGame()
			g.DataOnly = tt.dataOnly
			e, sess := openPrefab(t, g, armorGOD(tt.key), armorDoc(tt.key))
			ent, ok := sess.Entity("k")
			if !ok {
				t.Fatal("no entity k")
			}
			c, registered := god.LookupComponent("host", tt.key)
			if registered == tt.dataOnly {
				t.Fatalf("host.%s registered = %v with DataOnly %v", tt.key, registered, tt.dataOnly)
			}
			if tt.dataOnly {
				if _, ok := god.DataOnlyComponent("host." + tt.key); !ok {
					t.Fatalf("host.%s is not data only", tt.key)
				}
				return
			}
			v := e.World().GetCompOrNil(ent, c.RuntimeID)
			if v == nil {
				t.Fatalf("entity k has no host.%s", tt.key)
			}
			if got := reflect.ValueOf(v).Elem().FieldByName("Value").Interface(); got != int32(3) {
				t.Fatalf("host.%s.Value = %v, want 3", tt.key, got)
			}
		})
	}
}

// openPrefab builds g's prefab stage on a page with the GOD file godText
// and the prefab doc, sends the document as the extension does, and ticks
// until it is applied.
func openPrefab(t *testing.T, g Game, godText, doc string) (*game.Engine, *editor.Session) {
	t.Helper()
	e, sess, _ := openPrefabFiles(t, g, godText, doc, nil)
	return e, sess
}

// openPrefabFiles is openPrefab with more workspace files (asset key to
// text) and no GOD file for an empty godText; it also returns what the
// bridge sent.
func openPrefabFiles(t *testing.T, g Game, godText, doc string, more map[string]string) (*game.Engine, *editor.Session, *recordHost) {
	t.Helper()
	files := fstest.MapFS{
		"assets.catalog.json":  {Data: []byte(`{"version":0}`)},
		"global/k.prefab.json": {Data: []byte(doc)},
	}
	for k, text := range more {
		files[k] = &fstest.MapFile{Data: []byte(text)}
	}
	base, list := workspace(t, files)
	rec := &recordHost{}
	var br *bridge.Bridge
	connect := func(cfg editor.Config) (*bridge.Bridge, bool) { br = bridge.New(cfg, rec); return br, true }
	var gods []string
	if godText != "" {
		gods = []string{godText}
	}
	page := Page{
		Stage: StagePrefab, Path: "global/k.prefab.json", AssetBase: base, AssetList: list,
		GOD: gods, Connect: connect,
	}
	e, sess, err := Build(g, page)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	msg, _ := json.Marshal(map[string]string{"type": "document", "text": doc})
	br.Receive(msg)
	for range 400 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		for _, m := range rec.msgs {
			if m["type"] == "applied" {
				if m["error"] != "" {
					t.Fatalf("applied with error %v", m["error"])
				}
				if m := firstOfType(rec.msgs, "error"); m != nil {
					t.Fatalf("error message: %v", m["message"])
				}
				return e, sess, rec
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no applied message: %v", rec.msgs)
	return nil, nil, nil
}

// firstOfType returns the first message of type typ, or nil.
func firstOfType(msgs []map[string]any, typ string) map[string]any {
	for _, m := range msgs {
		if m["type"] == typ {
			return m
		}
	}
	return nil
}

// TestPrefabStageFillsWindow: the prefab stage's logical screen is the
// window, so no letterbox bars show whatever the game's resolution is.
func TestPrefabStageFillsWindow(t *testing.T) {
	files := fstest.MapFS{"assets.catalog.json": {Data: []byte(`{"version":0}`)}}
	base, list := workspace(t, files)
	page := Page{Stage: StagePrefab, AssetBase: base, AssetList: list}
	e, _, err := Build(PrefabGame(), page)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, size := range [][2]int{{1280, 720}, {900, 1000}} {
		if w, h := e.Layout(size[0], size[1]); w != size[0] || h != size[1] {
			t.Errorf("Layout(%d, %d) = %d x %d, want the window size", size[0], size[1], w, h)
		}
	}
}

// coinGOD is a GOD file as wpix gen writes it for a game package without a
// group: the engine components it uses repeated, ungrouped, beside the
// game's own ungrouped component and class.
const coinGOD = `{"version":0,"components":[
{"name":"Transform","schema":{"type":"object"}},
{"name":"Sprite","schema":{"type":"object"}},
{"name":"HostPickup","schema":{"type":"object","properties":{"Value":{"type":"integer"}}}}],
"objects":[{"components":[
{"component":"Transform"},{"component":"Sprite"},{"component":"HostPickup"}]}]}`

const coinDoc = `{"objects":[{"id":"c","components":{
"Transform":{},"Sprite":{},"HostPickup":{"Value":3}}}]}`

// TestPrefabGameUngroupedGOD: the prefab stage knows a game's ungrouped
// components and classes from its GOD file, and a GOD file it cannot read
// reaches the host as an "error" message after "ready".
func TestPrefabGameUngroupedGOD(t *testing.T) {
	files := fstest.MapFS{
		"assets.catalog.json":  {Data: []byte(`{"version":0}`)},
		"global/c.prefab.json": {Data: []byte(coinDoc)},
	}
	base, list := workspace(t, files)
	rec := &recordHost{}
	var br *bridge.Bridge
	connect := func(cfg editor.Config) (*bridge.Bridge, bool) { br = bridge.New(cfg, rec); return br, true }
	page := Page{
		Stage: StagePrefab, Path: "global/c.prefab.json", AssetBase: base, AssetList: list,
		GOD:     []string{coinGOD, `{"version":7}`},
		Connect: connect,
	}
	e, _, err := Build(PrefabGame(), page)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	msg, _ := json.Marshal(map[string]string{"type": "document", "text": coinDoc})
	br.Receive(msg)
	for range 400 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		for _, m := range rec.msgs {
			if m["type"] == "applied" {
				if m["error"] != "" {
					t.Fatalf("applied with error %v", m["error"])
				}
				checkGODError(t, rec.msgs)
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no applied message: %v", rec.msgs)
}

// checkGODError checks that the one GOD file error came after "ready".
func checkGODError(t *testing.T, msgs []map[string]any) {
	t.Helper()
	ready := -1
	var errs []string
	for i, m := range msgs {
		switch m["type"] {
		case "ready":
			ready = i
		case "error":
			if ready < 0 {
				t.Fatalf("error before ready: %v", m["message"])
			}
			errs = append(errs, m["message"].(string))
		}
	}
	if len(errs) != 1 || !strings.Contains(errs[0], "GOD file 1") || !strings.Contains(errs[0], "unsupported version 7") {
		t.Fatalf("error messages = %v, want the one of GOD file 1", errs)
	}
}

// stageProbe is a runner that counts its runs; edit says whether it is a
// game.EditRunner that runs while the editor pauses the game.
type stageProbe struct {
	runs int
	edit bool
}

func (p *stageProbe) Run(*game.Context)     { p.runs++ }
func (p *stageProbe) RunsWhilePaused() bool { return p.edit }

// TestGamePrefab: Game.Prefab runs in the prefab stage only, after the
// engine exists. Its EditRunner systems run in edit mode, its plain systems
// in Play only. The level stage never calls it.
func TestGamePrefab(t *testing.T) {
	for _, stage := range []Stage{StagePrefab, StageLevel} {
		t.Run(string(stage), func(t *testing.T) {
			g := newTestGame()
			edit, plain := &stageProbe{edit: true}, &stageProbe{}
			calls := 0
			g.Prefab = func(e *game.Engine) {
				calls++
				e.AddRunner(game.StageSimulate, "edit probe", edit)
				e.AddRunner(game.StageSimulate, "plain probe", plain)
			}
			e, s, err := Build(g.Game, Page{Stage: stage, Path: "a/one.level.json"})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			if stage == StageLevel {
				if calls != 0 {
					t.Fatalf("Prefab called %d times in the level stage", calls)
				}
				return
			}
			if calls != 1 {
				t.Fatalf("Prefab called %d times, want 1", calls)
			}
			for range 3 {
				if err := e.Update(); err != nil {
					t.Fatal(err)
				}
			}
			if edit.runs == 0 {
				t.Error("the EditRunner did not run in the prefab stage")
			}
			if plain.runs != 0 {
				t.Errorf("a plain system ran %d times in the prefab stage's edit mode", plain.runs)
			}
			s.Play()
			for range 3 {
				if err := e.Update(); err != nil {
					t.Fatal(err)
				}
			}
			if plain.runs != 3 {
				t.Errorf("a plain system ran %d times in 3 ticks of the prefab stage's Play", plain.runs)
			}
		})
	}
}

// TestBuildIsOnDemand checks that an editor page boots a library without
// loading global/'s entries or touching a package it does not use.
func TestBuildIsOnDemand(t *testing.T) {
	files := fstest.MapFS{
		"global/ui.png":          {Data: []byte("png")},
		"a/one.level.json":       {Data: []byte(emptyLevel)},
		"big/readme.json":        {Data: []byte(`{}`)},
		"big/deep/tex.png":       {Data: []byte("png")},
		"big/deep/more/tex2.png": {Data: []byte("png")},
	}
	reads := map[string]int{}
	g := newTestGame()
	g.FS = func() (fs.FS, error) { return files, nil }
	g.Config = func(fsys fs.FS) (game.Config, error) {
		lib, err := library.Open(countReads{fsys, reads})
		if err != nil {
			return game.Config{}, err
		}
		return game.Config{NoAudio: true, Library: lib, Width: 320, Height: 180, Input: game.InputConfig{Source: &input.ManualSource{}}}, nil
	}
	e, _, err := Build(g.Game, Page{Path: "a/one.level.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for range 5 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if _, total := e.Assets().Global().Progress(); total != 0 {
		t.Errorf("the page loaded %d assets of global/ at boot, want none", total)
	}
	for name, n := range reads {
		if strings.HasPrefix(name, "big") {
			t.Errorf("the page read %s (%d times): a package it does not use", name, n)
		}
	}
}

// TestPageRequestsDoNotGrow checks what an editor page asks the host for when
// a world and a level open: the same requests however many files lie around
// that nothing refers to, in global/ and in a package of their own. The only
// trees it lists are script library folders.
func TestPageRequestsDoNotGrow(t *testing.T) {
	requests := func(t *testing.T, stage Stage, key string, unrelated int) []string {
		files := fstest.MapFS{
			"library.json":          {Data: []byte(`{}`)},
			"global/lib/ai/ai.gs":   {Data: []byte("package ai\n")},
			"global/pack/info.json": {Data: []byte(`{}`)},
			"pack/info.json":        {Data: []byte(`{}`)},
			"a/one.level.json":      {Data: []byte(emptyLevel)},
			"a/forest.world.json":   {Data: []byte(`{"version":0,"tileWidth":16,"tileHeight":16,"rooms":[]}`)},
		}
		for i := range unrelated {
			files[fmt.Sprintf("global/pack/f%d/t%d.png", i%100, i)] = &fstest.MapFile{Data: []byte("png")}
			files[fmt.Sprintf("pack/f%d/t%d.png", i%100, i)] = &fstest.MapFile{Data: []byte("png")}
		}
		var mu sync.Mutex
		var got []string
		mux := http.NewServeMux()
		mux.Handle("/assets/", http.StripPrefix("/assets", http.FileServer(http.FS(files))))
		mux.Handle("/list", assetlist.Handler(files))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			got = append(got, r.Method+" "+r.URL.String())
			mu.Unlock()
			mux.ServeHTTP(w, r)
		}))
		defer srv.Close()

		g := newTestGame()
		g.FS = nil
		g.Config = func(fsys fs.FS) (game.Config, error) {
			lib, err := library.Open(fsys)
			if err != nil {
				return game.Config{}, err
			}
			return game.Config{NoAudio: true, InlineAssets: true, Library: lib, Width: 320, Height: 180, Input: game.InputConfig{Source: &input.ManualSource{}}}, nil
		}
		var c connector
		e, _, err := Build(g.Game, Page{Stage: stage, Path: key, AssetBase: srv.URL + "/assets/", AssetList: srv.URL + "/list", Connect: c.connect})
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		for range 10 {
			if err := e.Update(); err != nil {
				t.Fatal(err)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		return slices.Sorted(slices.Values(got))
	}
	for _, tc := range []struct {
		name  string
		stage Stage
		key   string
	}{
		{"level", StageLevel, "a/one.level.json"},
		{"world", StageWorld, "a/forest.world.json"},
		{"prefab", StagePrefab, "a/one.level.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			small, big := requests(t, tc.stage, tc.key, 0), requests(t, tc.stage, tc.key, 10000)
			if len(small) == 0 {
				t.Fatal("the page asked for nothing")
			}
			if !slices.Equal(small, big) {
				t.Errorf("the requests depend on the unrelated files:\nwithout: %q\nwith:    %q", small, big)
			}
			for _, r := range big {
				if strings.Contains(r, "depth=all") && !strings.HasSuffix(r, "%2Flib") {
					t.Errorf("the page listed a whole tree: %s", r)
				}
			}
			t.Logf("%d requests: %q", len(big), big)
		})
	}
}

// countReads counts the paths read from the wrapped file system.
type countReads struct {
	fs.FS
	n map[string]int
}

func (c countReads) Open(name string) (fs.File, error) {
	c.n[name]++
	return c.FS.Open(name)
}

// TestAssetsChangedRelists checks that a file the host creates shows in the
// page's folder listing after its assetsChanged message, and that a folder
// the page never looked into costs no request.
func TestAssetsChangedRelists(t *testing.T) {
	files := fstest.MapFS{
		"assets.catalog.json":  {Data: []byte(`{"version":0}`)},
		"global/k.prefab.json": {Data: []byte(`{"objects":[]}`)},
	}
	base, list := workspace(t, files)
	var seen fs.FS
	g := PrefabGame()
	inner := g.Config
	g.Config = func(fsys fs.FS) (game.Config, error) { seen = fsys; return inner(fsys) }
	var c connector
	e, _, err := Build(g, Page{Stage: StagePrefab, Path: "global/k.prefab.json", AssetBase: base, AssetList: list, Connect: c.connect})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	names := func(dir string) []string {
		es, err := fs.ReadDir(seen, dir)
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range es {
			out = append(out, e.Name())
		}
		return out
	}
	if got := names("global"); !slices.Equal(got, []string{"k.prefab.json"}) {
		t.Fatalf("global = %v", got)
	}
	files["global/new.png"] = &fstest.MapFile{Data: []byte("png")}
	if got := names("global"); len(got) != 1 {
		t.Fatalf("the listing is cached until the host says something changed: %v", got)
	}
	msg, _ := json.Marshal(map[string]any{"type": "assetsChanged", "paths": []string{"global/new.png"}})
	c.b.Receive(msg)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if got := names("global"); !slices.Equal(got, []string{"k.prefab.json", "new.png"}) {
		t.Fatalf("global after assetsChanged = %v", got)
	}
}
