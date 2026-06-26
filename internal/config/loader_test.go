package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestLoader_Load_MinimalConfig(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[[targets]]
name = "Test"
target = "https://example.com"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	loader := NewLoader()
	cfg, err := loader.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.Global.Interval != 60 {
		t.Errorf("expected default interval 60, got %d", cfg.Global.Interval)
	}
	if cfg.Global.Timeout != 5 {
		t.Errorf("expected default timeout 5, got %d", cfg.Global.Timeout)
	}
	if len(cfg.Anchor.Targets) != 3 {
		t.Errorf("expected 3 default anchor targets, got %d", len(cfg.Anchor.Targets))
	}
	if len(cfg.Targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(cfg.Targets))
	}
	if cfg.Targets[0].Protocol != models.ProtocolHTTPS {
		t.Errorf("expected protocol HTTPS, got %s", cfg.Targets[0].Protocol)
	}
	if cfg.Targets[0].Port != 443 {
		t.Errorf("expected port 443, got %d", cfg.Targets[0].Port)
	}
}

func TestLoader_Load_TCPConfig(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[[targets]]
name = "Local DB"
target = "127.0.0.1"
protocol = "tcp"
port = 5432
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	loader := NewLoader()
	cfg, err := loader.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.Targets[0].Protocol != models.ProtocolTCP {
		t.Errorf("expected protocol TCP, got %s", cfg.Targets[0].Protocol)
	}
	if cfg.Targets[0].Port != 5432 {
		t.Errorf("expected port 5432, got %d", cfg.Targets[0].Port)
	}
}

func TestLoader_Load_MissingTargets(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[global]
interval = 30
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	loader := NewLoader()
	_, err := loader.Load(path)
	if err == nil {
		t.Fatal("expected error for missing targets, got nil")
	}
}
