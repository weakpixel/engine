package toolshell

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/editor/hostlink"
)

func TestProtocolReady(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr, Document: NewHostDocument(tr)})
	f.tick(time.Millisecond)
	if len(tr.msgs) != 1 {
		t.Fatalf("messages = %v, want only ready", tr.msgs)
	}
	m := tr.msgs[0]
	if m["type"] != "ready" || m["version"] != float64(hostlink.Version) || m["tool"] != "counter" || m["path"] != "doc.json" || m["document"] != true {
		t.Errorf("ready = %v", m)
	}
	if p, _ := m["state"].(map[string]any); p["title"] != "Counter" {
		t.Errorf("ready state = %v", m["state"])
	}
	caps, _ := m["capabilities"].([]any)
	want := []any{"screenshot.capture", "view.background", "view.fit", "view.gizmo-scale", "view.grid", "view.zoom-one"}
	if !slices.Equal(caps, want) {
		t.Errorf("capabilities = %v, want %v", caps, want)
	}
}

func TestProtocolSetAnswersAtOnce(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr, Document: NewHostDocument(tr)})
	f.tick(time.Millisecond)
	tr.types()
	f.send(`{"type":"set","id":"n","value":5}`)
	f.tick(time.Millisecond) // well inside the throttle window
	got := tr.types()
	if !slices.Equal(got, []string{"edit", "state"}) {
		t.Fatalf("messages = %v, want edit then state", got)
	}
	// A set that changes nothing is still answered, so an input shows the
	// value the tool accepted.
	f.send(`{"type":"set","id":"n","value":5}`)
	f.tick(time.Millisecond)
	if got := tr.types(); !slices.Contains(got, "state") {
		t.Errorf("messages after an unchanged set = %v, want a state", got)
	}
	// A set the shell rejects reports an error and the unchanged state.
	f.send(`{"type":"set","id":"go","value":1}`)
	f.tick(time.Millisecond)
	if got := tr.types(); !slices.Equal(got, []string{"error", "state"}) {
		t.Errorf("messages after a failed set = %v, want error then state", got)
	}
}

func TestProtocolReadoutIsThrottled(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond)
	tr.types()
	f.tool.readout = "1, 1"
	f.tick(10 * time.Millisecond)
	if got := tr.types(); len(got) != 0 {
		t.Errorf("a readout change 10 ms after ready sent %v", got)
	}
	f.tool.readout = "2, 2"
	f.tick(100 * time.Millisecond)
	if got := tr.types(); !slices.Equal(got, []string{"state"}) {
		t.Errorf("a readout change after the throttle sent %v, want one state", got)
	}
	// A structural change (a value) is not throttled.
	f.tool.n = 9
	f.tick(time.Millisecond)
	if got := tr.types(); !slices.Equal(got, []string{"state"}) {
		t.Errorf("a value change sent %v, want one state at once", got)
	}
	f.tick(time.Millisecond)
	if got := tr.types(); len(got) != 0 {
		t.Errorf("an unchanged state sent %v", got)
	}
}

func TestProtocolDocument(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr, Document: NewHostDocument(tr)})
	f.tick(time.Millisecond)
	f.send(`{"type":"document","text":"{\"n\":3}"}`)
	f.tick(time.Millisecond)
	if !slices.Equal(f.tool.loads, []string{`{"n":3}`}) || f.tool.n != 3 {
		t.Fatalf("loads = %q, n = %v; want the host's text loaded", f.tool.loads, f.tool.n)
	}
	// The tool edits: edit goes out, and the host's echo is not loaded again.
	f.tool.shell.Edit([]byte(`{"n":4}`))
	f.send(`{"type":"document","text":"{\"n\":4}"}`)
	f.tick(time.Millisecond)
	if len(f.tool.loads) != 1 {
		t.Errorf("the echo of the tool's own edit was loaded: %q", f.tool.loads)
	}
	var edit map[string]any
	for _, m := range tr.msgs {
		if m["type"] == "edit" {
			edit = m
		}
	}
	if edit == nil || edit["text"] != `{"n":4}` {
		t.Errorf("edit message = %v", edit)
	}
	// An undo in the host sends an older text: that one loads.
	f.send(`{"type":"document","text":"{\"n\":3}"}`)
	f.tick(time.Millisecond)
	if len(f.tool.loads) != 2 || f.tool.n != 3 {
		t.Errorf("loads = %q, n = %v; want the undone text loaded", f.tool.loads, f.tool.n)
	}
}

func TestProtocolErrors(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond)
	tr.types()
	f.send(`not json`)
	f.tick(time.Millisecond)
	if got := tr.types(); !slices.Equal(got, []string{"error", "state"}) {
		t.Errorf("messages = %v, want the error and the state with the status", got)
	}
}

// A newer host's message type and fields are ignored.
func TestProtocolIgnoresUnknown(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond)
	tr.types()
	f.send(`{"type":"nope","x":1}`)
	f.send(`{"type":"set","id":"n","value":2,"since":"later"}`)
	f.tick(time.Millisecond)
	if got := tr.types(); slices.Contains(got, "error") {
		t.Errorf("messages = %v, want no error", got)
	}
	if f.tool.n != 2 {
		t.Errorf("n = %v, want the set with an unknown field applied", f.tool.n)
	}
}

