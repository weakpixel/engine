//go:build !(js && wasm)

package native

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/editor/fxedit"
	"github.com/weakpixel/engine/editor/hostlink"
)

// hostEnd is the host's side of a connection a hosted tool made.
type hostEnd struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
	msgs chan map[string]any
}

// startHosted runs the tool of file under a host in the background and
// returns the host's end and a channel that gets Run's result.
func startHosted(t *testing.T, file string, headless bool) (*hostEnd, <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	t.Setenv(hostlink.EnvBridge, ln.Addr().String())
	t.Setenv(hostlink.EnvBridgeToken, "tok")
	if headless {
		t.Setenv(hostlink.EnvHeadless, "1")
	}
	done := make(chan error, 1)
	go func() { done <- Run(Options{File: file}) }()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	h := &hostEnd{t: t, conn: conn, r: bufio.NewReader(conn), msgs: make(chan map[string]any, 64)}
	line, err := hostlink.ReadLine(h.r)
	if err != nil || string(line) != "tok" {
		t.Fatalf("token line %q, %v", line, err)
	}
	go func() {
		defer close(h.msgs)
		for {
			line, err := hostlink.ReadLine(h.r)
			if len(line) > 0 {
				var m map[string]any
				if json.Unmarshal(line, &m) == nil {
					h.msgs <- m
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return h, done
}

// next returns the next message of the given type, skipping others.
func (h *hostEnd) next(typ string) map[string]any {
	h.t.Helper()
	timeout := time.After(20 * time.Second)
	for {
		select {
		case m, ok := <-h.msgs:
			if !ok {
				h.t.Fatalf("the tool closed the connection before a %s message", typ)
			}
			if m["type"] == typ {
				return m
			}
		case <-timeout:
			h.t.Fatalf("no %s message from the tool", typ)
		}
	}
}

func (h *hostEnd) send(v any) {
	h.t.Helper()
	data, _ := json.Marshal(v)
	if _, err := h.conn.Write(append(data, '\n')); err != nil {
		h.t.Fatal(err)
	}
}

// effectFile writes a sample effect and the files it names into a new folder.
func effectFile(t *testing.T) (file string, text []byte) {
	t.Helper()
	dir := t.TempDir()
	text, files := fxedit.NewEffect("spark.fx.json")
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file = filepath.Join(dir, "spark.fx.json")
	if err := os.WriteFile(file, text, 0o644); err != nil {
		t.Fatal(err)
	}
	return file, text
}

// controlValue returns the value of the control id in a state message or the
// state of a ready message, and whether it is there.
func controlValue(m map[string]any, id string) (any, bool) {
	state, _ := m["state"].(map[string]any)
	groups, _ := state["groups"].([]any)
	for _, g := range groups {
		controls, _ := g.(map[string]any)["controls"].([]any)
		for _, c := range controls {
			c := c.(map[string]any)
			if c["id"] == id {
				return c["value"], true
			}
		}
	}
	return nil, false
}

func TestRunUnderHost(t *testing.T) {
	file, text := effectFile(t)
	h, done := startHosted(t, file, true)

	ready := h.next("ready")
	if ready["version"] != float64(hostlink.Version) || ready["tool"] != "fx" || ready["path"] != "spark.fx.json" {
		t.Fatalf("ready = %v", ready)
	}
	if ready["document"] != true {
		t.Error("ready.document = false: the tool must ask the host for the file's text")
	}
	if !slices.Contains(toStrings(ready["capabilities"]), "fx.restart") {
		t.Errorf("capabilities %v lack fx.restart", ready["capabilities"])
	}

	h.send(map[string]any{"type": "document", "text": string(text)})
	h.send(map[string]any{"type": "set", "id": "view.background", "value": "light"})
	for {
		st := h.next("state")
		if v, _ := controlValue(st, "view.background"); v == "light" {
			break
		}
	}

	h.send(map[string]any{"type": "invoke", "id": "r1", "command": "fx.restart"})
	if res := h.next("result"); res["id"] != "r1" || res["status"] != "succeeded" {
		t.Errorf("fx.restart result = %v", res)
	}

	// An action that changes the document is sent back as an edit.
	h.send(map[string]any{"type": "invoke", "id": "r2", "command": "emitter.add"})
	edit := h.next("edit")
	if got, _ := edit["text"].(string); got == "" || got == string(text) {
		t.Errorf("emitter.add sent edit text %q, want a changed effect", got)
	}

	// The host going away ends the tool.
	h.conn.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil once the host closed the connection", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after the host closed the connection")
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestHeadlessNeedsHost(t *testing.T) {
	file, _ := effectFile(t)
	t.Setenv(hostlink.EnvBridge, "")
	t.Setenv(hostlink.EnvHeadless, "1")
	err := Run(Options{File: file})
	if err == nil || !strings.Contains(err.Error(), hostlink.EnvBridge) {
		t.Errorf("Run = %v, want an error naming %s", err, hostlink.EnvBridge)
	}
}

func TestHostedMissingFile(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv(hostlink.EnvBridge, ln.Addr().String())
	t.Setenv(hostlink.EnvHeadless, "1")
	err = Run(Options{File: filepath.Join(t.TempDir(), "missing.fx.json")})
	if err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("Run = %v, want a missing file error: a host opens existing files only", err)
	}
}
