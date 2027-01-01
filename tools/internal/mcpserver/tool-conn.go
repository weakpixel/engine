package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// This file is the host side of the tool protocol (doc/design/tool-protocol.md):
// it keeps what a wpix-editor tool last said and sends the messages the
// tool_* tools need. Like conn.go it repeats the message shapes, since this
// package cannot import the tool shell (it links Ebiten); the tests run the
// real wpix-editor against it.

// How long the client waits for an answer from a tool.
const (
	toolSetTimeout    = 10 * time.Second
	toolInvokeTimeout = 30 * time.Second
	// toolStateWait is how long invoke waits for the state a command
	// changed: a result says the command ran, and the tool sends the new
	// state in the same or the next tick.
	toolStateWait = 250 * time.Millisecond
	// maxNotes caps the notes kept between two tool_state calls.
	maxNotes = 50
)

var errToolGone = errors.New("the tool has exited or the connection to it closed (read_logs shows its output)")

// toolMessage is any message of a tool; Type says which fields are set.
type toolMessage struct {
	Type         string          `json:"type"`
	Version      int             `json:"version"`
	Tool         string          `json:"tool"`
	Path         string          `json:"path"`
	Document     bool            `json:"document"`
	Capabilities []string        `json:"capabilities"`
	State        json.RawMessage `json:"state"`
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	Value        json.RawMessage `json:"value"`
	Error        string          `json:"error"`
	Code         string          `json:"code"`
	Text         string          `json:"text"`
	Message      string          `json:"message"`
	Files        []toolFile      `json:"files"`
}

// toolFile is a file a tool's create message names.
type toolFile struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
}

// toolCreate is a tool's request to write a new document and its files.
type toolCreate struct {
	Path  string
	Text  string
	Files []toolFile
}

// toolResult is the answer to one invoke.
type toolResult struct {
	Status string          `json:"status"`
	Value  json.RawMessage `json:"value,omitempty"`
	Error  string          `json:"error,omitempty"`
	Code   string          `json:"code,omitempty"`

	// stateN is the client's count of states when the result arrived, so a
	// state after the result is told from one that was still on its way.
	stateN int
}

// toolInfo is what a tool said about itself in its ready message.
type toolInfo struct {
	Tool         string   `json:"tool"`
	Path         string   `json:"path"`
	Document     bool     `json:"document"`
	Capabilities []string `json:"capabilities"`
}

// toolClient is the host's end of one tool connection.
type toolClient struct {
	conn gameConn
	logs *logRing

	opMu sync.Mutex // one set or invoke at a time: answers are paired with requests by order

	mu       sync.Mutex
	changed  chan struct{} // closed and replaced whenever state changes
	closed   bool
	closedCh chan struct{}
	ready    bool
	version  int
	info     toolInfo
	state    json.RawMessage // the last state, as the tool sent it
	stateN   int             // states seen, ready's included
	results  map[string]toolResult
	errs     []string // every "error" message, in order
	notes    []string // what tool_state reports once: errors, open and create requests
	shots    map[string]chan shotAnswer
	latest   *shotAnswer // the last capture the tool took itself
	idN      int
	edit     []byte // the newest edit not yet written to the file
	hasEdit  bool
	creates  []toolCreate
	wake     chan struct{} // an edit or a create is waiting
}

func newToolClient(conn gameConn, logs *logRing) *toolClient {
	return &toolClient{
		conn: conn, logs: logs,
		changed: make(chan struct{}), closedCh: make(chan struct{}),
		results: map[string]toolResult{},
		shots:   map[string]chan shotAnswer{},
		wake:    make(chan struct{}, 1),
	}
}

// signalLocked wakes everyone in await. c.mu is held.
func (c *toolClient) signalLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

// markClosed records that the connection ended.
func (c *toolClient) markClosed() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.closedCh)
		c.signalLocked()
	}
}

// isClosed reports whether the connection ended.
func (c *toolClient) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// noteLocked adds a note for the next tool_state, dropping the oldest ones
// past [maxNotes]. c.mu is held.
func (c *toolClient) noteLocked(text string) {
	c.notes = append(c.notes, text)
	if over := len(c.notes) - maxNotes; over > 0 {
		c.notes = c.notes[over:]
	}
}

