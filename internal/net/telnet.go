package net

import (
	"bytes"
	"goMud/internal/game"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sirupsen/logrus"
)

type TelnetState int

const (
	SendDataState TelnetState = iota
	ProcessCommandState
	ProcessOptionState
	SubNegotiationState
	SubNegotiationIACState
)

const (
	maxLineBytes = 8192
	maxGMCPBytes = 65536
)

type Telnet struct {
	conn_command   chan ConnectionCommand
	conn_read      chan ConnectionRead
	state          TelnetState
	buffer         []byte
	commandBuffer  []byte
	subNegBuffer   []byte
	subNegOverflow bool
	line_handler   chan string
	line_sender    chan string
	gmcpIn         chan game.GMCPMessage
	gmcpOut        chan game.GMCPMessage
	gmcpEnabled    atomic.Bool
	onClose        func()
	done           chan struct{}
	closeOnce      sync.Once
}

type TelnetCommandByte byte

const (
	SubNegotiationEnd  TelnetCommandByte = 240
	NoOperation        TelnetCommandByte = 241
	SubNegotiation     TelnetCommandByte = 250
	Will               TelnetCommandByte = 251
	Wont               TelnetCommandByte = 252
	Do                 TelnetCommandByte = 253
	Dont               TelnetCommandByte = 254
	InterpretAsCommand TelnetCommandByte = 255
)

type TelnetOptionByte byte

const (
	Echo  TelnetOptionByte = 1
	MCCP2 TelnetOptionByte = 86
	GMCP  TelnetOptionByte = 201
)

func NewTelnet(conn_command chan ConnectionCommand, conn_read chan ConnectionRead, line_handler chan string, line_sender chan string) *Telnet {
	return NewTelnetWithGMCP(conn_command, conn_read, line_handler, line_sender, nil, nil)
}

func NewTelnetWithGMCP(conn_command chan ConnectionCommand, conn_read chan ConnectionRead, line_handler chan string, line_sender chan string, gmcpIn chan game.GMCPMessage, gmcpOut chan game.GMCPMessage) *Telnet {
	return &Telnet{
		conn_command:  conn_command,
		conn_read:     conn_read,
		state:         SendDataState,
		buffer:        make([]byte, 0, 128),
		commandBuffer: make([]byte, 0, 8),
		subNegBuffer:  make([]byte, 0, 256),
		line_handler:  line_handler,
		line_sender:   line_sender,
		gmcpIn:        gmcpIn,
		gmcpOut:       gmcpOut,
		done:          make(chan struct{}),
	}
}

func (t *Telnet) SetOnClose(fn func()) {
	t.onClose = fn
}

func (t *Telnet) shutdown() {
	t.closeOnce.Do(func() {
		close(t.done)
		select {
		case t.conn_command <- ConnectionCommand{command: CloseConnection}:
		default:
		}
		if t.onClose != nil {
			t.onClose()
		}
	})
}

func (t *Telnet) sendCommand(cmd ConnectionCommand) {
	select {
	case <-t.done:
		return
	case t.conn_command <- cmd:
	default:
		// Drop if outbound queue is saturated to prevent stalling VM/handlers.
		logrus.Warn("Dropping outbound telnet command: send queue full")
	}
}

func (t *Telnet) HandleConnection() {
	// Queue initial negotiation BEFORE starting outbound line/GMCP pumps so WILL bytes precede banner.
	t.sendCommand(ConnectionCommand{
		command: SendData,
		data: []byte{
			byte(InterpretAsCommand), byte(Will), byte(MCCP2),
			byte(InterpretAsCommand), byte(Will), byte(GMCP),
		},
	})
	go t.handleAsyncRead()
	go t.handleLines()
	if t.gmcpOut != nil {
		go t.handleGMCPOut()
	}
}

