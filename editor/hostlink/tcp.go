package hostlink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Environment variables a native host sets to connect a game or tool to
// itself (see [Dial]). They are read on every platform except the browser,
// where the page's script is the host. The variables that name the stage,
// the first file and headless mode are above.
const (
	// EnvBridge is the address (host:port) of the host's listener.
	EnvBridge = "WPIX_BRIDGE"
	// EnvBridgeToken is the secret the game or tool sends as the first line.
	EnvBridgeToken = "WPIX_BRIDGE_TOKEN"
)

// maxLine caps one message line, a document included.
const maxLine = 64 << 20

// writeTimeout bounds one message write, so a host that stopped reading
// ends the game instead of blocking its tick forever.
const writeTimeout = 10 * time.Second

// Conn is the transport of a game or tool connected to a native host over
// TCP. It implements [Transport]. All methods are safe for concurrent use.
type Conn struct {
	conn net.Conn
	mu   sync.Mutex // one write at a time
	gone atomic.Bool
}

// Dial connects to a host listening on the TCP address addr
// ("127.0.0.1:port"). The protocol is the same as in the browser; only the
// transport differs: once the connection is open the client sends token and
// a newline, then both sides exchange one JSON message per line (a JSON text
// never holds a raw newline). receive gets every line the host sends, on
// another goroutine, without its line end; it must not block for long.
// When the host closes the connection, or a write fails, [Conn.Gone]
// reports true, so a game started by a host ends with it.
func Dial(addr, token string, receive func(msg []byte)) (*Conn, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("hostlink: connect to the host: %w", err)
	}
	c := &Conn{conn: conn}
	if _, err := io.WriteString(conn, token+"\n"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("hostlink: send the token: %w", err)
	}
	go c.read(receive)
	return c, nil
}

// Send writes msg and a newline. A failed write marks the host gone.
func (c *Conn) Send(msg []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	buf := make([]byte, 0, len(msg)+1)
	buf = append(append(buf, msg...), '\n')
	if _, err := c.conn.Write(buf); err != nil {
		c.gone.Store(true)
	}
}

// Gone reports whether the host closed the connection or a write failed.
func (c *Conn) Gone() bool { return c.gone.Load() }

// Close closes the connection.
func (c *Conn) Close() error { return c.conn.Close() }

// read passes every line the host sends to receive until the connection
// ends.
func (c *Conn) read(receive func([]byte)) {
	defer c.gone.Store(true)
	r := bufio.NewReaderSize(c.conn, 64<<10)
	for {
		line, err := ReadLine(r)
		if len(line) > 0 {
			receive(line)
		}
		if err != nil {
			return
		}
	}
}

// ReadLine reads one message line from r without its line end, joining the
// pieces of a line longer than the reader's buffer. It fails when the line
// is over 64 MiB. The last line of a stream that ends without a newline is
// returned together with io.EOF.
func ReadLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxLine {
			return nil, errors.New("hostlink: message line is too long")
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return bytes.TrimRight(line, "\r\n"), err
	}
}
