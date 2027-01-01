package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/weakpixel/engine/support/release"
)

// toolPackage is the package of the engine's native wpix-editor, built from
// the project's module so it is the engine version the project pins.
const toolPackage = "github.com/weakpixel/engine/tools/wpix-editor"

// toolProtocolVersion is the tool protocol's version, hostlink.Version. A
// test checks that they are equal.
const toolProtocolVersion = 3

// toolManager runs at most one wpix-editor tool, as a child process
// connected over loopback TCP like the game (doc/guide/tools.md#tools). It
// shares the server's log ring with the game, so the tool's output reads with
// read_logs under its own streams.
type toolManager struct {
	t    *tools
	logs *logRing
	// pkg is the package that is built and run; toolPackage unless a test
	// swaps in a stand-in.
	pkg string
	// connectTimeout is how long a started tool has to send ready.
	connectTimeout time.Duration
	// pollEvery is how often the open file is checked for outside changes.
	pollEvery time.Duration

	opMu sync.Mutex // open and close do not overlap

	mu   sync.Mutex
	cur  *toolSession
	last *exitInfo // how the previous tool ended
}

func newToolManager(t *tools, logs *logRing) *toolManager {
	return &toolManager{t: t, logs: logs, pkg: toolPackage, connectTimeout: connectTimeout, pollEvery: assetPollInterval}
}

// toolSession is one running tool.
type toolSession struct {
	cmd      *exec.Cmd
	cl       *toolClient
	pid      int
	path     string // asset key of the open file
	abs      string // its file
	headless bool
	started  time.Time
	buildDur time.Duration

	exited chan struct{} // closed when the process has ended; exit and the manager's last are set before
	exit   exitInfo
	cancel context.CancelFunc // stops the document loop

	// syncMu guards text and the writes and sends that change it (tool-sync.go).
	syncMu sync.Mutex
	// text is the document text the file and the tool both have: the last
	// one written to the file for the tool, or sent to it.
	text []byte
	// missing is set once the file was reported missing, by the loop alone.
	missing bool
}

// current returns the running tool, or nil.
func (m *toolManager) current() *toolSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil {
		return nil
	}
	select {
	case <-m.cur.exited:
		return nil
	default:
		return m.cur
	}
}

// need returns the running tool or the error every tool_* tool gives without one.
func (m *toolManager) need() (*toolSession, error) {
	if s := m.current(); s != nil {
		return s, nil
	}
	return nil, errors.New("no tool is open: tool_open a file first (tool_state says how the last one ended)")
}

// toolBuildError is a failed `go build` of the tool.
type toolBuildError struct{ Output string }

func (e *toolBuildError) Error() string {
	return "the tool did not build:\n" + e.Output
}

// build compiles the tool into build/wpix-mcp/ of the project (never next to
// the source) and returns the binary; a script game gets that of its engine
// release. The Go build cache makes a repeat cheap.
func (m *toolManager) build(ctx context.Context) (string, time.Duration, error) {
	p := m.t.p
	if p.Script {
		return p.scriptEditor(ctx, release.ToolEditor)
	}
	if moduleRoot(p.Root) == "" {
		return "", 0, errors.New("tool_open builds the engine's wpix-editor from the project's Go module, and the project has no go.mod")
	}
	name := "wpix-editor"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(p.Root, "build", "wpix-mcp", name)
	began := time.Now()
	out, err := runGoBuild(ctx, p.Root, bin, m.pkg)
	if err != nil {
		if ctx.Err() != nil {
			return "", 0, ctx.Err()
		}
		var ee *exec.Error
		if errors.As(err, &ee) {
			return "", 0, fmt.Errorf("cannot run go: %v", err)
		}
		msg := trimLines(string(out), maxBuildLines)
		if m.pkg == toolPackage {
			msg += "\nif go.sum lacks entries or the package is unknown, run: go get -tool " + toolPackage
		}
		return "", 0, &toolBuildError{Output: msg}
	}
	return bin, time.Since(began), nil
}

// runGoBuild runs `go build -o bin pkg` in dir.
func runGoBuild(ctx context.Context, dir, bin, pkg string, tags ...string) ([]byte, error) {
	args := []string{"build"}
	for _, t := range tags {
		args = append(args, "-tags", t)
	}
	args = append(args, "-o", bin, pkg)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// open stops the running tool, builds the tool and starts it on the file at
// path. It returns once the tool sent ready and has the document.
func (m *toolManager) open(ctx context.Context, path string, headless bool) (*toolSession, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	abs, key, err := m.t.p.AssetPath(path)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("%s: %v (list_assets lists the files; write_asset_document creates an effect or animation first)", key, err)
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("%s is a folder", key)
	}
	text, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	bin, took, err := m.build(ctx)
	if err != nil {
		return nil, err
	}
	// The old tool is replaced only once the new one built.
	if old := m.current(); old != nil {
		m.stopSession(old)
	}
	return m.launch(ctx, bin, took, abs, key, text, headless)
}