func (t *Telnet) handleAsyncRead() {
	defer func() {
		t.shutdown()
		if t.line_handler != nil {
			close(t.line_handler)
		}
		if t.gmcpIn != nil {
			close(t.gmcpIn)
		}
	}()

	for {
		select {
		case <-t.done:
			return
		case read, ok := <-t.conn_read:
			if !ok {
				return
			}
			for _, b := range read.data {
				switch t.state {
				case SendDataState:
					switch b {
					case byte(InterpretAsCommand):
						t.state = ProcessCommandState
						t.commandBuffer = []byte{b}
					case 0, 13:
						// ignore null and carriage return
					case 10:
						t.handleLine(string(t.buffer))
						t.buffer = t.buffer[:0]
					default:
						if len(t.buffer) < maxLineBytes {
							t.buffer = append(t.buffer, b)
						}
					}
				case ProcessCommandState:
					switch b {
					case byte(Will), byte(Wont), byte(Do), byte(Dont):
						t.state = ProcessOptionState
						t.commandBuffer = append(t.commandBuffer, b)
					case byte(SubNegotiation):
						t.state = SubNegotiationState
						t.commandBuffer = append(t.commandBuffer, b)
						t.subNegBuffer = t.subNegBuffer[:0]
						t.subNegOverflow = false
					case byte(NoOperation):
						t.state = SendDataState
					case byte(InterpretAsCommand):
						t.state = SendDataState
						if len(t.buffer) < maxLineBytes {
							t.buffer = append(t.buffer, b)
						}
					default:
						t.state = SendDataState
					}
				case ProcessOptionState:
					t.state = SendDataState
					t.commandBuffer = append(t.commandBuffer, b)
					if len(t.commandBuffer) >= 3 {
						t.processOption(TelnetCommandByte(t.commandBuffer[1]), TelnetOptionByte(t.commandBuffer[2]))
					}
				case SubNegotiationState:
					if b == byte(InterpretAsCommand) {
						t.state = SubNegotiationIACState
					} else if len(t.subNegBuffer) < maxGMCPBytes {
						t.subNegBuffer = append(t.subNegBuffer, b)
					} else {
						t.subNegOverflow = true
					}
				case SubNegotiationIACState:
					switch b {
					case byte(SubNegotiationEnd):
						t.state = SendDataState
						if !t.subNegOverflow {
							t.handleSubNegotiation(t.subNegBuffer)
						}
						t.subNegBuffer = t.subNegBuffer[:0]
						t.subNegOverflow = false
					case byte(InterpretAsCommand):
						// Escaped 0xFF inside subnegotiation payload
						if len(t.subNegBuffer) < maxGMCPBytes {
							t.subNegBuffer = append(t.subNegBuffer, byte(InterpretAsCommand))
						} else {
							t.subNegOverflow = true
						}
						t.state = SubNegotiationState
					default:
						// RFC 855: stay inside subnegotiation until IAC SE
						t.state = SubNegotiationState
					}
				}
			}
		}
	}
}

func (t *Telnet) handleLine(s string) {
	if t.line_handler == nil {
		logrus.Debugf("No line handler set for telnet (%d bytes dropped)", len(s))
		return
	}
	select {
	case t.line_handler <- s:
	case <-t.done:
	}
}

func (t *Telnet) handleSubNegotiation(payload []byte) {
	if len(payload) < 1 || TelnetOptionByte(payload[0]) != GMCP {
		return
	}
	raw := strings.TrimSpace(string(payload[1:]))
	if raw == "" {
		return
	}
	pkg := raw
	var data []byte
	if idx := strings.IndexByte(raw, ' '); idx != -1 {
		pkg = strings.TrimSpace(raw[:idx])
		rest := strings.TrimSpace(raw[idx+1:])
		if rest != "" {
			data = []byte(rest)
		}
	}
	t.gmcpEnabled.Store(true)
	t.deliverGMCPIn(game.GMCPMessage{Package: pkg, Data: data})
}

func (t *Telnet) deliverGMCPIn(msg game.GMCPMessage) {
	if t.gmcpIn == nil {
		return
	}
	select {
	case t.gmcpIn <- msg:
	case <-t.done:
	default:
		logrus.Warn("Dropping inbound GMCP message: queue full")
	}
}

