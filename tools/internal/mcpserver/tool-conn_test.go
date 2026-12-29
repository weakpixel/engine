package mcpserver

import (
	"encoding/json"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// lateStateTool is a connection to a tool that answers a set with the state of
// an earlier request, then the result of the set, and a second later its state.
type lateStateTool struct{ client *toolClient }

func (c *lateStateTool) Send(msg []byte) error {
	var set struct {
		Request string `json:"request"`
	}
	if err := json.Unmarshal(msg, &set); err != nil {
		return err
	}
	c.client.handle([]byte(`{"type":"state","state":"earlier"}`))
	c.client.handle(fmt.Appendf(nil, `{"type":"result","id":%q,"status":"succeeded"}`, set.Request))
	go func() {
		time.Sleep(time.Second)
		c.client.handle([]byte(`{"type":"state","state":"own"}`))
	}()
	return nil
}

func (c *lateStateTool) Close() error { return nil }

// TestToolSetIgnoresEarlierState checks that set returns the state after its
// result, not a late one of the request before.
func TestToolSetIgnoresEarlierState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := &lateStateTool{}
		conn.client = newToolClient(conn, newLogRing())
		state, err := conn.client.set(t.Context(), "speed", json.RawMessage(`4`))
		if err != nil {
			t.Fatal(err)
		}
		if string(state) != `"own"` {
			t.Errorf("set returned the state %s, want \"own\"", state)
		}
	})
}