// closingTool can switch files: a [Closer].
type closingTool struct{ counterTool }

func (*closingTool) Close(*Shell) {}

// document.open is advertised only for a tool that can switch files and
// has no document.
func TestCapabilityDocumentOpen(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"closer", Config{Tool: &closingTool{}}, true},
		{"closer with a document", Config{Tool: &closingTool{}, Document: NewHostDocument(&fakeTransport{})}, false},
		{"no closer", Config{Tool: &counterTool{}}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := slices.Contains(New(tc.cfg).Capabilities(), CapDocumentOpen); got != tc.want {
				t.Errorf("document.open advertised %v, want %v", got, tc.want)
			}
		})
	}
}

// A document tool cannot switch files; the open message is an error and
// nothing is sent again.
func TestProtocolOpenRejectedForDocumentTool(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr, Document: NewHostDocument(tr)})
	f.tick(time.Millisecond)
	tr.types()
	f.send(`{"type":"open","path":"other.json"}`)
	f.tick(time.Millisecond)
	if len(tr.msgs) == 0 || tr.msgs[0]["type"] != "error" || tr.msgs[0]["message"] != "toolshell: open: counter cannot switch files" {
		t.Errorf("messages = %v, want the error", tr.msgs)
	}
	if f.s.Key() != "doc.json" {
		t.Errorf("key = %q, want doc.json kept", f.s.Key())
	}
}

// results returns the result messages sent since the last call and forgets
// every message.
func (t *fakeTransport) results() []map[string]any {
	var out []map[string]any
	for _, m := range t.msgs {
		if m["type"] == "result" {
			out = append(out, m)
		}
	}
	t.msgs = nil
	return out
}

func TestProtocolInvoke(t *testing.T) {
	tests := []struct {
		name   string
		msg    string
		status string
		code   string
		errSub string
		calls  string
	}{
		{"action", `{"type":"invoke","id":"r1","command":"go","arguments":null}`, "succeeded", "", "", "go()"},
		{"tool failure", `{"type":"invoke","id":"r1","command":"bad"}`, "failed", "", "counter: bad", "bad()"},
		{"unknown command", `{"type":"invoke","id":"r1","command":"playback.loop"}`, "failed", "unknown-command", "toolshell: unknown command playback.loop", ""},
		{"disabled action", `{"type":"invoke","id":"r1","command":"off"}`, "failed", "", "toolshell: off is disabled", ""},
		{"not an action", `{"type":"invoke","id":"r1","command":"n"}`, "failed", "", "toolshell: n is a number, not an action", ""},
		{"view action", `{"type":"invoke","id":"r1","command":"view.fit"}`, "succeeded", "", "", ""},
		{"item command", `{"type":"invoke","id":"r1","command":"items.delete","arguments":{"item":"y"}}`, "succeeded", "", "", "items.delete()"},
		{"item command of no item", `{"type":"invoke","id":"r1","command":"items.delete","arguments":{"item":"z"}}`, "failed", "", `no item "z"`, ""},
		{"move outside the items", `{"type":"invoke","id":"r1","command":"items.move","arguments":{"item":"x","to":2}}`, "failed", "", "position 2 is outside the 2 items", ""},
		{"item command not offered", `{"type":"invoke","id":"r1","command":"items.rename","arguments":{"item":"x"}}`, "failed", "unknown-command", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &fakeTransport{}
			f := newFixture(t, Config{Transport: tr})
			f.tick(time.Millisecond)
			tr.types()
			f.send(tt.msg)
			f.tick(time.Millisecond)
			got := tr.results()
			if len(got) != 1 {
				t.Fatalf("results = %v, want one", got)
			}
			r := got[0]
			if r["id"] != "r1" || r["status"] != tt.status {
				t.Errorf("result = %v, want status %s", r, tt.status)
			}
			if code, _ := r["code"].(string); code != tt.code {
				t.Errorf("code = %q, want %q", code, tt.code)
			}
			if e, _ := r["error"].(string); !strings.Contains(e, tt.errSub) || (tt.errSub == "" && tt.status == "succeeded" && e != "") {
				t.Errorf("error = %q, want %q", e, tt.errSub)
			}
			if got := strings.Join(f.tool.sets, ","); got != tt.calls {
				t.Errorf("tool calls = %q, want %q", got, tt.calls)
			}
		})
	}
}

