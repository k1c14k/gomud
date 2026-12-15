package net

import (
	"fmt"
	"goMud/internal/config"
	"goMud/internal/game"
	"goMud/internal/vm"
	"net"
	"os"

	"github.com/sirupsen/logrus"
)

type Server struct {
	listener net.Listener
	address  string
}

func NewServer() *Server {
	var myConfig = config.GetConfig()
	address := fmt.Sprintf("%s:%d", myConfig.ServerConfig.Host, myConfig.ServerConfig.Port)
	return &Server{address: address}
}

func (s *Server) Start() {
	listener, err := net.Listen("tcp", s.address)
	s.listener = listener

	if err != nil {
		logrus.Error("Error listening:", err)
		os.Exit(1)
	}

	myConfig := config.GetConfig()
	logrus.Infof("Server listening on port %d\n", myConfig.ServerConfig.Port)
	virtialMachine := vm.GetVirtualMachine()
	go virtialMachine.Run()

	for {
		conn, err := listener.Accept()
		if err != nil {
			logrus.Error("Error accepting:", err)
			continue
		}

		connectionChannel := make(chan ConnectionCommand)
		readChannel := make(chan ConnectionRead)

		tConnection := NewConnection(conn, connectionChannel, readChannel)
		lineHandlerChannel := make(chan string)
		lineSenderChannel := make(chan string)
		tTelnet := NewTelnet(connectionChannel, readChannel, lineHandlerChannel, lineSenderChannel)

		if _, err := game.NewHandler(lineHandlerChannel, lineSenderChannel); err != nil {
			logrus.Errorf("Skipping connection: failed to initialize game handler: %v", err)
			if closeErr := conn.Close(); closeErr != nil {
				logrus.Error("Error closing connection:", closeErr)
			}
			continue
		}

		go tConnection.HandleConnection()
		go tTelnet.HandleConnection()
	}
}