// handle processes one message from the tool, in the order the tool sent
// them.
func (c *toolClient) handle(raw []byte) {
	var m toolMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		c.logs.add("server", fmt.Sprintf("bad message from the tool: %v", err))
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.signalLocked()
	switch m.Type {
	case "ready":
		c.ready, c.version = true, m.Version
		c.info = toolInfo{Tool: m.Tool, Path: m.Path, Document: m.Document, Capabilities: m.Capabilities}
		c.state = bytes.Clone(m.State)
		c.stateN++
	case "state":
		c.state = bytes.Clone(m.State)
		c.stateN++
	case "result":
		c.results[m.ID] = toolResult{Status: m.Status, Value: bytes.Clone(m.Value), Error: m.Error, Code: m.Code, stateN: c.stateN}
	case "edit":
		// An edit replaces the whole document, so only the newest matters.
		c.edit, c.hasEdit = []byte(m.Text), true
		c.wakeLocked()
	case "create":
		c.creates = append(c.creates, toolCreate{Path: m.Path, Text: m.Text, Files: m.Files})
		c.wakeLocked()
	case "open":
		c.noteLocked(fmt.Sprintf("the tool asks to open %s: tool_open it to show it", m.Path))
	case "screenshot":
		var a shotAnswer
		if err := json.Unmarshal(raw, &a); err != nil {
			c.logs.add("server", fmt.Sprintf("bad screenshot answer: %v", err))
			return
		}
		if ch, ok := c.shots[a.ID]; ok && a.ID != "" {
			ch <- a
			delete(c.shots, a.ID)
		} else if a.Error == "" {
			c.latest = &a
		}
	case "error":
		c.noteLocked(m.Message)
		c.logs.add("tool", m.Message)
	}
}

// wakeLocked tells the document loop there is work. c.mu is held.
func (c *toolClient) wakeLocked() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// takeWork returns the pending edit, if any, and the pending creates, and
// forgets them.
func (c *toolClient) takeWork() (edit []byte, hasEdit bool, creates []toolCreate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	edit, hasEdit, creates = c.edit, c.hasEdit, c.creates
	c.edit, c.hasEdit, c.creates = nil, false, nil
	return edit, hasEdit, creates
}

// addNote adds a note for the next tool_state.
func (c *toolClient) addNote(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noteLocked(text)
}

// send encodes v and sends it.
func (c *toolClient) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if c.isClosed() {
		return errToolGone
	}
	if err := c.conn.Send(data); err != nil {
		c.markClosed()
		return errToolGone
	}
	return nil
}

// await waits until cond (called with c.mu held) is true. It fails when the
// connection ends first, or after d.
func (c *toolClient) await(ctx context.Context, d time.Duration, what string, cond func() bool) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		c.mu.Lock()
		if cond() {
			c.mu.Unlock()
			return nil
		}
		closed, ch := c.closed, c.changed
		c.mu.Unlock()
		if closed {
			return errToolGone
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return fmt.Errorf("the tool did not answer %s within %v (it may be hung or busy; read_logs shows its output)", what, d)
		}
	}
}

// waitReady waits for the tool's ready message and checks its version.
func (c *toolClient) waitReady(ctx context.Context, d time.Duration, wantVersion int) error {
	if err := c.await(ctx, d, "its first message", func() bool { return c.ready }); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.version != wantVersion {
		return fmt.Errorf("the tool speaks protocol version %d, this server version %d: use the wpix-editor of the same engine version", c.version, wantVersion)
	}
	return nil
}

// sendDocument sends the document's text. A tool that wants it
// ([toolInfo.Document]) loads it and then sends its state.
func (c *toolClient) sendDocument(text []byte) error {
	return c.send(map[string]string{"type": "document", "text": string(text)})
}

