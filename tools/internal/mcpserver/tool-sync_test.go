package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitFor polls cond until it holds or five seconds passed.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// logText is everything in the log ring.
func logText(tl *tools) string {
	var sb strings.Builder
	lines, _, _ := tl.game.logs.read(0, 0)
	for _, l := range lines {
		sb.WriteString(l.Text + "\n")
	}
	return sb.String()
}

// docLenOf returns the document length the stand-in tool reports.
func docLenOf(s *toolSession) string {
	_, state, _ := s.cl.snapshot()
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
			if c.ID == "doc.len" {
				return string(c.Value)
			}
		}
	}
	return ""
}

func invokeArgs(t *testing.T, s *toolSession, command string, args map[string]string) toolResult {
	t.Helper()
	raw, _ := json.Marshal(args)
	res, err := s.cl.invoke(context.Background(), command, raw)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestToolEditWritesFile: an edit of the tool is written to its file, and the
// write is not sent back to the tool as a document.
func TestToolEditWritesFile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, tl := fakeToolProject(t)
	tl.tool.pollEvery = 50 * time.Millisecond
	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "assets", fxKey)
	const edited = `{"emitters":[1,2,3]}`
	if res := invokeArgs(t, s, "edit", map[string]string{"text": edited}); res.Status != "succeeded" {
		t.Fatalf("edit = %+v", res)
	}
	waitFor(t, "the edit in the file", func() bool {
		data, _ := os.ReadFile(file)
		return string(data) == edited
	})
	time.Sleep(300 * time.Millisecond) // several polls: none may send the text back
	if n := strings.Count(logText(tl), "faketool: document"); n != 1 {
		t.Errorf("the tool got %d documents, want only the one at open", n)
	}
}

// TestToolSeesOutsideChange: a change of the file by anything else reaches the
// tool as a document.
func TestToolSeesOutsideChange(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, tl := fakeToolProject(t)
	tl.tool.pollEvery = 50 * time.Millisecond
	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	const outside = `{"emitters":[],"note":"edited in an editor"}`
	if err := os.WriteFile(filepath.Join(dir, "assets", fxKey), []byte(outside), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the document in the tool", func() bool { return docLenOf(s) == itoa(len(outside)) })
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// TestToolWriteDocumentSendsAtOnce: a document written by an edit tool reaches
// the tool without waiting for a poll.
func TestToolWriteDocumentSendsAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, tl := fakeToolProject(t)
	tl.tool.pollEvery = time.Hour // only the direct send can reach the tool
	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, "assets", fxKey)
	next := []byte(`{"emitters":[],"by":"an edit tool"}`)
	tl.docMu.Lock() // as every caller of writeDocument holds it
	err = tl.writeDocument(abs, fxKey, []byte(`{"emitters":[]}`), next)
	tl.docMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the document in the tool", func() bool { return docLenOf(s) == itoa(len(next)) })
}

// TestToolCreate: a tool's create writes the files it names, and never
// overwrites or leaves the asset root.
func TestToolCreate(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, tl := fakeToolProject(t)
	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	newFile := filepath.Join(dir, "assets", "fx", "new.fx.json")
	invokeArgs(t, s, "create", map[string]string{"path": "fx/new.fx.json", "text": `{"new":true}`})
	waitFor(t, "the new file", func() bool { _, err := os.Stat(newFile); return err == nil })
	waitFor(t, "the side file", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "assets", "side-fx", "new.fx.json"))
		return string(data) == "side"
	})

	// A second create of the same file is refused, and the file stays.
	invokeArgs(t, s, "create", map[string]string{"path": "fx/new.fx.json", "text": `{"new":false}`})
	waitFor(t, "the refusal note", func() bool {
		s.cl.mu.Lock()
		defer s.cl.mu.Unlock()
		return strings.Contains(strings.Join(s.cl.notes, "\n"), "already exists")
	})
	if data, _ := os.ReadFile(newFile); string(data) != `{"new":true}` {
		t.Errorf("a create overwrote the file: %s", data)
	}

	// A path outside the asset root is refused.
	invokeArgs(t, s, "create", map[string]string{"path": "../escaped.fx.json", "text": "{}"})
	waitFor(t, "the outside note", func() bool {
		s.cl.mu.Lock()
		defer s.cl.mu.Unlock()
		return strings.Contains(strings.Join(s.cl.notes, "\n"), "escaped.fx.json")
	})
	if _, err := os.Stat(filepath.Join(dir, "escaped.fx.json")); err == nil {
		t.Error("a create left the asset root")
	}
}

// TestToolOpenRequestIsANote: a tool's request to open another file is
// reported, not carried out.
func TestToolOpenRequestIsANote(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	_, tl := fakeToolProject(t)
	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	invokeArgs(t, s, "open", nil)
	waitFor(t, "the note", func() bool {
		s.cl.mu.Lock()
		defer s.cl.mu.Unlock()
		return strings.Contains(strings.Join(s.cl.notes, "\n"), "other.fx.json")
	})
	if tl.tool.current() != s {
		t.Error("the tool was replaced by its own open request")
	}
	if _, _, notes := s.cl.snapshot(); len(notes) == 0 {
		t.Error("snapshot has no notes")
	}
	if _, _, notes := s.cl.snapshot(); len(notes) != 0 {
		t.Errorf("notes were not cleared by the first snapshot: %v", notes)
	}
}
