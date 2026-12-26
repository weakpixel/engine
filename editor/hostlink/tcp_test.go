package hostlink

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

func TestReadLineLong(t *testing.T) {
	long := strings.Repeat("x", 200<<10)
	r := bufio.NewReaderSize(strings.NewReader(long+"\r\nrest"), 4096)
	if line, err := ReadLine(r); err != nil || string(line) != long {
		t.Fatalf("long line: %d bytes, %v", len(line), err)
	}
	if line, err := ReadLine(r); err == nil || string(line) != "rest" {
		t.Fatalf("last line %q, %v", line, err)
	}
}

func TestDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 4)
	c, err := Dial(ln.Addr().String(), "s3cret", func(m []byte) { got <- string(m) })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	r := bufio.NewReader(peer)

	if line, err := ReadLine(r); err != nil || string(line) != "s3cret" {
		t.Fatalf("token line %q, %v", line, err)
	}
	c.Send([]byte(`{"type":"ready"}`))
	if line, err := ReadLine(r); err != nil || string(line) != `{"type":"ready"}` {
		t.Fatalf("message %q, %v", line, err)
	}
	peer.Write([]byte("{\"type\":\"set\"}\n"))
	select {
	case m := <-got:
		if m != `{"type":"set"}` {
			t.Errorf("received %q", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no message from the host")
	}
	if c.Gone() {
		t.Error("Gone before the host closed")
	}
	peer.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !c.Gone() {
		if time.Now().After(deadline) {
			t.Fatal("Gone stayed false after the host closed")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDialRefused(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	if _, err := Dial(addr, "t", func([]byte) {}); err == nil || !strings.Contains(err.Error(), "hostlink: connect") {
		t.Errorf("Dial = %v, want a connect error", err)
	}
}
