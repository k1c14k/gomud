package main

import (
	"flag"
	"goMud/internal/config"
	"goMud/internal/game"
	"goMud/internal/net"
	"goMud/internal/vm"
	"os"
	"os/signal"
	"path/filepath"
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

	explicitConfig := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			explicitConfig = true
		}
	})

	config.SetOverrides(host, port, mudlib)
	config.SetDataOverride(dataPath)
	config.SetConfigPath(*configPath)

	if err := config.ValidateConfigFile(explicitConfig); err != nil {
		logrus.Errorf("Invalid configuration (%s): %v", *configPath, err)
		os.Exit(1)
	}

	// Eagerly initialize World before accepting TCP connections when world.gms exists.
	cfg := config.GetConfig()
	if _, err := os.Stat(filepath.Join(cfg.MudlibConfig.MudlibPath, "world.gms")); err == nil {
		if _, err := game.GetWorld(); err != nil {
			logrus.Errorf("Failed to initialize mudlib world: %v", err)
			os.Exit(1)
		}
	}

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
		game.ShutdownGlobalWorld()
		vm.GetVirtualMachine().Stop()
	}()

	s.Serve()
}
