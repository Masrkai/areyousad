package prober

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

func TestDefaultProber_ProbeHTTPSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "status:ok")
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test HTTP",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
	})

	if !result.Success {
		t.Errorf("expected success, got error: %s", result.Error)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
}

func TestDefaultProber_ProbeHTTPBodyMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "status:ok")
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test Body",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
		BodyMatch:      "status:ok",
	})

	if !result.Success {
		t.Errorf("expected success, got error: %s", result.Error)
	}
}

func TestDefaultProber_ProbeHTTPBodyMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "wrong content")
	}))
	defer server.Close()

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:           "Test Body Fail",
		Address:        server.URL,
		Protocol:       models.ProtocolHTTP,
		Timeout:        5,
		ExpectedStatus: 200,
		BodyMatch:      "status:ok",
	})

	if result.Success {
		t.Error("expected failure due to body mismatch")
	}
}

func TestDefaultProber_ProbeTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("create listener: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, _ := listener.Accept()
		if conn != nil {
			conn.Close()
		}
	}()

	_, portStr, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := net.LookupPort("tcp", portStr)

	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:     "Test TCP",
		Address:  "127.0.0.1",
		Protocol: models.ProtocolTCP,
		Port:     port,
		Timeout:  5,
	})

	if !result.Success {
		t.Errorf("expected TCP success, got error: %s", result.Error)
	}
}

func TestDefaultProber_ProbeTCPFailure(t *testing.T) {
	p := NewDefaultProber()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	result := p.Probe(ctx, models.Target{
		Name:     "Test TCP Fail",
		Address:  "127.0.0.1",
		Protocol: models.ProtocolTCP,
		Port:     1,
		Timeout:  1,
	})

	if result.Success {
		t.Error("expected TCP failure on port 1")
	}
}
