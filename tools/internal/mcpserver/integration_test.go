package mcpserver

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/editor/fxedit"
	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/tools/internal/newgame"
)

// TestIntegration creates a game the way `wpix new` does, in a temp
// dir with a replace onto this checkout, builds it with the editor tag, runs
// it headless through the tools and drives it: place an object, step, play,
// pause, input, inspect, stop, read the logs. Nothing is written into the
// checkout.
func TestIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and runs a game")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "mcpgame")
	var log bytes.Buffer
	if err := newgame.Run(newgame.Options{Go: true, Dir: dir, Replace: root, NoGit: true}, &log, &log); err != nil {
		t.Fatalf("wpix new: %v\n%s", err, log.String())
	}
	s, p, tl, err := build(Options{ProjectOptions: ProjectOptions{Dir: dir, Game: ".", Tags: []string{"editor"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tl.game.shutdown)
	// The project resolves symlinks (/var -> /private/var on macOS).
	want, err := filepath.EvalSymlinks(filepath.Join(dir, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	if p.AssetRoot != want {
		t.Fatalf("asset root %q, want %q", p.AssetRoot, want)
	}

	const world = "start/mcp-integration.world.json"
	mustCall(t, s, "create_document", `{"path":"`+world+`","name":"MCP integration"}`)

	out := mustCall(t, s, "game_start", `{"path":"`+world+`","room":"start","headless":true}`)
	if out["running"] != true || out["stage"] != "world" {
		t.Fatalf("game_start = %v", out)
	}

	placed := mustCall(t, s, "place_object", `{"path":"`+world+`","room":"start","prefab":"global/prefabs/player.prefab.json","x":40,"y":50}`)
	id, _ := placed["id"].(string)
	if id == "" || placed["changed"] != true {
		t.Fatalf("place_object = %v", placed)
	}
	// The game gets the new document asynchronously: wait for the object.
	var live map[string]any
	for range 500 {
		if live = mustCall(t, s, "list_live_objects", `{}`); strings.Contains(mustJSONText(live), `"`+id+`"`) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(mustJSONText(live), `"`+id+`"`) {
		t.Fatalf("the game does not have the placed object %s: %v", id, live)
	}

	mustCall(t, s, "step", `{"count":30}`)
	mustCall(t, s, "play", `{}`)
	if st := mustCall(t, s, "game_status", `{}`); st["playing"] != true || len(st["scenes"].([]any)) == 0 {
		t.Errorf("game_status after play: %v", st)
	}
	mustCall(t, s, "pause", `{}`)
	mustCall(t, s, "send_input", `{"keys":["D"],"ticks":5}`)
	mustCall(t, s, "step", `{"count":5}`)
	ents := mustCall(t, s, "inspect_entities", `{"all":true,"components":["Transform"]}`)
	if !strings.Contains(mustJSONText(ents), `"id":"`+id+`"`) {
		t.Errorf("inspect_entities all lacks the placed object %s: %v", id, ents)
	}
	mustCall(t, s, "stop", `{}`)
	if live := mustCall(t, s, "list_live_objects", `{}`); !strings.Contains(mustJSONText(live), `"`+id+`"`) {
		t.Errorf("stop lost the object %s: %v", id, live)
	}

	// A value the game rejects (a field of the wrong type passes no offline check).
	mustFail(t, s, "set_field", `{"path":"`+world+`","room":"start","id":"`+id+`","component":"Transform","field":["Pos","X"],"value":"left"}`)

	logs := mustCall(t, s, "read_logs", `{}`)
	if logs["lines"] == nil {
		t.Errorf("read_logs = %v", logs)
	}
	checkHeadlessShot(t, s, "screenshot")
	if st := mustCall(t, s, "game_stop", `{}`); st["stopped"] != true {
		t.Errorf("game_stop = %v", st)
	}
}

// checkHeadlessShot takes a small picture of what runs headless: it comes where
// the machine has a display, and is refused with the reason elsewhere.
func checkHeadlessShot(t *testing.T, s *mcp.Server, tool string) {
	t.Helper()
	res, _ := callRaw(t, s, tool, `{"max_size":100}`)
	if shotenv.CheckDisplay() != nil {
		if res == nil || !res.IsError || !strings.Contains(res.Content[0].Text, "xvfb-run") {
			t.Errorf("%s without a display = %+v", tool, res)
		}
		return
	}
	if res == nil || res.IsError || len(res.Content) != 2 {
		t.Fatalf("%s = %+v", tool, res)
	}
	data, err := base64.StdEncoding.DecodeString(res.Content[1].Data)
	if err != nil {
		t.Fatal(err)
	}
	if size, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || max(size.Width, size.Height) != 100 {
		t.Errorf("%s: %dx%d, %v", tool, size.Width, size.Height, err)
	}
}

// TestScriptGameIntegration drives a script game as wpix new makes it: no Go
// module, the editors are those of this checkout.
func TestScriptGameIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs two programs")
	}
	t.Setenv(release.EnvEngineDir, "../../..")
	dir := scriptGame(t)
	s, _, tl, err := build(Options{ProjectOptions: ProjectOptions{Dir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tl.game.shutdown)
	t.Cleanup(tl.tool.shutdown)

	const world = "start/start.world.json"
	if out := mustCall(t, s, "game_start", `{"path":"`+world+`","room":"start","headless":true}`); out["objects"] != float64(1) {
		t.Fatalf("game_start = %v", out)
	}
	checkHeadlessShot(t, s, "screenshot")
	mustCall(t, s, "set_field", `{"path":"`+world+`","room":"start","id":"player","component":"Transform","field":["Pos","X"],"value":60}`)
	mustContain(t, readAsset(t, dir, world), `"X": 60`)
	mustCall(t, s, "play", `{}`)
	mustCall(t, s, "pause", `{}`)
	ents := mustCall(t, s, "inspect_entities", `{"ids":["player"],"components":["Transform"]}`)
	mustContain(t, mustJSONText(ents), `"X":60`)
	mustCall(t, s, "stop", `{}`)

	// A game.gs with an error keeps the old game.
	game := filepath.Join(dir, "game.gs")
	good, err := os.ReadFile(game)
	if err != nil {
		t.Fatal(err)
	}
	pid := mustCall(t, s, "game_status", `{}`)["pid"]
	if err := os.WriteFile(game, []byte("package main\n\nfunc main() { nothing() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustContain(t, mustFail(t, s, "game_rebuild", `{}`), "nothing")
	if st := mustCall(t, s, "game_status", `{}`); st["running"] != true || st["pid"] != pid {
		t.Errorf("status after a failed rebuild = %v, want the game %v", st, pid)
	}
	if err := os.WriteFile(game, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if st := mustCall(t, s, "game_rebuild", `{}`); st["pid"] == pid || st["path"] != world+"#start" {
		t.Errorf("game_rebuild = %v", st)
	}
	mustCall(t, s, "game_stop", `{}`)

	if out := mustCall(t, s, "tool_open", `{"path":"global/sprites/player.png","headless":true}`); out["tool"] != "view" {
		t.Errorf("tool_open = %v", out)
	}
	checkHeadlessShot(t, s, "tool_screenshot")
	mustCall(t, s, "tool_close", `{}`)
}

// stateControl finds the control id in the groups of a tool_open or
// tool_state answer.
func stateControl(out map[string]any, id string) map[string]any {
	groups, _ := out["groups"].([]any)
	for _, g := range groups {
		controls, _ := g.(map[string]any)["controls"].([]any)
		for _, c := range controls {
			if c := c.(map[string]any); c["id"] == id {
				return c
			}
		}
	}
	return nil
}

// TestToolIntegration creates a game the way `wpix new` does, builds the
// engine's real wpix-editor from its module, opens a particle effect in the
// fx editor without a window and drives it through the tools: select an
// emitter, rename it and see the file change, run a command, close.
func TestToolIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and runs a game and the editor")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "mcpgame")
	var log bytes.Buffer
	if err := newgame.Run(newgame.Options{Go: true, Dir: dir, Replace: root, NoGit: true}, &log, &log); err != nil {
		t.Fatalf("wpix new: %v\n%s", err, log.String())
	}
	s, _, tl, err := build(Options{ProjectOptions: ProjectOptions{Dir: dir, Game: ".", Tags: []string{"editor"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tl.tool.shutdown)

	// A new effect and the sprite it names, as the editor writes them.
	const key = "fx/mcp-integration.fx.json"
	text, files := fxedit.NewEffect(key)
	for _, f := range files {
		abs := filepath.Join(dir, "assets", filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustCall(t, s, "write_asset_document", `{"path":"`+key+`","text":`+strconv.Quote(string(text))+`}`)

	out := mustCall(t, s, "tool_open", `{"path":"`+key+`","headless":true}`)
	if out["running"] != true || out["tool"] != "fx" {
		t.Fatalf("tool_open = %v", out)
	}
	mustContain(t, mustJSONText(out["capabilities"]), "fx.emitters")
	list := stateControl(out, "emitter.list")
	if list == nil {
		t.Fatalf("the fx tool reports no emitter.list: %v", out)
	}
	items, _ := list["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("the new effect has no emitter: %v", list)
	}
	first := items[0].(map[string]any)["id"].(string)

	mustCall(t, s, "tool_set", `{"id":"emitter.list","value":"`+first+`"}`)
	set := mustCall(t, s, "tool_set", `{"id":"emitter.name","value":"renamed by the agent"}`)
	if set["value"] != "renamed by the agent" {
		t.Fatalf("tool_set emitter.name = %v", set)
	}
	// The tool's edit is written to the file.
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(readAsset(t, dir, key), "renamed by the agent") {
		if time.Now().After(deadline) {
			t.Fatalf("the rename did not reach the file:\n%s", readAsset(t, dir, key))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if r := mustCall(t, s, "tool_invoke", `{"command":"fx.restart"}`); r["status"] != "succeeded" {
		t.Errorf("tool_invoke fx.restart = %v", r)
	}
	mustContain(t, mustFail(t, s, "tool_invoke", `{"command":"no.such.command"}`), "unknown-command")
	checkHeadlessShot(t, s, "tool_screenshot")

	// The real editor prints nothing; the server notes what it started.
	mustContain(t, mustJSONText(mustCall(t, s, "read_logs", `{}`)), "build/wpix-mcp/wpix-editor")
	if st := mustCall(t, s, "tool_close", `{}`); st["stopped"] != true {
		t.Errorf("tool_close = %v", st)
	}
}
