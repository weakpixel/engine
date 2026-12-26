package toolshell

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
)

// textTool shows the host's text of *.txt files.
type textTool struct {
	counterTool
	key   string
	texts []string
}

func (p *textTool) Open(s *Shell, key string) error { p.shell, p.key = s, key; return nil }
func (p *textTool) Close(*Shell)                    {}
func (p *textTool) WantsText() bool                 { return strings.HasSuffix(p.key, ".txt") }
func (p *textTool) ShowText(text []byte) error {
	if string(text) == "bad" {
		return errors.New("view: bad text")
	}
	p.texts = append(p.texts, string(text))
	return nil
}

// noLoad hides counterTool's Load, which would make it a DocumentTool.
type noLoad struct{ *textTool }

func (noLoad) Load() {}

func TestTextPreviewer(t *testing.T) {
	tr, tool := &fakeTransport{}, &textTool{}
	s := New(Config{Name: "view", Tool: noLoad{tool}, Key: "a.txt", Transport: tr})
	e := game.New(game.Config{NoAudio: true, Width: 320, Height: 180, FS: fstest.MapFS{}, Tool: s})
	defer e.Close()
	ready := func() any {
		for _, m := range tr.msgs {
			if m["type"] == "ready" {
				return m["document"]
			}
		}
		return "no ready"
	}
	send := func(msg string) {
		tr.msgs = nil
		s.Receive([]byte(msg))
		e.Update()
	}
	e.Update()
	if ready() != true {
		t.Errorf("ready.document = %v, want true", ready())
	}
	send(`{"type":"document","text":"one"}`)
	if got := tr.types(); !slices.Equal(got, []string{"state"}) {
		t.Errorf("a text is answered by %v, want one state although nothing changed", got)
	}
	send(`{"type":"document","text":"bad"}`)
	if got := tr.types(); !slices.Contains(got, "error") {
		t.Errorf("a bad text is answered by %v", got)
	}
	send(`{"type":"open","path":"b.png"}`)
	if ready() == true {
		t.Error("ready.document is true for a file whose text is not wanted")
	}
	send(`{"type":"document","text":"two"}`)
	if got := tr.types(); !slices.Contains(got, "error") {
		t.Errorf("an unwanted text is answered by %v", got)
	}
	send(`{"type":"open","path":"c.txt"}`)
	if ready() != true {
		t.Error("ready.document is false after switching back")
	}
	send(`{"type":"document","text":"three"}`)
	if !slices.Equal(tool.texts, []string{"one", "three"}) {
		t.Errorf("texts %v", tool.texts)
	}
}
