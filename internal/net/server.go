package net

import (
	"errors"
	"fmt"
	"goMud/internal/config"
	"goMud/internal/game"
	"goMud/internal/vm"
	"net"
	"os"
	"sync"

	"github.com/sirupsen/logrus"
)

type Server struct {
	listener      net.Listener
	address       string
	stopOnce      sync.Once
	stopped       chan struct{}
	connsMu       sync.Mutex
	conns         map[*Connection]struct{}
	onConnect     func(in chan string, out chan string) error
	onConnectGMCP func(in chan string, out chan string, gmcpIn chan game.GMCPMessage, gmcpOut chan game.GMCPMessage) error
}

func NewServer() *Server {
	myConfig := config.GetConfig()
	address := fmt.Sprintf("%s:%d", myConfig.ServerConfig.Host, myConfig.ServerConfig.Port)
	return &Server{
		address: address,
		stopped: make(chan struct{}),
		conns:   make(map[*Connection]struct{}),
		onConnectGMCP: func(in chan string, out chan string, gmcpIn chan game.GMCPMessage, gmcpOut chan game.GMCPMessage) error {
			_, err := game.NewHandlerWithGMCP(in, out, gmcpIn, gmcpOut)
			return err
		},
	}
}

func NewServerWithHandler(address string, onConnect func(in chan string, out chan string) error) *Server {
	return &Server{
		address:   address,
		stopped:   make(chan struct{}),
		conns:     make(map[*Connection]struct{}),
		onConnect: onConnect,
	}
}

func (s *Server) trackConn(c *Connection) {
	s.connsMu.Lock()
	if s.conns == nil {
		s.conns = make(map[*Connection]struct{})
	}
	s.conns[c] = struct{}{}
	s.connsMu.Unlock()
	c.SetOnClose(func() {
		s.connsMu.Lock()
		delete(s.conns, c)
		s.connsMu.Unlock()
	})
}

func (s *Server) Listen() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return err
	}
	s.listener = listener
	logrus.Infof("Server listening on %s", listener.Addr().String())
	return nil
}

func (s *Server) Addr() string {
	if s.listener == nil {
		return s.address
	}
	return s.listener.Addr().String()
}

func (s *Server) Serve() {
	virtualMachine := vm.GetVirtualMachine()
	virtualMachine.StartOnce()

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.stopped:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			logrus.Error("Error accepting:", err)
			continue
		}

		connectionChannel := make(chan ConnectionCommand, 256)
		readChannel := make(chan ConnectionRead, 64)

		tConnection := NewConnection(conn, connectionChannel, readChannel)
		lineHandlerChannel := make(chan string, 64)
		lineSenderChannel := make(chan string, 256)

		var tTelnet *Telnet
		var handlerErr error
		if s.onConnectGMCP != nil {
			gmcpIn := make(chan game.GMCPMessage, 64)
			gmcpOut := make(chan game.GMCPMessage, 128)
			tTelnet = NewTelnetWithGMCP(connectionChannel, readChannel, lineHandlerChannel, lineSenderChannel, gmcpIn, gmcpOut)
			handlerErr = s.onConnectGMCP(lineHandlerChannel, lineSenderChannel, gmcpIn, gmcpOut)
		} else {
			tTelnet = NewTelnet(connectionChannel, readChannel, lineHandlerChannel, lineSenderChannel)
			handlerErr = s.onConnect(lineHandlerChannel, lineSenderChannel)
		}
		if handlerErr != nil {
			logrus.Errorf("Skipping connection: failed to initialize game handler: %v", handlerErr)
			if closeErr := conn.Close(); closeErr != nil {
				logrus.Error("Error closing connection:", closeErr)
			}
			continue
		}

		tTelnet.SetOnClose(tConnection.Close)
		s.trackConn(tConnection)
		go tConnection.HandleConnection()
		go tTelnet.HandleConnection()
	}
}

func (s *Server) Start() {
	if err := s.Listen(); err != nil {
		logrus.Error("Error listening:", err)
		os.Exit(1)
	}
	s.Serve()
}

func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopped)
		if s.listener != nil {
			_ = s.listener.Close()
		}
		s.connsMu.Lock()
		active := make([]*Connection, 0, len(s.conns))
		for c := range s.conns {
			active = append(active, c)
		}
		s.connsMu.Unlock()
		for _, c := range active {
			c.Close()
		}
	})
}
