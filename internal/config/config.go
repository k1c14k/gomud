package config

import (
	"os"
	"sync"

	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type MudlibConfig struct {
	MudlibPath           string `yaml:"mudlib_path"`
	StartingRoom         string `yaml:"starting_room"`
	ResetIntervalSeconds int    `yaml:"reset_interval_seconds"`
}

type DataConfig struct {
	DataPath string `yaml:"data_path"`
}

type Config struct {
	ServerConfig ServerConfig `yaml:"server_config"`
	MudlibConfig MudlibConfig `yaml:"mudlib_config"`
	DataConfig   DataConfig   `yaml:"data_config"`
}

var defaultConfig = Config{
	ServerConfig: ServerConfig{
		Host: "0.0.0.0",
		Port: 2323,
	},
	MudlibConfig: MudlibConfig{
		MudlibPath:           "mudlib/",
		StartingRoom:         "",
		ResetIntervalSeconds: 900,
	},
	DataConfig: DataConfig{
		DataPath: "data/",
	},
}

func loadConfigFromYamlString(yamlString string) *Config {
	cfg := defaultConfig

	err := yaml.Unmarshal([]byte(yamlString), &cfg)
	if err != nil {
		logrus.Debug("Error unmarshalling yaml:", err)
	}

	return &cfg
}

var (
	configMu   sync.Mutex
	config     *Config = nil
	configPath *string = nil
)

func SetConfigPath(path string) {
	configMu.Lock()
	defer configMu.Unlock()
	configPath = &path
	config = nil
}

func loadConfig() *Config {
	if configPath == nil {
		cfg := defaultConfig
		applyOverrides(&cfg)
		return &cfg
	}

	b, err := os.ReadFile(*configPath)
	if err != nil {
		logrus.Debug("Error reading config file:", err)
		cfg := defaultConfig
		applyOverrides(&cfg)
		return &cfg
	}

	cfg := loadConfigFromYamlString(string(b))
	applyOverrides(cfg)
	return cfg
}

func GetConfig() Config {
	configMu.Lock()
	defer configMu.Unlock()
	if config == nil {
		config = loadConfig()
	}

	return *config
}

var (
	HostOverride   *string
	PortOverride   *int
	MudlibOverride *string
	DataOverride   *string
)

func SetOverrides(host *string, port *int, mudlib *string) {
	configMu.Lock()
	defer configMu.Unlock()
	HostOverride = host
	PortOverride = port
	MudlibOverride = mudlib
	config = nil
}

func SetDataOverride(data *string) {
	configMu.Lock()
	defer configMu.Unlock()
	DataOverride = data
	config = nil
}

func applyOverrides(cfg *Config) {
	if HostOverride != nil && *HostOverride != "" {
		cfg.ServerConfig.Host = *HostOverride
	}
	if PortOverride != nil && *PortOverride != 0 {
		cfg.ServerConfig.Port = *PortOverride
	}
	if MudlibOverride != nil && *MudlibOverride != "" {
		cfg.MudlibConfig.MudlibPath = *MudlibOverride
	}
	if DataOverride != nil && *DataOverride != "" {
		cfg.DataConfig.DataPath = *DataOverride
	}
}