func (t *Telnet) processOption(commandByte TelnetCommandByte, optionByte TelnetOptionByte) {
	switch commandByte {
	case Do:
		switch optionByte {
		case MCCP2:
			// Atomically send IAC SB MCCP2 IAC SE and start zlib compression in a single command.
			t.sendCommand(ConnectionCommand{
				command: StartCompression,
				data: []byte{
					byte(InterpretAsCommand),
					byte(SubNegotiation),
					byte(MCCP2),
					byte(InterpretAsCommand),
					byte(SubNegotiationEnd),
				},
			})
		case GMCP:
			t.gmcpEnabled.Store(true)
			t.deliverGMCPIn(game.GMCPMessage{Control: game.GMCPControlEnable})
		}
	case Dont:
		switch optionByte {
		case MCCP2:
			t.sendCommand(ConnectionCommand{command: StopCompression})
		case GMCP:
			t.gmcpEnabled.Store(false)
			t.deliverGMCPIn(game.GMCPMessage{Control: game.GMCPControlDisable})
		}
	}
}

func formatGMCPFrame(pkg string, data []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(pkg) + len(data) + 6)
	out.WriteByte(byte(InterpretAsCommand))
	out.WriteByte(byte(SubNegotiation))
	out.WriteByte(byte(GMCP))
	for i := 0; i < len(pkg); i++ {
		b := pkg[i]
		out.WriteByte(b)
		if b == byte(InterpretAsCommand) {
			out.WriteByte(byte(InterpretAsCommand))
		}
	}
	if len(data) > 0 {
		out.WriteByte(' ')
		for _, b := range data {
			out.WriteByte(b)
			if b == byte(InterpretAsCommand) {
				out.WriteByte(byte(InterpretAsCommand))
			}
		}
	}
	out.WriteByte(byte(InterpretAsCommand))
	out.WriteByte(byte(SubNegotiationEnd))
	return out.Bytes()
}

func (t *Telnet) SendGMCP(msg game.GMCPMessage) {
	if !t.gmcpEnabled.Load() || msg.Package == "" {
		return
	}
	t.sendCommand(ConnectionCommand{
		command: SendData,
		data:    formatGMCPFrame(msg.Package, msg.Data),
	})
}

func (t *Telnet) handleGMCPOut() {
	for {
		select {
		case <-t.done:
			return
		case msg, ok := <-t.gmcpOut:
			if !ok {
				return
			}
			switch msg.Control {
			case game.GMCPControlEchoOff:
				// RFC 857: server offers to echo -> client suppresses local echo & omits password from logs.
				t.sendCommand(ConnectionCommand{
					command: SendData,
					data:    []byte{byte(InterpretAsCommand), byte(Will), byte(Echo)},
				})
				continue
			case game.GMCPControlEchoOn:
				// Restore normal client local echo after password entry.
				t.sendCommand(ConnectionCommand{
					command: SendData,
					data:    []byte{byte(InterpretAsCommand), byte(Wont), byte(Echo)},
				})
				continue
			}
			t.SendGMCP(msg)
		}
	}
}

func formatTelnetOutput(line string) []byte {
	normalized := strings.ReplaceAll(line, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\n", "\r\n")
	if !strings.HasSuffix(normalized, "\r\n") {
		normalized += "\r\n"
	}
	raw := []byte(normalized)
	if bytes.IndexByte(raw, byte(InterpretAsCommand)) < 0 {
		return raw
	}
	var out bytes.Buffer
	out.Grow(len(raw) + 4)
	for _, b := range raw {
		out.WriteByte(b)
		if b == byte(InterpretAsCommand) {
			out.WriteByte(byte(InterpretAsCommand))
		}
	}
	return out.Bytes()
}

func (t *Telnet) SendLine(line string) {
	t.sendCommand(ConnectionCommand{
		command: SendData,
		data:    formatTelnetOutput(line),
	})
}

func (t *Telnet) handleLines() {
	defer t.shutdown()
	for {
		select {
		case <-t.done:
			return
		case line, ok := <-t.line_sender:
			if !ok {
				return
			}
			t.SendLine(line)
		}
	}
}
