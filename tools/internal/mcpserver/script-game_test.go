package mcpserver

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/newgame"
)

// scriptGame makes a script game the way wpix new does and returns its folder.
func scriptGame(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "game")
	if err := newgame.Run(newgame.Options{Dir: dir, NoGit: true}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestScriptGameDefinitions: the components of a script game are the engine's
// and those its libraries declare, read again after a change.
func TestScriptGameDefinitions(t *testing.T) {
	dir := scriptGame(t)
	s := newServer(t, dir)
	info := mustCall(t, s, "project_info", `{}`)
	if info["scriptGame"] != true || len(info["warnings"].([]any)) != 0 {
		t.Errorf("project_info = %v", info)
	}
	if mustCall(t, s, "describe_component", `{"key":"Transform"}`) == nil {
		t.Error("no Transform")
	}
	mustFail(t, s, "describe_component", `{"key":"Health"}`)

	lib := filepath.Join(dir, "assets/global/lib/combat")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(lib, "combat.gs"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("package combat\n\n// Health is what is left.\n//\n// +game:component\ntype Health struct {\n\tValue int\n}\n")
	mustContain(t, mustJSONText(mustCall(t, s, "describe_component", `{"key":"Health"}`)), "Value")
	mustCall(t, s, "add_component", `{"path":"start/start.world.json","room":"start","id":"player","component":"Health","value":{"Value":3}}`)
	mustContain(t, readAsset(t, dir, "start/start.world.json"), "Health")

	write("package combat\n\ntype Health struct {\n")
	mustContain(t, mustFail(t, s, "list_components", `{}`), "combat.gs")
}

// TestScriptGameNeedsEngine: without a pinned release and a checkout there is
// no editor, and the error says what to set.
func TestScriptGameNeedsEngine(t *testing.T) {
	t.Setenv(release.EnvEngineDir, "")
	s := newServer(t, scriptGame(t))
	for tool, args := range map[string]string{
		"game_start": `{"path":"start/start.world.json"}`, "tool_open": `{"path":"global/sprites/player.png"}`,
	} {
		if msg := mustFail(t, s, tool, args); !strings.Contains(msg, `"engine" key`) || !strings.Contains(msg, release.EnvEngineDir) {
			t.Errorf("%s: %s", tool, msg)
		}
	}
}