func TestProtocolSetValidates(t *testing.T) {
	tests := []struct {
		name  string
		msg   string
		err   string
		calls string
	}{
		{"unknown control", `{"type":"set","id":"nope","value":1}`, "toolshell: nope: unknown control", ""},
		{"readout", `{"type":"set","id":"pos","value":"x"}`, "toolshell: pos: read-only", ""},
		{"below the minimum", `{"type":"set","id":"view.cell","value":-3}`, "toolshell: view.cell: -3 is below the minimum 1", ""},
		{"select an item", `{"type":"set","id":"items","value":"y"}`, "", `items="y"`},
		{"select no item", `{"type":"set","id":"items","value":""}`, "", `items=""`},
		{"select a missing item", `{"type":"set","id":"items","value":"z"}`, `toolshell: items: no item "z"`, ""},
		{"item value", `{"type":"set","id":"items","value":{"item":"x","field":"on","value":true}}`, "", `items={"item":"x","field":"on","value":true}`},
		{"item value of no field", `{"type":"set","id":"items","value":{"item":"x","field":"off","value":true}}`, `no item field "off"`, ""},
		{"item value of the wrong kind", `{"type":"set","id":"items","value":{"item":"x","field":"on","value":3}}`, "is not a boolean", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &fakeTransport{}
			f := newFixture(t, Config{Transport: tr})
			f.tick(time.Millisecond)
			tr.types()
			f.send(tt.msg)
			f.tick(time.Millisecond)
			var errs []string
			for _, m := range tr.msgs {
				if m["type"] == "error" {
					errs = append(errs, m["message"].(string))
				}
			}
			if tt.err == "" && len(errs) > 0 || tt.err != "" && (len(errs) != 1 || !strings.Contains(errs[0], tt.err)) {
				t.Errorf("errors = %q, want %q", errs, tt.err)
			}
			if got := strings.Join(f.tool.sets, ","); got != tt.calls {
				t.Errorf("tool calls = %q, want %q", got, tt.calls)
			}
		})
	}
}

// Initial values are applied before ready, in key order through set
// validation; a bad one is reported and skipped.
func TestProtocolInitialValues(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr, Initial: map[string]json.RawMessage{
		"view.grid":       json.RawMessage(`false`),
		"view.cell":       json.RawMessage(`32`),
		"view.background": json.RawMessage(`"light"`),
		"view.wireframe":  json.RawMessage(`true`),
		"view.fit":        json.RawMessage(`null`),
		"n":               json.RawMessage(`5`),
	}})
	f.tick(time.Millisecond)
	var errs []string
	var ready map[string]any
	for _, m := range tr.msgs {
		switch m["type"] {
		case "error":
			errs = append(errs, m["message"].(string))
		case "ready":
			ready = m
		}
	}
	want := []string{
		"toolshell: initial value view.fit: an action is invoked, not set",
		"toolshell: initial value view.wireframe: unknown control",
	}
	if !slices.Equal(errs, want) {
		t.Errorf("errors = %q, want %q", errs, want)
	}
	if ready == nil {
		t.Fatal("no ready")
	}
	if g := f.s.Grid(); g.On || g.Cell != 32 || f.s.bg != 3 || f.tool.n != 5 {
		t.Errorf("grid %+v, background %d, n %v; want the initial values", g, f.s.bg, f.tool.n)
	}
	data, _ := json.Marshal(ready["state"])
	if !strings.Contains(string(data), `"unit":"px","value":32`) || strings.Contains(string(data), "initial value") {
		t.Errorf("ready state does not carry the initial cell, or shows a skipped value in its status: %s", data)
	}
}

// goneTransport is a transport whose host can leave.
type goneTransport struct {
	fakeTransport
	gone bool
}

func (t *goneTransport) Gone() bool { return t.gone }

func TestShellQuitsWhenHostGone(t *testing.T) {
	tr := &goneTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond) // fails the test if the engine quit
	tr.gone = true
	if err := f.e.Update(); !errors.Is(err, ebiten.Termination) {
		t.Errorf("Update = %v, want ebiten.Termination once the host is gone", err)
	}
}

func TestSetWithRequestAnswersResult(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond)
	tr.types()

	// An accepted value: a result that succeeded, then the state.
	f.send(`{"type":"set","id":"view.cell","value":8,"request":"s1"}`)
	f.tick(time.Millisecond)
	var got []string
	for _, m := range tr.msgs {
		got = append(got, m["type"].(string))
		if m["type"] == "result" && (m["id"] != "s1" || m["status"] != "succeeded") {
			t.Errorf("result of an accepted set = %v", m)
		}
	}
	if strings.Join(got, ",") != "result,state" {
		t.Errorf("messages %v, want result then state", got)
	}
	tr.msgs = nil

	// A rejected value: the error as before, a failed result with it, the state.
	f.send(`{"type":"set","id":"view.cell","value":-3,"request":"s2"}`)
	f.tick(time.Millisecond)
	got = nil
	for _, m := range tr.msgs {
		got = append(got, m["type"].(string))
		if m["type"] == "result" {
			if m["id"] != "s2" || m["status"] != "failed" || !strings.Contains(m["error"].(string), "toolshell: view.cell: ") {
				t.Errorf("result of a rejected set = %v", m)
			}
		}
	}
	if strings.Join(got, ",") != "error,result,state" {
		t.Errorf("messages %v, want error, result, state", got)
	}
	tr.msgs = nil

	// Without a request ID there is no result, as before.
	f.send(`{"type":"set","id":"view.cell","value":9}`)
	f.tick(time.Millisecond)
	if got := strings.Join(tr.types(), ","); got != "state" {
		t.Errorf("messages %q, want only state", got)
	}
}
