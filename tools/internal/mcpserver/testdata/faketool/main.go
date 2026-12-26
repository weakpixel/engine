// Command faketool is a stand-in for the engine's wpix-editor in the tests of
// the MCP server: it speaks the tool protocol over the TCP connection the
// server names in the environment, without an engine. It takes the file as
// its argument like wpix-editor, echoes set as state, answers invoke, and
// ends when the connection closes.
//
// FAKETOOL_MODE changes it: "silent" never connects, "exit" ends at once with
// a message on stderr, "oldversion" says protocol version 2.
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// onePixelPNG is a valid 1x1 PNG.
const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func main() {
	fmt.Println("faketool stdout hello")
	fmt.Fprintln(os.Stderr, "faketool stderr hello")
	fmt.Printf("args=%v headless=%q\n", os.Args[1:], os.Getenv("WPIX_HEADLESS"))
	switch os.Getenv("FAKETOOL_MODE") {
	case "silent":
		time.Sleep(time.Hour)
	case "exit":
		fmt.Fprintln(os.Stderr, "faketool: cannot open this file")
		os.Exit(1)
	}
	version := 3
	if os.Getenv("FAKETOOL_MODE") == "oldversion" {
		version = 2
	}
	conn, err := net.Dial("tcp", os.Getenv("WPIX_BRIDGE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Fprintln(conn, os.Getenv("WPIX_BRIDGE_TOKEN"))
	send := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintf(conn, "%s\n", data)
	}

	// The state: one number, one preview-carrying collection, one readout of
	// the document's size.
	value := 1.0
	docLen := 0
	state := func() map[string]any {
		return map[string]any{"title": filepath.Base(os.Args[1]), "groups": []any{map[string]any{
			"id": "main", "label": "Main", "controls": []any{
				map[string]any{"id": "speed", "label": "Speed", "kind": "number", "value": value, "min": 0, "max": 10},
				map[string]any{"id": "items", "label": "Items", "kind": "collection", "value": "a",
					"items": []any{map[string]any{"id": "a", "label": "A", "preview": "data:image/png;base64,AAAA"}}},
				map[string]any{"id": "doc.len", "label": "Document", "kind": "readout", "value": docLen},
			}}, map[string]any{"id": "view", "label": "View", "controls": []any{
			map[string]any{"id": "view.screenshot", "label": "Screenshot", "kind": "action"},
		}}}}
	}
	send(map[string]any{"type": "ready", "version": version, "tool": "fx", "path": filepath.Base(os.Args[1]),
		"document": true, "capabilities": []string{"fx.restart", "screenshot.capture"}, "state": state()})

	r := bufio.NewReaderSize(conn, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			fmt.Println("faketool: connection closed")
			return
		}
		var m struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Value     json.RawMessage `json:"value"`
			Command   string          `json:"command"`
			Text      string          `json:"text"`
			Request   string          `json:"request"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch m.Type {
		case "document":
			docLen = len(m.Text)
			fmt.Printf("faketool: document %q\n", m.Text)
			send(map[string]any{"type": "state", "state": state()})
		case "set":
			// As the shell: an error, then with a request ID its result, then
			// the state. "noise" reports an unrelated error first, which the
			// host must not take for a rejection.
			rejected := ""
			switch m.ID {
			case "speed":
				var v float64
				if json.Unmarshal(m.Value, &v) != nil || v < 0 || v > 10 {
					rejected = "toolshell: speed: " + string(m.Value) + " is outside 0 to 10"
				} else {
					value = v
				}
			case "items":
			case "noise":
				send(map[string]any{"type": "error", "message": "asset fx/missing.png: file does not exist"})
			default:
				rejected = "toolshell: " + m.ID + ": unknown control"
			}
			if rejected != "" {
				send(map[string]any{"type": "error", "message": rejected})
			}
			if m.Request != "" {
				r := map[string]any{"type": "result", "id": m.Request, "status": "succeeded"}
				if rejected != "" {
					r["status"], r["error"] = "failed", rejected
				}
				send(r)
			}
			send(map[string]any{"type": "state", "state": state()})
		case "invoke":
			switch m.Command {
			case "fx.restart":
				send(map[string]any{"type": "result", "id": m.ID, "status": "succeeded"})
			case "fail":
				send(map[string]any{"type": "result", "id": m.ID, "status": "failed", "code": "unknown-command", "error": "toolshell: unknown command fail"})
			case "edit":
				var a struct {
					Text string `json:"text"`
				}
				json.Unmarshal(m.Arguments, &a)
				send(map[string]any{"type": "edit", "text": a.Text})
				send(map[string]any{"type": "result", "id": m.ID, "status": "succeeded"})
			case "create":
				var a struct {
					Path string `json:"path"`
					Text string `json:"text"`
				}
				json.Unmarshal(m.Arguments, &a)
				send(map[string]any{"type": "create", "path": a.Path, "text": a.Text,
					"files": []any{map[string]any{"path": "side-" + a.Path, "data": base64.StdEncoding.EncodeToString([]byte("side"))}}})
				send(map[string]any{"type": "result", "id": m.ID, "status": "succeeded"})
			case "open":
				send(map[string]any{"type": "open", "path": "other.fx.json"})
				send(map[string]any{"type": "result", "id": m.ID, "status": "succeeded"})
			default:
				send(map[string]any{"type": "result", "id": m.ID, "status": "failed", "code": "unknown-command", "error": "toolshell: unknown command " + m.Command})
			}
		case "screenshot":
			png, _ := base64.StdEncoding.DecodeString(onePixelPNG)
			if os.Getenv("WPIX_HEADLESS") == "1" {
				send(map[string]any{"type": "screenshot", "id": m.ID, "error": "the tool draws nothing"})
				continue
			}
			send(map[string]any{"type": "screenshot", "id": m.ID, "png": png, "width": 1, "height": 1, "tick": 7})
		}
	}
}
