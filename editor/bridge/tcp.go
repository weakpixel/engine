package bridge

import (
	"io"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/hostlink"
)

// DialHost connects to a host listening on the TCP address addr
// ("127.0.0.1:port") and returns a bridge to it. The protocol is the same as
// in the browser; only the transport differs: once the connection is open
// the game sends token and a newline, then both sides exchange one JSON
// message per line (a JSON text never holds a raw newline). When the host
// closes the connection the bridge quits the engine at its next tick, so a
// game started by a host ends with it.
func DialHost(addr, token string, cfg editor.Config) (*Bridge, error) {
	b := New(cfg, nil)
	c, err := hostlink.Dial(addr, token, b.Receive)
	if err != nil {
		return nil, err
	}
	b.t, b.conn = c, c
	return b, nil
}

// Close closes the connection to the host, if the bridge has one.
func (b *Bridge) Close() error {
	if c, ok := b.t.(io.Closer); ok {
		return c.Close()
	}
	return nil
}
