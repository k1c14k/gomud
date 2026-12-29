package net

import (
	"bytes"
	"goMud/internal/game"
	"testing"
	"time"
)

func TestTelnetGMCPNegotiationInboundAndOutboundFrames(t *testing.T) {
	connCmd := make(chan ConnectionCommand, 32)
	connRead := make(chan ConnectionRead, 32)
	lineIn := make(chan string, 16)
	lineOut := make(chan string, 16)
	gmcpIn := make(chan game.GMCPMessage, 16)
	gmcpOut := make(chan game.GMCPMessage, 16)

	tn := NewTelnetWithGMCP(connCmd, connRead, lineIn, lineOut, gmcpIn, gmcpOut)
	tn.HandleConnection()
	defer close(connRead)

	// 1. Server must advertise IAC WILL GMCP (201) on connect
	select {
	case cmd := <-connCmd:
		wantWill := []byte{byte(InterpretAsCommand), byte(Will), byte(GMCP)}
		if !bytes.Contains(cmd.data, wantWill) {
			t.Fatalf("initial telnet negotiation did not contain IAC WILL GMCP: %x", cmd.data)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for initial telnet negotiation")
	}

	// 2. Before client accepts IAC DO GMCP, outbound GMCP must be dropped silently
	gmcpOut <- game.GMCPMessage{Package: "Room.Info", Data: []byte(`{"num":1}`)}
	select {
	case unexpected := <-connCmd:
		t.Fatalf("expected no GMCP frame before IAC DO GMCP, got %x", unexpected.data)
	case <-time.After(40 * time.Millisecond):
	}

	// 3. Client sends IAC DO GMCP + Core.Hello subnegotiation + Core.Supports.Set (including escaped 0xFF test)
	var clientPayload []byte
	clientPayload = append(clientPayload, byte(InterpretAsCommand), byte(Do), byte(GMCP))
	clientPayload = append(clientPayload, byte(InterpretAsCommand), byte(SubNegotiation), byte(GMCP))
	clientPayload = append(clientPayload, []byte(`Core.Hello {"client":"Mudlet","version":"4.17"}`)...)
	clientPayload = append(clientPayload, byte(InterpretAsCommand), byte(SubNegotiationEnd))
	clientPayload = append(clientPayload, byte(InterpretAsCommand), byte(SubNegotiation), byte(GMCP))
	clientPayload = append(clientPayload, []byte(`Core.Supports.Set ["Core 1","Char 1","Room 1"]`)...)
	clientPayload = append(clientPayload, byte(InterpretAsCommand), byte(SubNegotiationEnd))
	clientPayload = append(clientPayload, []byte("spojrz\r\n")...)

	connRead <- ConnectionRead{length: len(clientPayload), data: clientPayload}

	// Expect GMCPControlEnable, Core.Hello, Core.Supports.Set on gmcpIn AND "spojrz" cleanly on lineIn
	gotEnable := <-gmcpIn
	if gotEnable.Control != game.GMCPControlEnable {
		t.Fatalf("expected GMCPControlEnable, got %+v", gotEnable)
	}
	gotHello := <-gmcpIn
	if gotHello.Package != "Core.Hello" || string(gotHello.Data) != `{"client":"Mudlet","version":"4.17"}` {
		t.Fatalf("unexpected Core.Hello: %+v", gotHello)
	}
	gotSupp := <-gmcpIn
	if gotSupp.Package != "Core.Supports.Set" || string(gotSupp.Data) != `["Core 1","Char 1","Room 1"]` {
		t.Fatalf("unexpected Core.Supports.Set: %+v", gotSupp)
	}
	gotLine := <-lineIn
	if gotLine != "spojrz" {
		t.Fatalf("expected clean text line 'spojrz' after GMCP frames, got %q", gotLine)
	}

	// 4. Outbound GMCP frame must now be emitted as IAC SB 201 <pkg> <json> IAC SE with 0xFF escaped
	gmcpOut <- game.GMCPMessage{Package: "Room.Info", Data: []byte(`{"num":42}`)}
	select {
	case outCmd := <-connCmd:
		want := append([]byte{byte(InterpretAsCommand), byte(SubNegotiation), byte(GMCP)}, []byte(`Room.Info {"num":42}`)...)
		want = append(want, byte(InterpretAsCommand), byte(SubNegotiationEnd))
		if !bytes.Equal(outCmd.data, want) {
			t.Fatalf("outbound GMCP frame mismatch:\n got: %x\nwant: %x", outCmd.data, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for outbound GMCP frame")
	}

	// 5. Verify formatGMCPFrame escapes 0xFF bytes inside payload
	escaped := formatGMCPFrame("Test.Bin", []byte{0x41, 0xFF, 0x42})
	if !bytes.Contains(escaped, []byte{0x41, 0xFF, 0xFF, 0x42}) {
		t.Fatalf("formatGMCPFrame failed to escape 0xFF: %x", escaped)
	}
}

func TestTelnetEchoMaskingWithoutGMCP(t *testing.T) {
	connCmd := make(chan ConnectionCommand, 16)
	connRead := make(chan ConnectionRead, 16)
	lineIn := make(chan string, 8)
	lineOut := make(chan string, 8)
	gmcpIn := make(chan game.GMCPMessage, 8)
	gmcpOut := make(chan game.GMCPMessage, 8)

	tn := NewTelnetWithGMCP(connCmd, connRead, lineIn, lineOut, gmcpIn, gmcpOut)
	tn.HandleConnection()
	defer close(connRead)

	// Drain initial WILL MCCP2 / WILL GMCP
	<-connCmd

	// Even without GMCP negotiated, EchoOff/EchoOn must emit RFC 857 IAC WILL/WONT ECHO
	gmcpOut <- game.GMCPMessage{Control: game.GMCPControlEchoOff}
	select {
	case cmd := <-connCmd:
		want := []byte{byte(InterpretAsCommand), byte(Will), byte(Echo)}
		if !bytes.Equal(cmd.data, want) {
			t.Fatalf("expected IAC WILL ECHO (%x), got %x", want, cmd.data)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for IAC WILL ECHO")
	}

	gmcpOut <- game.GMCPMessage{Control: game.GMCPControlEchoOn}
	select {
	case cmd := <-connCmd:
		want := []byte{byte(InterpretAsCommand), byte(Wont), byte(Echo)}
		if !bytes.Equal(cmd.data, want) {
			t.Fatalf("expected IAC WONT ECHO (%x), got %x", want, cmd.data)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for IAC WONT ECHO")
	}
}
