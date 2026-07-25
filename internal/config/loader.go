package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/Masrkai/areyousad/pkg/models"
)

// Loader reads and validates configuration from a TOML file.
type Loader struct{}

// NewLoader creates a new configuration loader.
func NewLoader() *Loader {
	return &Loader{}
}

// Load reads the TOML file at the given path, applies defaults, validates,
// and returns the populated Config.
func (l *Loader) Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}

	l.applyDefaults(&cfg)
	if err := l.validate(&cfg); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return &cfg, nil
}

func (l *Loader) applyDefaults(cfg *Config) {
	if cfg.Global.Interval == 0 {
		cfg.Global.Interval = 60
	}
	if cfg.Global.Timeout == 0 {
		cfg.Global.Timeout = 5
	}
	if cfg.Global.LogLevel == "" {
		cfg.Global.LogLevel = "info"
	}

	// Anchor defaults: always enabled with diverse targets unless explicitly disabled
	if !cfg.Anchor.Enabled {
		cfg.Anchor.Enabled = true
	}
	if len(cfg.Anchor.Targets) == 0 {
		cfg.Anchor.Targets = []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}
	}
	if cfg.Anchor.Timeout == 0 {
		cfg.Anchor.Timeout = 2
	}

	// Bandwidth defaults
	if cfg.Bandwidth.CgroupRoot == "" {
		cfg.Bandwidth.CgroupRoot = "/sys/fs/cgroup"
	}
	if cfg.Bandwidth.SampleInterval == 0 {
		cfg.Bandwidth.SampleInterval = 1
	}

	for i := range cfg.Targets {
		t := &cfg.Targets[i]
		if t.Interval == 0 {
			t.Interval = cfg.Global.Interval
		}
		if t.Timeout == 0 {
			t.Timeout = cfg.Global.Timeout
		}
		if t.Method == "" {
			t.Method = "GET"
		}
		if t.ExpectedStatus == 0 {
			t.ExpectedStatus = 200
		}
		if t.Protocol == "" {
			t.Protocol = l.inferProtocol(t.Address)
		}
		if t.Port == 0 {
			t.Port = l.inferPort(t.Protocol)
		}
	}

	for i := range cfg.Alerts {
		if cfg.Alerts[i].Cooldown == 0 {
			cfg.Alerts[i].Cooldown = 300
		}
	}
}

func (l *Loader) validate(cfg *Config) error {
	if len(cfg.Targets) == 0 {
		return fmt.Errorf("at least one target is required")
	}
	for _, t := range cfg.Targets {
		if t.Name == "" {
			return fmt.Errorf("target name is required")
		}
		if t.Address == "" {
			return fmt.Errorf("target address is required for %q", t.Name)
		}
	}
	return nil
}

func (l *Loader) inferProtocol(addr string) models.Protocol {
	if strings.HasPrefix(addr, "http://") {
		return models.ProtocolHTTP
	}
	if strings.HasPrefix(addr, "https://") {
		return models.ProtocolHTTPS
	}
	return models.ProtocolHTTPS
}

// InferProtocol exposes protocol inference for testing and external use.
func (l *Loader) InferProtocol(addr string) models.Protocol {
	return l.inferProtocol(addr)
}

func (l *Loader) inferPort(proto models.Protocol) int {
	switch proto {
	case models.ProtocolHTTP:
		return 80
	case models.ProtocolHTTPS:
		return 443
	case models.ProtocolTCP:
		return 0
	}
	return 443
}

// InferPort exposes port inference for testing and external use.
func (l *Loader) InferPort(proto models.Protocol) int {
	return l.inferPort(proto)
}
