package net

import (
	"bufio"
	stdnet "net"
	"strings"
	"testing"
	"time"
)

func TestTelnetSubnegotiationRecoveryAndUTF8(t *testing.T) {
	echoDone := make(chan struct{})
	srv := NewServerWithHandler("127.0.0.1:0", func(in chan string, out chan string) error {
		go func() {
			defer close(echoDone)
			for line := range in {
				out <- "ECHO: " + line
			}
		}()
		return nil
	})
	if err := srv.Listen(); err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer srv.Stop()
	go srv.Serve()

	conn, err := stdnet.DialTimeout("tcp", srv.Addr(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	// Send IAC SB TTYPE(24) 0 "xterm" IAC SE followed by a Polish UTF-8 line.
	payload := []byte{
		byte(InterpretAsCommand), byte(SubNegotiation), 24, 0, 'x', 't', 'e', 'r', 'm',
		byte(InterpretAsCommand), byte(SubNegotiationEnd),
	}
	payload = append(payload, []byte("spojrz żółta flara\r\n")...)
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	reader := bufio.NewReader(conn)
	// Skip initial IAC WILL MCCP2 (3 bytes) if present before reading line.
	var line string
	for i := 0; i < 3; i++ {
		raw, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		// Strip leading telnet negotiation bytes (IAC WILL MCCP2).
		idx := strings.Index(raw, "ECHO: ")
		if idx >= 0 {
			line = strings.TrimSpace(raw[idx:])
			break
		}
	}
	want := "ECHO: spojrz żółta flara"
	if line != want {
		t.Fatalf("got %q, want %q", line, want)
	}

	// Closing client connection must terminate handler cleanly (no goroutine leak).
	_ = conn.Close()
	select {
	case <-echoDone:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not exit after client disconnect")
	}
}
