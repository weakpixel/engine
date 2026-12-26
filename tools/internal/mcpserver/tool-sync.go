package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// This file keeps a tool and the file it shows in step (doc/guide/tools.md#tools).
// The tool owns no file under a host: it sends every change of its document
// as an edit, and the server writes it; the other way, a change of the file
// by anything else (the developer's editor, write_asset_document) is sent to
// the tool as a document. s.text is the text both sides have, so neither
// direction echoes the other.

// toolLoop runs for the life of a tool session: it writes the tool's edits
// and creates, and sends the file's outside changes.
func (t *tools) toolLoop(ctx context.Context, s *toolSession, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	var seen stamp
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.cl.closedCh:
			return
		case <-s.cl.wake:
			edit, hasEdit, creates := s.cl.takeWork()
			if hasEdit {
				if err := t.applyToolEdit(s, edit); err != nil {
					t.tool.logs.add("server", fmt.Sprintf("could not write the edit of the tool to %s: %v", s.path, err))
					s.cl.addNote(fmt.Sprintf("the edit was not written to %s: %v", s.path, err))
				}
			}
			for _, c := range creates {
				if err := t.applyToolCreate(c); err != nil {
					t.tool.logs.add("server", fmt.Sprintf("the tool's create of %s was refused: %v", c.Path, err))
					s.cl.addNote(fmt.Sprintf("the tool's create of %s was refused: %v", c.Path, err))
				} else {
					s.cl.addNote(fmt.Sprintf("the tool created %s and %d more file(s)", c.Path, len(c.Files)))
				}
			}
		case <-tick.C:
			if s.cl.info.Document {
				seen = t.pollToolFile(s, seen)
			}
		}
	}
}

// applyToolEdit writes the text the tool made to its file. It takes the
// document lock, so it does not interleave with an edit tool's read-modify-write.
func (t *tools) applyToolEdit(s *toolSession, text []byte) error {
	t.docMu.Lock()
	defer t.docMu.Unlock()
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if bytes.Equal(text, s.text) {
		return nil
	}
	if err := writeFileAtomic(s.abs, text); err != nil {
		return err
	}
	s.text = bytes.Clone(text)
	return nil
}

// applyToolCreate writes the new document and the files a tool names (its
// Save as). Every path must be inside the asset root, and none may exist:
// the tool's create never overwrites, so the whole create is refused when one
// does.
func (t *tools) applyToolCreate(c toolCreate) error {
	type file struct {
		abs  string
		data []byte
	}
	paths := []toolFile{{Path: c.Path, Data: []byte(c.Text)}}
	paths = append(paths, c.Files...)
	var files []file
	for _, f := range paths {
		abs, key, err := t.p.AssetPath(f.Path)
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err == nil {
			return fmt.Errorf("%s already exists (the tool's create never overwrites; nothing was written)", key)
		}
		files = append(files, file{abs, f.Data})
	}
	t.docMu.Lock()
	defer t.docMu.Unlock()
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.abs), 0o755); err != nil {
			return err
		}
		if err := writeFileAtomic(f.abs, f.data); err != nil {
			return err
		}
	}
	return nil
}

// pollToolFile sends the tool the file's text when something else changed
// it, and returns the file's stamp. A file that is gone is noted once.
func (t *tools) pollToolFile(s *toolSession, seen stamp) stamp {
	fi, err := os.Stat(s.abs)
	if err != nil {
		if !s.missing {
			s.missing = true
			s.cl.addNote(fmt.Sprintf("%s was removed or cannot be read: %v", s.path, err))
		}
		return seen
	}
	s.missing = false
	now := stamp{fi.ModTime(), fi.Size()}
	if now == seen {
		return seen
	}
	text, err := os.ReadFile(s.abs)
	if err != nil {
		return seen
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if !bytes.Equal(text, s.text) {
		if err := s.cl.sendDocument(text); err != nil {
			return seen
		}
		s.text = text
	}
	return now
}

// sendToTool tells a running tool that shows the document key that its text
// is now next, at once instead of at the next poll. It is called after a
// write by an edit tool; the caller may hold the document lock.
func (t *tools) sendToTool(key string, next []byte) {
	s := t.tool.current()
	if s == nil || s.path != key || !s.cl.info.Document {
		return
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if bytes.Equal(next, s.text) {
		return
	}
	if err := s.cl.sendDocument(next); err == nil {
		s.text = bytes.Clone(next)
	}
}
