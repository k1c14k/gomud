package main

import (
	"flag"
	"goMud/internal/config"
	"goMud/internal/net"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
)

func main() {
	configPath := flag.String("config", "mud.yaml", "Path to the config file")
	host := flag.String("host", "", "Server host address (e.g., 0.0.0.0)")
	port := flag.Int("port", 0, "Server port (e.g., 2323)")
	mudlib := flag.String("mudlib", "", "Path to the mudlib directory")
	dataPath := flag.String("data", "", "Path to the persistent data directory")
	flag.Parse()

	config.SetOverrides(host, port, mudlib)
	config.SetDataOverride(dataPath)
	config.SetConfigPath(*configPath)

	s := net.NewServer()
	if err := s.Listen(); err != nil {
		logrus.Error("Error listening:", err)
		os.Exit(1)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		logrus.Info("Shutting down server...")
		s.Stop()
	}()

	s.Serve()
}
