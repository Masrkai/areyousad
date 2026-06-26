package config

import "github.com/Masrkai/areyousad/pkg/models"

// GlobalSettings holds application-wide defaults.
type GlobalSettings struct {
	Interval int    `toml:"interval"`
	Timeout  int    `toml:"timeout"`
	LogLevel string `toml:"log_level"`
}

// AnchorConfig defines the false-positive mitigation settings.
type AnchorConfig struct {
	Enabled bool     `toml:"enabled"`
	Targets []string `toml:"targets"`
	Timeout int      `toml:"timeout"`
}

// AlertConfig defines a single notification channel.
type AlertConfig struct {
	Type     string `toml:"type"`
	Cooldown int    `toml:"cooldown"`
}

// Config is the top-level configuration structure.
type Config struct {
	Global  GlobalSettings  `toml:"global"`
	Anchor  AnchorConfig    `toml:"anchor"`
	Targets []models.Target `toml:"targets"`
	Alerts  []AlertConfig   `toml:"alerts"`
}
