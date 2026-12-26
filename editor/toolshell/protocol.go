package toolshell

import (
	"encoding/json"
	"slices"
	"sync"
)

// The tool protocol is JSON objects with a "type", over the same page
// transport as the level editor (hostlink.Version is sent in ready). See
// doc/design/tool-protocol.md for the messages.

// Transport sends one message to the host. It is called on the game
// goroutine. It is the same shape as hostlink.Transport,
// which hostlink.ConnectPage returns.
type Transport interface {
	Send(msg []byte)
}

// goner is the optional part of a [Transport] that knows the host has gone:
// a connection to a native host reports it when the host closed it. The
// shell then quits the engine, since nobody is left to use the tool, as the
// level editor's bridge does. The page transport is never gone.
type goner interface {
	Gone() bool
}

// Inbox queues the messages from the host until the next tick. It is safe
// for concurrent use: a JavaScript callback pushes, the shell drains on the
// game goroutine.
type Inbox struct {
	mu   sync.Mutex
	msgs [][]byte
}

// Push queues one message. It copies msg.
func (b *Inbox) Push(msg []byte) {
	b.mu.Lock()
	b.msgs = append(b.msgs, slices.Clone(msg))
	b.mu.Unlock()
}

// drain returns the queued messages, oldest first, and empties the queue.
func (b *Inbox) drain() [][]byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	msgs := b.msgs
	b.msgs = nil
	return msgs
}

// Tool to host.
type (
	// readyMsg is sent on the first tick. Document says the tool wants the
	// file's text (the host answers with a document message).
	readyMsg struct {
		Type         string   `json:"type"`
		Version      int      `json:"version"`
		Tool         string   `json:"tool"`
		Path         string   `json:"path"`
		Document     bool     `json:"document"`
		Capabilities []string `json:"capabilities"`
		State        State    `json:"state"`
	}
	// stateMsg is sent when the state changed.
	stateMsg struct {
		Type  string `json:"type"`
		State State  `json:"state"`
	}
	// resultMsg answers one invoke, or a set that carries a request ID.
	// Status is "succeeded" or "failed".
	resultMsg struct {
		Type   string          `json:"type"`
		ID     string          `json:"id"`
		Status string          `json:"status"`
		Value  json.RawMessage `json:"value,omitempty"`
		Error  string          `json:"error,omitempty"`
		Code   string          `json:"code,omitempty"`
	}
	// editMsg replaces the document with Text.
	editMsg struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	// createMsg asks the host to write a new document and the files it
	// names, and to open the new document in the tool. The paths are asset
	// keys; the file data is base64 in the JSON.
	createMsg struct {
		Type  string          `json:"type"`
		Path  string          `json:"path"`
		Text  string          `json:"text"`
		Files []createFileMsg `json:"files,omitempty"`
	}
	createFileMsg struct {
		Path string `json:"path"`
		Data []byte `json:"data"`
	}
	// openMsg asks the host to open the file at asset key Path (a request:
	// the host decides how). It is the reverse of the host's open message.
	openMsg struct {
		Type string `json:"type"`
		Path string `json:"path"`
	}
	// errorMsg reports a failure.
	errorMsg struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
)

// inbound is any host-to-tool message; the type says which fields are set.
// ID is the control of a set and the request of an invoke. Fields the shell
// does not know are ignored.
type inbound struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Value json.RawMessage `json:"value"`
	// Request is the optional request ID of a set: the shell then also
	// answers it with a result of that ID.
	Request   string          `json:"request"`
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments"`
	Paths     []string        `json:"paths"`
	Path      string          `json:"path"`
}

// send marshals msg and sends it. A nil transport drops it.
func send(t Transport, msg any) {
	if t == nil {
		return
	}
	data, err := json.Marshal(msg)
	if err != nil {
		panic("toolshell: " + err.Error())
	}
	t.Send(data)
}
