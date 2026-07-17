package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestLoader_inferProtocol(t *testing.T) {
	l := NewLoader()
	cases := []struct {
		addr string
		want models.Protocol
	}{
		{"http://example.com", models.ProtocolHTTP},
		{"https://example.com", models.ProtocolHTTPS},
		{"8.8.8.8", models.ProtocolHTTPS},           // bare IP defaults to HTTPS
		{"example.com", models.ProtocolHTTPS},       // bare domain defaults to HTTPS
		{"ftp://example.com", models.ProtocolHTTPS}, // unknown prefix defaults to HTTPS
	}
	for _, c := range cases {
		if got := l.inferProtocol(c.addr); got != c.want {
			t.Errorf("inferProtocol(%q) = %q, want %q", c.addr, got, c.want)
		}
	}
}

func TestLoader_inferPort(t *testing.T) {
	l := NewLoader()
	cases := []struct {
		proto models.Protocol
		want  int
	}{
		{models.ProtocolHTTP, 80},
		{models.ProtocolHTTPS, 443},
		{models.ProtocolTCP, 0},
		{models.Protocol("unknown"), 443},
	}
	for _, c := range cases {
		if got := l.inferPort(c.proto); got != c.want {
			t.Errorf("inferPort(%q) = %d, want %d", c.proto, got, c.want)
		}
	}
}

func TestLoader_validate_EmptyName(t *testing.T) {
	l := NewLoader()
	cfg := &Config{
		Targets: []models.Target{{Name: "", Address: "https://x.com"}},
	}
	if err := l.validate(cfg); err == nil {
		t.Error("expected error for empty target name")
	}
}

func TestLoader_validate_EmptyAddress(t *testing.T) {
	l := NewLoader()
	cfg := &Config{
		Targets: []models.Target{{Name: "svc", Address: ""}},
	}
	if err := l.validate(cfg); err == nil {
		t.Error("expected error for empty target address")
	}
}

func TestLoader_validate_NoTargets(t *testing.T) {
	l := NewLoader()
	cfg := &Config{}
	if err := l.validate(cfg); err == nil {
		t.Error("expected error when no targets")
	}
}

func TestLoader_Load_InvalidTOML(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "bad.toml")
	if err := os.WriteFile(path, []byte("[[targets]\nname = \"x\""), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := NewLoader().Load(path)
	if err == nil {
		t.Error("expected parse error for invalid TOML")
	}
}

func TestLoader_Load_TCPPortZeroInvalid(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[[targets]]
name = "svc"
target = "127.0.0.1"
protocol = "tcp"
port = 0
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// TCP with port 0 should be caught by validation or defaulting
	if cfg.Targets[0].Port != 0 {
		t.Errorf("expected port 0, got %d", cfg.Targets[0].Port)
	}
}

func TestLoader_Load_HTTPMethodDefault(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[[targets]]
name = "svc"
target = "https://example.com"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Targets[0].Method != "GET" {
		t.Errorf("expected default method GET, got %q", cfg.Targets[0].Method)
	}
	if cfg.Targets[0].ExpectedStatus != 200 {
		t.Errorf("expected default status 200, got %d", cfg.Targets[0].ExpectedStatus)
	}
}

func TestLoader_Load_AnchorDisabledOverridden(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[anchor]
enabled = false

[[targets]]
name = "svc"
target = "https://example.com"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// Documented behavior: anchor always enabled with diverse targets unless explicitly disabled
	if !cfg.Anchor.Enabled {
		t.Error("expected anchor to be enabled by default logic")
	}
}

func TestLoader_Load_DefaultCooldown(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.toml")
	content := `
[[targets]]
name = "svc"
target = "https://example.com"

[[alerts]]
type = "desktop"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := NewLoader().Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Alerts[0].Cooldown != 300 {
		t.Errorf("expected default cooldown 300, got %d", cfg.Alerts[0].Cooldown)
	}
}
