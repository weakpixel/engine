package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/weakpixel/engine/tools/internal/mcp"
)

// The tool_* tools drive the engine's wpix-editor (the fx and animation
// editors and the previewers) over the tool protocol. They know no tool:
// a tool describes its controls and capabilities, and these tools read,
// set and invoke them (doc/guide/tools.md#tools).

type toolOpenArgs struct {
	Path     string `json:"path"`
	Headless bool   `json:"headless"`
}

// toolOpen builds wpix-editor and opens the file in the tool of its kind.
func (t *tools) toolOpen(ctx context.Context, a toolOpenArgs) (any, error) {
	if a.Path == "" {
		return nil, errors.New("path is required: the asset key of the file to open")
	}
	s, err := t.tool.open(ctx, a.Path, a.Headless)
	if err != nil {
		return nil, err
	}
	out := toolView(s, "", false)
	out["build_ms"] = s.buildDur.Milliseconds()
	if w := t.game.buildIgnored(); w != "" {
		out["warning"] = w
	}
	return out, nil
}

type toolStateArgs struct {
	Group    string `json:"group"`
	Previews bool   `json:"previews"`
}

// toolState reports the open tool: its capabilities and its last state.
func (t *tools) toolState(_ context.Context, a toolStateArgs) (any, error) {
	s := t.tool.current()
	if s == nil {
		out := map[string]any{"running": false}
		if last := t.tool.lastExit(); last != nil {
			out["last_exit"] = last
		}
		return out, nil
	}
	if a.Group != "" {
		if _, err := groupIDs(s, a.Group); err != nil {
			return nil, err
		}
	}
	return toolView(s, a.Group, a.Previews), nil
}

// toolView is what tool_open and tool_state answer: the tool's description,
// its title, status, problems and groups (one group when group is set; the
// preview pictures of collection items and options only when previews), and
// the notes since the last answer.
func toolView(s *toolSession, group string, previews bool) map[string]any {
	info, state, notes := s.cl.snapshot()
	out := map[string]any{
		"running": true, "pid": s.pid, "tool": info.Tool, "path": s.path, "headless": s.headless,
		"capabilities": info.Capabilities,
	}
	var st map[string]any
	json.Unmarshal(state, &st)
	for _, k := range []string{"title", "status", "problems"} {
		if v, ok := st[k]; ok {
			out[k] = v
		}
	}
	groups, _ := st["groups"].([]any)
	if groups == nil {
		groups = []any{}
	}
	if group != "" {
		groups = slices.DeleteFunc(groups, func(g any) bool { return g.(map[string]any)["id"] != group })
	}
	if !previews {
		stripPreviews(groups)
	}
	out["groups"] = groups
	if len(notes) > 0 {
		out["notes"] = notes
	}
	return out
}

// groupIDs returns the ids of the groups of the tool's state, or an error
// naming them when group is not one.
func groupIDs(s *toolSession, group string) ([]string, error) {
	_, state, _ := s.cl.peek()
	var st struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	json.Unmarshal(state, &st)
	var ids []string
	for _, g := range st.Groups {
		ids = append(ids, g.ID)
	}
	if !slices.Contains(ids, group) {
		return nil, fmt.Errorf("the tool has no group %q (groups: %s)", group, strings.Join(ids, ", "))
	}
	return ids, nil
}

// stripPreviews removes every "preview" (a data URI of a collection item or
// an asset option): large, and of no use to an agent that cannot see it.
func stripPreviews(v any) {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			stripPreviews(e)
		}
	case map[string]any:
		delete(v, "preview")
		for _, e := range v {
			stripPreviews(e)
		}
	}
}

type toolSetArgs struct {
	ID    string          `json:"id"`
	Value json.RawMessage `json:"value"`
}

// toolSet sets a control and returns the value the tool accepted.
func (t *tools) toolSet(ctx context.Context, a toolSetArgs) (any, error) {
	s, err := t.tool.need()
	if err != nil {
		return nil, err
	}
	if a.ID == "" || len(a.Value) == 0 {
		return nil, errors.New("id and value are required: tool_state lists the controls")
	}
	state, err := s.cl.set(ctx, a.ID, a.Value)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": a.ID, "value": controlValue(state, a.ID)}, nil
}

