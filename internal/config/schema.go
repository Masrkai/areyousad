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

// BandwidthConfig defines cgroup bandwidth monitoring settings.
type BandwidthConfig struct {
	SystemdAutoDiscover bool   `toml:"systemd_auto_discover"`
	CgroupRoot          string `toml:"cgroup_root"`
	SampleInterval      int    `toml:"sample_interval"`
}

// Config is the top-level configuration structure.
type Config struct {
	Global    GlobalSettings  `toml:"global"`
	Anchor    AnchorConfig    `toml:"anchor"`
	Bandwidth BandwidthConfig `toml:"bandwidth"`
	Targets   []models.Target `toml:"targets"`
	Alerts    []AlertConfig   `toml:"alerts"`
}