// set sends a value with a request ID and waits for the result of that ID,
// which the shell sends before the state that shows the accepted value
// (doc/design/tool-protocol.md#set). A rejected value is the result's error,
// so another error the tool reports at the same time is not taken for it.
// The state is the first one after the result: an earlier one may still
// belong to the request before, such as a refused set, which does not wait
// for its state.
func (c *toolClient) set(ctx context.Context, id string, value json.RawMessage) (json.RawMessage, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.mu.Lock()
	c.idN++
	req := fmt.Sprintf("mcp-%d", c.idN)
	c.mu.Unlock()
	if err := c.send(map[string]any{"type": "set", "id": id, "value": value, "request": req}); err != nil {
		return nil, err
	}
	var res toolResult
	err := c.await(ctx, toolSetTimeout, "the value", func() bool {
		r, ok := c.results[req]
		res = r
		delete(c.results, req)
		return ok
	})
	if err != nil {
		return nil, err
	}
	if res.Status != "succeeded" {
		return nil, errors.New(cmpOr(res.Error, "the tool refused the value"))
	}
	if err := c.await(ctx, toolSetTimeout, "the value", func() bool { return c.stateN > res.stateN }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state, nil
}

// invoke runs a command and returns its result, then gives the tool a moment
// to send the state the command changed. A failed result is returned as is,
// not as an error.
func (c *toolClient) invoke(ctx context.Context, command string, args json.RawMessage) (toolResult, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.mu.Lock()
	c.idN++
	id := fmt.Sprintf("mcp-%d", c.idN)
	n := c.stateN
	c.mu.Unlock()
	if err := c.send(map[string]any{"type": "invoke", "id": id, "command": command, "arguments": args}); err != nil {
		return toolResult{}, err
	}
	var res toolResult
	err := c.await(ctx, toolInvokeTimeout, "the command", func() bool {
		r, ok := c.results[id]
		res = r
		delete(c.results, id)
		return ok
	})
	if err != nil {
		return toolResult{}, err
	}
	// A command that changes nothing sends no state: that is not an error.
	wctx, cancel := context.WithTimeout(ctx, toolStateWait)
	defer cancel()
	_ = c.await(wctx, toolStateWait, "the state", func() bool { return c.stateN > n })
	return res, nil
}

// snapshot is what tool_state reports: the tool's own description, its last
// state and the notes since the last call, which it clears.
func (c *toolClient) snapshot() (info toolInfo, state json.RawMessage, notes []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	info, state, notes = c.info, c.state, c.notes
	c.notes = nil
	return info, state, notes
}

// peek is snapshot without clearing the notes.
func (c *toolClient) peek() (info toolInfo, state json.RawMessage, notes []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info, c.state, slices.Clone(c.notes)
}

// screenshot asks the tool for a capture and waits for the answer with the
// request's id.
func (c *toolClient) screenshot(ctx context.Context, shot shotArgs) (shotAnswer, error) {
	c.mu.Lock()
	c.idN++
	id := fmt.Sprintf("mcp-%d", c.idN)
	ch := make(chan shotAnswer, 1)
	c.shots[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.shots, id)
		c.mu.Unlock()
	}()
	req := map[string]any{"type": "screenshot", "id": id, "target": shot.Target, "scale": shot.Scale, "keepAlpha": shot.KeepAlpha, "maxSize": shot.MaxSize}
	if err := c.send(req); err != nil {
		return shotAnswer{}, err
	}
	timer := time.NewTimer(shotTimeout)
	defer timer.Stop()
	select {
	case a := <-ch:
		if a.Error != "" {
			return a, errors.New(a.Error)
		}
		return a, nil
	case <-ctx.Done():
		return shotAnswer{}, ctx.Err()
	case <-c.closedCh:
		return shotAnswer{}, errToolGone
	case <-timer.C:
		return shotAnswer{}, fmt.Errorf("the tool did not answer the screenshot within %v (an older engine draws nothing without a window)", shotTimeout)
	}
}

// close closes the connection.
func (c *toolClient) close() {
	c.conn.Close()
	c.markClosed()
}

// readLoop gives every line of r to the client until r ends, then marks the
// client closed.
func (c *toolClient) readLoop(r *bufio.Reader) {
	defer c.markClosed()
	for {
		line, err := readLine(r)
		if len(line) > 0 {
			c.handle(line)
		}
		if err != nil {
			return
		}
	}
}
