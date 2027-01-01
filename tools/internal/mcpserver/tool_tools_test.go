package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestToolTools drives the stand-in tool through the MCP tools.
func TestToolTools(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, s, tl := fakeToolServer(t)
	tl.tool.pollEvery = 50 * time.Millisecond

	// Nothing is open yet.
	if info := mustCall(t, s, "project_info", `{}`); info["toolRunning"] != false {
		t.Errorf("project_info toolRunning before open = %v", info["toolRunning"])
	}
	if st := mustCall(t, s, "tool_state", `{}`); st["running"] != false {
		t.Fatalf("tool_state before open = %v", st)
	}
	for _, c := range [][2]string{
		{"tool_set", `{"id":"speed","value":3}`}, {"tool_invoke", `{"command":"fx.restart"}`}, {"tool_screenshot", `{}`},
	} {
		mustContain(t, mustFail(t, s, c[0], c[1]), "tool_open")
	}
	mustContain(t, mustFail(t, s, "tool_open", `{"path":"fx/none.fx.json"}`), "write_asset_document")
	if closed := mustCall(t, s, "tool_close", `{}`); closed["stopped"] != false {
		t.Errorf("tool_close without a tool = %v", closed)
	}

	// Open it headless.
	out := mustCall(t, s, "tool_open", `{"path":"`+fxKey+`","headless":true}`)
	if out["running"] != true || out["tool"] != "fx" || out["path"] != fxKey || out["headless"] != true {
		t.Fatalf("tool_open = %v", out)
	}
	mustContain(t, mustJSONText(out["capabilities"]), "fx.restart")
	mustContain(t, mustJSONText(out["groups"]), `"speed"`)
	mustFail(t, s, "tool_open", `{}`) // path is required
	if info := mustCall(t, s, "project_info", `{}`); info["toolRunning"] != true {
		t.Errorf("project_info toolRunning with a tool open = %v", info["toolRunning"])
	}
	mustContain(t, mustJSONText(mustCall(t, s, "read_logs", `{}`)), "tool-stdout")

	// Previews are left out unless asked for.
	st := mustCall(t, s, "tool_state", `{}`)
	if text := mustJSONText(st); strings.Contains(text, "data:image") {
		t.Errorf("tool_state kept a preview: %s", text)
	}
	mustContain(t, mustJSONText(mustCall(t, s, "tool_state", `{"previews":true}`)), "data:image/png")

	// A group narrows the answer; an unknown one names the groups.
	one := mustCall(t, s, "tool_state", `{"group":"view"}`)
	if groups := one["groups"].([]any); len(groups) != 1 || groups[0].(map[string]any)["id"] != "view" {
		t.Errorf("tool_state group = %v", one["groups"])
	}
	mustContain(t, mustFail(t, s, "tool_state", `{"group":"nope"}`), "main, view")

	// Set: accepted, refused, unknown, incomplete.
	if set := mustCall(t, s, "tool_set", `{"id":"speed","value":3}`); set["value"] != float64(3) {
		t.Errorf("tool_set = %v", set)
	}
	mustContain(t, mustFail(t, s, "tool_set", `{"id":"speed","value":99}`), "outside 0 to 10")
	mustContain(t, mustFail(t, s, "tool_set", `{"id":"nope","value":1}`), "unknown control")
	mustFail(t, s, "tool_set", `{"id":"speed"}`)
	// An error the tool reports for something else during a set is no rejection.
	mustCall(t, s, "tool_set", `{"id":"noise","value":1}`)
	if set := mustCall(t, s, "tool_set", `{"id":"speed","value":4}`); set["value"] != float64(4) {
		t.Errorf("a refused set left the tool unusable: %v", set)
	}

	// Invoke: a result, a failed result with its code, an edit that reaches the file.
	if r := mustCall(t, s, "tool_invoke", `{"command":"fx.restart"}`); r["status"] != "succeeded" {
		t.Errorf("tool_invoke = %v", r)
	}
	msg := mustFail(t, s, "tool_invoke", `{"command":"fail"}`)
	mustContain(t, msg, "unknown command fail")
	mustContain(t, msg, "code unknown-command")
	mustCall(t, s, "tool_invoke", `{"command":"edit","arguments":{"text":"{\"emitters\":[7]}"}}`)
	deadline := time.Now().Add(5 * time.Second)
	for readAsset(t, dir, fxKey) != `{"emitters":[7]}` {
		if time.Now().After(deadline) {
			t.Fatalf("the tool's edit did not reach the file: %s", readAsset(t, dir, fxKey))
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Notes: what the tool asked is reported once.
	mustCall(t, s, "tool_invoke", `{"command":"open"}`)
	deadline = time.Now().Add(5 * time.Second)
	var notes string
	for !strings.Contains(notes, "other.fx.json") {
		if time.Now().After(deadline) {
			t.Fatal("tool_state never reported the open request")
		}
		notes = mustJSONText(mustCall(t, s, "tool_state", `{}`)["notes"])
		time.Sleep(10 * time.Millisecond)
	}
	if again := mustCall(t, s, "tool_state", `{}`); again["notes"] != nil {
		t.Errorf("notes were reported twice: %v", again["notes"])
	}

	// A tool that draws nothing says so itself.
	mustContain(t, mustFail(t, s, "tool_screenshot", `{}`), "draws nothing")

	// Else the picture comes as image content.
	mustCall(t, s, "tool_open", `{"path":"`+fxKey+`"}`)
	res, _ := callRaw(t, s, "tool_screenshot", `{"scale":2}`)
	if res == nil || res.IsError || len(res.Content) != 2 || res.Content[1].Type != "image" || res.Content[1].MimeType != "image/png" {
		t.Fatalf("tool_screenshot = %+v", res)
	}

	// Close.
	if closed := mustCall(t, s, "tool_close", `{}`); closed["stopped"] != true {
		t.Errorf("tool_close = %v", closed)
	}
	st = mustCall(t, s, "tool_state", `{}`)
	if st["running"] != false || st["last_exit"] == nil {
		t.Errorf("tool_state after close = %v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "wpix-mcp", "wpix-editor")); err != nil {
		t.Errorf("the binary is not under build/wpix-mcp/: %v", err)
	}
}
