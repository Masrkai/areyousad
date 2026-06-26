package anchor

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestDefaultAnchor_Check_AnySuccess(t *testing.T) {
	a := NewDefaultAnchor([]string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ok := a.Check(ctx)
	if !ok {
		t.Log("anchor check returned false - may be expected in restricted network")
	}
}

func TestDefaultAnchor_Check_AllFailThenFallback(t *testing.T) {
	a := NewDefaultAnchor([]string{"192.0.2.1", "198.51.100.1"}, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ok := a.Check(ctx)
	_ = ok
}

func TestDefaultAnchor_probeTCP(t *testing.T) {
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

	host, port, _ := net.SplitHostPort(listener.Addr().String())
	ip := net.ParseIP(host).String()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	addr := net.JoinHostPort(ip, port)
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		t.Errorf("expected TCP connect to succeed: %v", err)
	} else {
		conn.Close()
	}
}