// launch starts the binary on abs, waits for its ready message and sends it
// the document. It holds m.opMu.
func (m *toolManager) launch(ctx context.Context, bin string, buildDur time.Duration, abs, key string, text []byte, headless bool) (*toolSession, error) {
	ln, tok, err := listenHost()
	if err != nil {
		return nil, err
	}
	m.logs.add("server", "starting "+bin+" "+abs)
	stdout, stderr := &lineWriter{ring: m.logs, stream: "tool-stdout"}, &lineWriter{ring: m.logs, stream: "tool-stderr"}
	cmd := exec.Command(bin, abs)
	cmd.Dir = m.t.p.Root
	hl := ""
	if headless {
		hl = "1"
	}
	cmd.Env = append(os.Environ(), envBridge+"="+ln.Addr().String(), envToken+"="+tok, envHeadless+"="+hl)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		ln.Close()
		return nil, fmt.Errorf("cannot start the tool: %v", err)
	}
	s := &toolSession{cmd: cmd, pid: cmd.Process.Pid, path: key, abs: abs, headless: headless, text: text,
		started: time.Now(), buildDur: buildDur, exited: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		stdout.flush()
		stderr.flush()
		s.exit = exitInfo{PID: s.pid, Status: exitStatus(err), At: time.Now()}
		m.logs.add("server", fmt.Sprintf("the tool (pid %d) ended: %s", s.pid, s.exit.Status))
		// last is set before exited is closed, as for the game: tool_close
		// returns once exited is closed, and a tool_state right after it must
		// see how it ended.
		m.mu.Lock()
		m.last = &s.exit
		m.mu.Unlock()
		close(s.exited)
		ln.Close()
	}()

	fail := func(err error) (*toolSession, error) {
		cmd.Process.Kill()
		<-s.exited
		ln.Close()
		if tail := m.logs.tail(15); tail != "" {
			err = fmt.Errorf("%w\nlast lines of the tool's output:\n%s", err, tail)
		}
		return nil, err
	}

	conns := make(chan gameLink, 1)
	go acceptGame(ln, tok, conns)
	var link gameLink
	select {
	case link = <-conns:
	case <-s.exited:
		return fail(fmt.Errorf("the tool ended before it connected (%s)", s.exit.Status))
	case <-ctx.Done():
		return fail(ctx.Err())
	case <-time.After(m.connectTimeout):
		return fail(fmt.Errorf("the tool did not connect within %v", m.connectTimeout))
	}
	cl := newToolClient(&tcpConn{conn: link.conn}, m.logs)
	s.cl = cl
	go func() { <-s.exited; cl.markClosed() }()
	go cl.readLoop(link.r)
	if err := cl.waitReady(ctx, m.connectTimeout, toolProtocolVersion); err != nil {
		return fail(err)
	}
	if cl.info.Document {
		if err := cl.sendDocument(text); err != nil {
			return fail(err)
		}
		// The tool loads the text and sends its state; a tool whose state
		// stays the same sends none, so a wait that ends is not an error.
		wctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_ = cl.await(wctx, 3*time.Second, "the document", func() bool { return cl.stateN > 1 })
		cancel()
	}

	wctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go m.t.toolLoop(wctx, s, m.pollEvery)
	m.mu.Lock()
	m.cur = s
	m.mu.Unlock()
	return s, nil
}

// stopSession ends s: it closes the connection, which makes the tool quit,
// and kills the process if it is still there after [stopTimeout].
func (m *toolManager) stopSession(s *toolSession) {
	if s.cancel != nil {
		s.cancel()
	}
	if s.cl != nil {
		s.cl.close()
	}
	select {
	case <-s.exited:
	case <-time.After(stopTimeout):
		m.logs.add("server", "the tool did not quit, killing it")
		s.cmd.Process.Kill()
		<-s.exited
	}
}

// stop ends the running tool. It reports false when none ran.
func (m *toolManager) stop() (exitInfo, bool) {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	s := m.current()
	if s == nil {
		return exitInfo{}, false
	}
	m.stopSession(s)
	return s.exit, true
}

// shutdown stops the tool when the server ends.
func (m *toolManager) shutdown() { m.stop() }

// lastExit returns how the previous tool ended, or nil.
func (m *toolManager) lastExit() *exitInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}