// controlValue returns the value of the control id in a state, nil when it
// is not there (a hidden or removed control).
func controlValue(state json.RawMessage, id string) json.RawMessage {
	var st struct {
		Groups []struct {
			Controls []struct {
				ID    string          `json:"id"`
				Value json.RawMessage `json:"value"`
			} `json:"controls"`
		} `json:"groups"`
	}
	json.Unmarshal(state, &st)
	for _, g := range st.Groups {
		for _, c := range g.Controls {
			if c.ID == id {
				return c.Value
			}
		}
	}
	return nil
}

type toolInvokeArgs struct {
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments"`
}

// toolInvoke runs an action or item command. A failed result is a tool
// error that keeps the tool's code, so an agent can tell "this tool has no
// such command" from a refused one.
func (t *tools) toolInvoke(ctx context.Context, a toolInvokeArgs) (any, error) {
	s, err := t.tool.need()
	if err != nil {
		return nil, err
	}
	if a.Command == "" {
		return nil, errors.New("command is required: the id of an action control, or <collection id>.<item command> with {item} arguments")
	}
	res, err := s.cl.invoke(ctx, a.Command, a.Arguments)
	if err != nil {
		return nil, err
	}
	if res.Status != "succeeded" {
		msg := res.Error
		if msg == "" {
			msg = "the command failed"
		}
		if res.Code != "" {
			msg += " (code " + res.Code + ")"
		}
		return nil, errors.New(msg)
	}
	out := map[string]any{"command": a.Command, "status": res.Status}
	if len(res.Value) > 0 {
		out["value"] = res.Value
	}
	return out, nil
}

type toolShotArgs struct {
	Target    string `json:"target"`
	Scale     int    `json:"scale"`
	KeepAlpha bool   `json:"keep_alpha"`
}

// toolScreenshot returns a PNG of the open tool's content.
func (t *tools) toolScreenshot(ctx context.Context, raw json.RawMessage) (*mcp.Result, error) {
	var a toolShotArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	s, err := t.tool.need()
	if err != nil {
		return nil, err
	}
	if s.headless {
		return nil, errors.New("this tool runs without a window and draws nothing, so it cannot take a screenshot: tool_close, then tool_open without headless")
	}
	ans, err := s.cl.screenshot(ctx, a.Target, a.Scale, a.KeepAlpha)
	if err != nil {
		return nil, err
	}
	info, _ := json.Marshal(map[string]any{"width": ans.Width, "height": ans.Height, "tick": ans.Tick})
	res := mcp.TextResult(string(info))
	img := mcp.ImageResult(ans.PNG, "image/png")
	res.Content = append(res.Content, img.Content...)
	res.StructuredContent = map[string]any{"width": ans.Width, "height": ans.Height, "tick": ans.Tick}
	return res, nil
}

// toolClose ends the open tool.
func (t *tools) toolClose(_ context.Context, _ struct{}) (any, error) {
	exit, ok := t.tool.stop()
	if !ok {
		return map[string]any{"stopped": false, "note": "no tool was open"}, nil
	}
	return map[string]any{"stopped": true, "exit": exit}, nil
}

