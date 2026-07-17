package prober

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestDefaultProber_ProbeHTTPUnexpectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test Status",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
	})

	if result.Success {
		t.Error("expected failure due to unexpected status")
	}
}

func TestDefaultProber_ProbeHTTPCustomHeaders(t *testing.T) {
	var gotUA, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test Headers",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
		Headers: map[string]string{
			"Authorization": "Bearer token",
			"User-Agent":    "CustomUA/1.0",
		},
	})

	if !result.Success {
		t.Fatalf("probe failed: %s", result.Error)
	}
	if gotAuth != "Bearer token" {
		t.Errorf("expected Authorization header, got %q", gotAuth)
	}
	if gotUA != "CustomUA/1.0" {
		t.Errorf("expected custom User-Agent, got %q", gotUA)
	}
}

func TestDefaultProber_ProbeHTTPDefaultUserAgent(t *testing.T) {
	var gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test UA",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
	})

	if !result.Success {
		t.Fatalf("probe failed: %s", result.Error)
	}
	if gotUA == "" {
		t.Error("expected default User-Agent to be set")
	}
}

func TestDefaultProber_ProbeHTTPTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:     "Test Timeout",
		Address:  server.URL,
		Protocol: models.ProtocolHTTP,
		Timeout:  1,
	})

	if result.Success {
		t.Error("expected timeout failure")
	}
	if !contains(result.Error, "timeout") {
		t.Errorf("expected timeout in error, got %q", result.Error)
	}
}

func TestDefaultProber_ProbeHTTPSWithIP(t *testing.T) {
	// Use a self-signed cert server; prober should skip verification for IP targets
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Extract host:port from TLS server URL
	host, port, err := net.SplitHostPort(server.URL[8:]) // strip https://
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		t.Skip("server not on IP address")
	}

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test HTTPS IP",
		Address:        host,
		Protocol:       models.ProtocolHTTPS,
		Port:           atoi(port),
		Timeout:        5,
		ExpectedStatus: 200,
	})

	if !result.Success {
		t.Errorf("expected success with InsecureSkipVerify, got: %s", result.Error)
	}
}

func TestDefaultProber_ProbeHTTPSWithIPForceHost(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	host, port, err := net.SplitHostPort(server.URL[8:])
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	if net.ParseIP(host) == nil {
		t.Skip("server not on IP address")
	}

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test ForceHost",
		Address:        host,
		Protocol:       models.ProtocolHTTPS,
		Port:           atoi(port),
		Timeout:        5,
		ExpectedStatus: 200,
		ForceHost:      "example.com",
	})

	if !result.Success {
		t.Errorf("expected success, got: %s", result.Error)
	}
}

func TestDefaultProber_ProbeHTTPPath(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test Path",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
		Path:           "/health",
	})

	if !result.Success {
		t.Fatalf("probe failed: %s", result.Error)
	}
	if gotPath != "/health" {
		t.Errorf("expected path /health, got %q", gotPath)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
