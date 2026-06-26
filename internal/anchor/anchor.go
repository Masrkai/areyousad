package anchor

import (
	"context"
	"net"
	"sync"
	"time"
)

// Anchor defines the contract for local network sanity checks.
type Anchor interface {
	Check(ctx context.Context) bool
}

// DefaultAnchor implements concurrent any-success anchor probing.
type DefaultAnchor struct {
	targets []string
	timeout time.Duration
	enabled bool
}

// NewDefaultAnchor creates an anchor checker with the given targets and timeout.
func NewDefaultAnchor(targets []string, timeoutSec int) *DefaultAnchor {
	return &DefaultAnchor{
		targets: targets,
		timeout: time.Duration(timeoutSec) * time.Second,
		enabled: true,
	}
}

// Check performs concurrent TCP connects to all anchor targets.
// It returns true if at least one anchor responds (any-success model).
// If all TCP connects fail, it falls back to OS-level DNS resolution.
func (a *DefaultAnchor) Check(ctx context.Context) bool {
	if !a.enabled || len(a.targets) == 0 {
		return true
	}

	results := make(chan bool, len(a.targets))
	var wg sync.WaitGroup

	for _, target := range a.targets {
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			results <- a.probeTCP(ctx, ip)
		}(target)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	for success := range results {
		if success {
			return true
		}
	}

	return a.fallbackDNSCheck(ctx)
}

func (a *DefaultAnchor) probeTCP(ctx context.Context, ip string) bool {
	addr := net.JoinHostPort(ip, "53")
	dialer := &net.Dialer{Timeout: a.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (a *DefaultAnchor) fallbackDNSCheck(ctx context.Context) bool {
	resolver := &net.Resolver{}
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	_, err := resolver.LookupHost(ctx, "one.one.one.one")
	return err == nil
}
