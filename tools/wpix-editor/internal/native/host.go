//go:build !(js && wasm)

package native

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/editor/headless"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/editor/toolshell/debugpanel"
	"github.com/weakpixel/engine/internal/editorapp"
)

// runHosted runs the tool of opts.File for a native host that listens on
// addr (the MCP server sets WPIX_BRIDGE; see doc/guide/engine/dev-tools.md).
// It speaks the tool protocol over the connection, as the page build does
// over its page: the host owns the file, so a document tool edits through
// [toolshell.HostDocument] (the host sends the text and writes every edit),
// and a missing file is an error, since a starter makes a new file only for
// a person at the standalone editor. The window and its debug panel stay, so
// a developer watches what the host does; WPIX_HEADLESS=1 runs without
// either. The program ends when the host closes the connection.
func runHosted(opts Options, addr string) error {
	kind, err := editorapp.KindOfFile(os.DirFS(filepath.Dir(opts.File)), filepath.Base(opts.File))
	if err != nil {
		return err
	}
	_, root, key, err := editorapp.Resolve(opts.File, false)
	if err != nil {
		return err
	}
	tool := kind.New()
	if c, ok := tool.(toolshell.Checker); ok {
		if err := c.Check(os.DirFS(root), key); err != nil {
			return err
		}
	}
	inbox := new(toolshell.Inbox)
	conn, err := hostlink.Dial(addr, os.Getenv(hostlink.EnvBridgeToken), inbox.Push)
	if err != nil {
		return err
	}
	defer conn.Close()

	fsys := toolshell.NewOverlayFS(os.DirFS(root))
	// Root stays empty: a tool's create message goes to the host, which writes.
	cfg := toolshell.Config{Name: kind.Tool, Tool: tool, Key: key, FS: fsys, Overlay: fsys, Transport: conn, Inbox: inbox}
	if _, ok := tool.(toolshell.DocumentTool); ok {
		cfg.Document = toolshell.NewHostDocument(conn)
	}
	noWindow := hostlink.Headless()
	var panel *debugpanel.Panel
	if !noWindow {
		panel = debugpanel.New()
		cfg.Renderer = panel
	}
	sh := toolshell.New(cfg)
	e := newEngine(kind, fsys, sh, noWindow, sh.ReportError)
	defer e.Close()
	if noWindow {
		return headless.Run(e)
	}
	if err := runWindow(e, panel, opts.File, func() bool { return false }); err != nil {
		return fmt.Errorf("wpix-editor: %w", err)
	}
	return nil
}