// toolTools are the tool_* tools.
func (t *tools) toolTools() []*mcp.Tool {
	none := mcp.Object(nil)
	return []*mcp.Tool{
		tool("tool_open", "Open a file in its wpix-editor tool",
			"Builds the engine's wpix-editor from the project's Go module (output in build/wpix-mcp/) and opens the existing file at path in the tool of its kind: "+
				"a particle effect (*.fx.json) in the fx editor, an animation definition (*.anim.json) in the animation editor, any other asset kind in its previewer. "+
				"By default the tool has a window, so the developer watches; edits you make to the file show in it, and edits made in the tool are written to the file. "+
				"headless: true runs without a window (CI, no display): nothing is drawn and tool_screenshot is refused. Only one tool is open at a time: this closes the previous one. "+
				"A game may run at the same time. Answers like tool_state: the tool's capabilities and its controls.",
			mcp.Object(map[string]*mcp.Schema{
				"path":     mcp.String("asset key of an existing file, such as fx/spark.fx.json"),
				"headless": mcp.Boolean("run without a window (default false)"),
			}, "path"),
			control, t.toolOpen),
		tool("tool_close", "Close the open tool",
			"Ends the open wpix-editor tool: it is asked to quit, and killed after 3 seconds. Files are not changed.",
			none, control, t.toolClose),
		tool("tool_state", "Show the open tool's controls",
			"Says whether a tool is open and, if so, its capabilities and what it reports now: title, status, problems and its groups of controls "+
				"(id, label, kind, value, limits, flags; a collection has items). Controls are semantic: a number, boolean, enum, text, range, color, asset, readout, "+
				"action or collection; action controls are run with tool_invoke, the rest read with tool_state and changed with tool_set. "+
				"group narrows it to one group; previews: true keeps the picture data of items and asset options. "+
				"notes are what the tool said since the last call: errors, and requests to open another file or to create a file. Changes nothing but the notes.",
			mcp.Object(map[string]*mcp.Schema{
				"group":    mcp.String("only the group with this id, such as view or playback"),
				"previews": mcp.Boolean("keep the preview pictures (data URIs) of collection items and asset options"),
			}),
			readOnly, t.toolState),
		tool("tool_set", "Set a control of the open tool",
			"Sets the control id to value and returns the value the tool accepted (it may round or clamp). The value has the control's kind: a number, true or false, "+
				"an enum's option id, text, [lo, hi] for a range, \"#rrggbbaa\" for a color, an asset key, or for a collection an item id to select it "+
				"(\"\" for none) or {\"item\": id, \"field\": field id, \"value\": v} to change an item's field. A refused value (out of bounds, a read-only or disabled control) is an error.",
			mcp.Object(map[string]*mcp.Schema{
				"id":    mcp.String("the control's id, from tool_state"),
				"value": mcp.Any("the new value"),
			}, "id", "value"),
			control, t.toolSet),
		tool("tool_invoke", "Run an action of the open tool",
			"Runs an action control by its id (playback.play, fx.restart, emitter.add, view.fit) or a collection's item command as <collection id>.<command> "+
				"with arguments {\"item\": id} (emitter.list.duplicate, emitter.list.delete) or {\"item\": id, \"to\": index} for move. "+
				"The command has run when this returns; read the changed state with tool_state. A command the tool does not have fails with code unknown-command. "+
				"For a picture at a known moment do not rely on playing in real time: pause with playback.play, then set playback.scrub or invoke playback.step, then tool_screenshot.",
			mcp.Object(map[string]*mcp.Schema{
				"command":   mcp.String("an action control's id, or <collection id>.<item command>"),
				"arguments": mcp.Any("arguments of an item command; none for an action"),
			}, "command"),
			control, t.toolInvoke),
		{
			Name: "tool_screenshot", Title: "Take a screenshot of the open tool",
			Description: "Returns a PNG of what the open tool shows: its content only, never the grid, overlays or panels, as image content with its size and tick. " +
				"target game (default) is the content at its logical size, scale 1 to 8 multiplies it; target window is the whole window. Needs a tool with a window (not headless). " +
				"Pause and scrub or step first for a repeatable picture (see tool_invoke). Nothing is written to disk.",
			Input: mcp.Object(map[string]*mcp.Schema{
				"target":     mcp.Enum("game (default) or window", "game", "window"),
				"scale":      mcp.Integer("whole-number scale of a game capture, 1 to 8 (default 1)", 1, 8),
				"keep_alpha": mcp.Boolean("keep transparency instead of the opaque picture"),
			}),
			Annotations: readOnly,
			Handler:     t.toolScreenshot,
		},
	}
}
