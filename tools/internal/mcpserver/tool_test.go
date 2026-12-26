package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/tools/internal/mcp"
)

// fxKey is the effect file the tool tests open.
const fxKey = "fx/spark.fx.json"

// fakeToolProject is a copy of the test project with an effect file and the
// stand-in tool (folder faketool/) as the tool package.
func fakeToolProject(t *testing.T) (dir string, tl *tools) {
	t.Helper()
	dir, _, tl = fakeToolServer(t)
	return dir, tl
}

// fakeToolServer is fakeToolProject that also returns the MCP server.
func fakeToolServer(t *testing.T) (dir string, s *mcp.Server, tl *tools) {
	t.Helper()
	dir = copyFixture(t)
	src, err := os.ReadFile("testdata/faketool/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "faketool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "faketool", "main.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets", "fx"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", fxKey), []byte(`{"emitters":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _, tl, err = build(Options{ProjectOptions: ProjectOptions{Dir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	tl.tool.pkg = "./faketool"
	tl.tool.connectTimeout = 20 * time.Second
	t.Cleanup(tl.tool.shutdown)
	return dir, s, tl
}

// TestToolProtocolConstants: the names and the version this package repeats
// are hostlink's.
func TestToolProtocolConstants(t *testing.T) {
	if toolProtocolVersion != hostlink.Version {
		t.Errorf("toolProtocolVersion %d, hostlink.Version %d", toolProtocolVersion, hostlink.Version)
	}
	if toolPackage != "github.com/weakpixel/engine/tools/wpix-editor" {
		t.Errorf("toolPackage %q is not the engine's wpix-editor", toolPackage)
	}
}

// TestToolProcess runs the stand-in tool as a child process: build into
// build/, connect with the token, ready, the document, log capture, stop.
func TestToolProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir, tl := fakeToolProject(t)
	if _, err := tl.tool.need(); err == nil || !strings.Contains(err.Error(), "tool_open") {
		t.Errorf("need without a tool = %v, want a hint to tool_open", err)
	}

	s, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	if s.cl.info.Tool != "fx" || s.cl.info.Path != "spark.fx.json" || !s.cl.info.Document {
		t.Errorf("ready = %+v", s.cl.info)
	}
	info, state, _ := s.cl.snapshot()
	if len(info.Capabilities) != 2 || !strings.Contains(string(state), `"doc.len"`) {
		t.Errorf("snapshot = %+v %s", info, state)
	}
	if !strings.Contains(string(state), `"value":15`) { // the document's length: it was sent
		t.Errorf("the tool did not get the document: %s", state)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "wpix-mcp", "wpix-editor")); err != nil {
		t.Errorf("the binary is not under build/wpix-mcp/: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "faketool", "faketool*")); len(matches) > 0 {
		t.Errorf("a binary was written next to the source: %v", matches)
	}

	var logs []string
	lines, _, _ := tl.game.logs.read(0, 0)
	for _, l := range lines {
		logs = append(logs, l.Stream+": "+l.Text)
	}
	text := strings.Join(logs, "\n")
	// The system's temp folder may be a symbolic link (macOS), so the
	// absolute path is checked by its end.
	for _, want := range []string{"tool-stdout: faketool stdout hello", "tool-stderr: faketool stderr hello", "assets/fx/spark.fx.json] headless=\"1\""} {
		mustContain(t, text, want)
	}

	if exit, ok := tl.tool.stop(); !ok || !strings.Contains(exit.Status, "exited with status 0") {
		t.Errorf("stop = %+v, %v", exit, ok)
	}
	if tl.tool.current() != nil {
		t.Error("the tool still counts as running")
	}
	if tl.tool.lastExit() == nil {
		t.Error("the end of the tool was not recorded")
	}
	lines, _, _ = tl.game.logs.read(0, 0)
	var end string
	for _, l := range lines {
		end += l.Text + "\n"
	}
	mustContain(t, end, "faketool: connection closed") // the tool saw the close and ended by itself
}

// TestToolReplacesTool: opening a file while a tool runs ends the old one.
func TestToolReplacesTool(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	_, tl := fakeToolProject(t)
	first, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := tl.tool.open(context.Background(), fxKey, true)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.exited:
	default:
		t.Error("the first tool still runs after the second opened")
	}
	if tl.tool.current() != second {
		t.Error("the current tool is not the second")
	}
}

// TestToolOpenErrors: what goes wrong before or while the tool starts is
// said in words the agent can act on.
func TestToolOpenErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	for _, tc := range []struct {
		name string
		mode string
		pkg  string
		path string
		want string
	}{
		{"missing file", "", "", "fx/none.fx.json", "write_asset_document"},
		{"outside the root", "", "", "../outside.fx.json", "outside"},
		{"build error", "", "./nothing", fxKey, "did not build"},
		{"old protocol", "oldversion", "", fxKey, "version 2"},
		{"tool exits", "exit", "", fxKey, "cannot open this file"},
		{"never connects", "silent", "", fxKey, "did not connect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, tl := fakeToolProject(t)
			if tc.mode != "" {
				t.Setenv("FAKETOOL_MODE", tc.mode)
			}
			if tc.pkg != "" {
				tl.tool.pkg = tc.pkg
			}
			tl.tool.connectTimeout = 3 * time.Second
			_, err := tl.tool.open(context.Background(), tc.path, true)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("open = %v, want an error with %q", err, tc.want)
			}
			if tl.tool.current() != nil {
				t.Error("a failed open left a tool running")
			}
		})
	}
}

// TestToolBuildNeedsModule: a project without go.mod (a script game) says why.
func TestToolBuildNeedsModule(t *testing.T) {
	_, tl := fakeToolProject(t)
	tl.p.Root = t.TempDir() // a folder with no go.mod above it
	if _, _, err := tl.tool.build(context.Background()); err == nil || !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("build = %v, want a go.mod error", err)
	}
}
