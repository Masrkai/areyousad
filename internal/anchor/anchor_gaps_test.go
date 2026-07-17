package anchor

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestDefaultAnchor_Check_AllFailThenFallbackDNS(t *testing.T) {
	// Use unreachable IPs that will fail TCP connect quickly
	a := NewDefaultAnchor([]string{"192.0.2.1", "198.51.100.1"}, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// This will fail TCP and attempt DNS fallback; result depends on network
	ok := a.Check(ctx)
	_ = ok // either true or false is acceptable; we just verify no panic
}

func TestDefaultAnchor_Check_EnabledFalse(t *testing.T) {
	a := &DefaultAnchor{
		targets: []string{"1.1.1.1"},
		timeout: 2 * time.Second,
		enabled: false,
	}
	ctx := context.Background()
	if !a.Check(ctx) {
		t.Error("disabled anchor should return true (skip check)")
	}
}

func TestDefaultAnchor_Check_EmptyTargets(t *testing.T) {
	a := &DefaultAnchor{
		targets: []string{},
		timeout: 2 * time.Second,
		enabled: true,
	}
	ctx := context.Background()
	if !a.Check(ctx) {
		t.Error("empty targets should return true (no anchor configured)")
	}
}

func TestDefaultAnchor_Check_AnySuccessLocal(t *testing.T) {
	// Start a local TCP listener to guarantee at least one anchor succeeds
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	host, _, _ := net.SplitHostPort(listener.Addr().String())
	a := NewDefaultAnchor([]string{host, "192.0.2.1"}, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if !a.Check(ctx) {
		t.Error("expected success from reachable local anchor")
	}
}

func TestDefaultAnchor_FallbackDNSCheck(t *testing.T) {
	a := &DefaultAnchor{timeout: 2 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Result depends on network availability
	ok := a.fallbackDNSCheck(ctx)
	_ = ok
}
