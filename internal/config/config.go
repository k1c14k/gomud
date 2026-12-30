package config

import (
	"fmt"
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
	cfg, err := parseConfigYAML(yamlString)
	if err != nil {
		logrus.Errorf("Error unmarshalling config YAML (falling back to defaults): %v", err)
		fallback := defaultConfig
		return &fallback
	}
	return cfg
}

func parseConfigYAML(yamlString string) (*Config, error) {
	cfg := defaultConfig
	if err := yaml.Unmarshal([]byte(yamlString), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

var (
	configMu       sync.Mutex
	config         *Config
	configPath     *string
	hostOverride   *string
	portOverride   *int
	mudlibOverride *string
	dataOverride   *string
)

func SetConfigPath(path string) {
	configMu.Lock()
	defer configMu.Unlock()
	p := path
	configPath = &p
	config = nil
}

// ValidateConfigFile checks the configured file for read/YAML syntax errors.
// When explicit is false, a missing default config file is allowed, but a corrupt existing file returns an error.
func ValidateConfigFile(explicit bool) error {
	configMu.Lock()
	var path string
	if configPath != nil {
		path = *configPath
	}
	configMu.Unlock()
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if !explicit && os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("cannot read config file %q: %w", path, err)
	}
	if _, err := parseConfigYAML(string(b)); err != nil {
		return fmt.Errorf("invalid YAML in %q: %w", path, err)
	}
	return nil
}

func loadConfig() *Config {
	if configPath == nil {
		cfg := defaultConfig
		applyOverrides(&cfg)
		return &cfg
	}

	b, err := os.ReadFile(*configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logrus.Warnf("Error reading config file %q (using defaults): %v", *configPath, err)
		} else {
			logrus.Debugf("Config file %q not found, using defaults", *configPath)
		}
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

func SetOverrides(host *string, port *int, mudlib *string) {
	configMu.Lock()
	defer configMu.Unlock()
	hostOverride = copyStrPtr(host)
	portOverride = copyIntPtr(port)
	mudlibOverride = copyStrPtr(mudlib)
	config = nil
}

func SetDataOverride(data *string) {
	configMu.Lock()
	defer configMu.Unlock()
	dataOverride = copyStrPtr(data)
	config = nil
}

func copyStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copyIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func applyOverrides(cfg *Config) {
	if hostOverride != nil && *hostOverride != "" {
		cfg.ServerConfig.Host = *hostOverride
	}
	if portOverride != nil && *portOverride != 0 {
		cfg.ServerConfig.Port = *portOverride
	}
	if mudlibOverride != nil && *mudlibOverride != "" {
		cfg.MudlibConfig.MudlibPath = *mudlibOverride
	}
	if dataOverride != nil && *dataOverride != "" {
		cfg.DataConfig.DataPath = *dataOverride
	}
}
