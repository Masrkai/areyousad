// Package testutils provides shared test fixtures and helpers for unit and BDD tests.
package testutils

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/internal/alerts"
	"github.com/Masrkai/areyousad/internal/state"
	"github.com/Masrkai/areyousad/pkg/models"
)

// MockProber implements prober.Prober with scriptable results.
type MockProber struct {
	mu      sync.RWMutex
	results map[string]models.ProbeResult
	order   []string
	calls   int
}

// NewMockProber creates a MockProber with optional preset results keyed by target name.
func NewMockProber(preset map[string]models.ProbeResult) *MockProber {
	return &MockProber{results: preset}
}

// Probe returns the scripted result for the target name, or a default success.
func (m *MockProber) Probe(ctx context.Context, target models.Target) models.ProbeResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.order = append(m.order, target.Name)
	if r, ok := m.results[target.Name]; ok {
		return r
	}
	return models.ProbeResult{TargetName: target.Name, Success: true, Timestamp: time.Now()}
}

// Calls returns the number of Probe invocations.
func (m *MockProber) Calls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.calls
}

// MockAnchor implements anchor.Anchor with a configurable up/down state.
type MockAnchor struct {
	mu  sync.RWMutex
	up  bool
	cnf bool // config-notify-failure simulation
}

// NewMockAnchor creates a MockAnchor. If up is false, Check returns false (network down).
func NewMockAnchor(up bool) *MockAnchor {
	return &MockAnchor{up: up}
}

// Check returns the configured network state.
func (a *MockAnchor) Check(ctx context.Context) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.up
}

// SetUp changes the anchor's network state.
func (a *MockAnchor) SetUp(up bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.up = up
}

// MockStore implements storage.Store with in-memory capture for assertions.
type MockStore struct {
	mu            sync.RWMutex
	results       []models.ProbeResult
	stateChanges  []models.StateChange
	waybarWritten bool
	flushErr      error
	flushCalls    int
}

// NewMockStore creates an empty MockStore.
func NewMockStore() *MockStore {
	return &MockStore{}
}

// InsertResult records a probe result.
func (m *MockStore) InsertResult(ctx context.Context, result models.ProbeResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results = append(m.results, result)
	return nil
}

// InsertStateChange records a state change.
func (m *MockStore) InsertStateChange(ctx context.Context, change models.StateChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stateChanges = append(m.stateChanges, change)
	return nil
}

// Flush increments flushCalls. Returns flushErr if set.
func (m *MockStore) Flush(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flushCalls++
	return m.flushErr
}

// Close is a no-op.
func (m *MockStore) Close() error { return nil }

// WriteWaybarStatus marks waybarWritten true.
func (m *MockStore) WriteWaybarStatus(states map[string]models.State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.waybarWritten = true
	return nil
}

// Results returns a copy of recorded probe results.
func (m *MockStore) Results() []models.ProbeResult {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]models.ProbeResult, len(m.results))
	copy(out, m.results)
	return out
}

// StateChanges returns a copy of recorded state changes.
func (m *MockStore) StateChanges() []models.StateChange {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]models.StateChange, len(m.stateChanges))
	copy(out, m.stateChanges)
	return out
}

// WaybarWritten reports whether WriteWaybarStatus was called.
func (m *MockStore) WaybarWritten() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.waybarWritten
}

// FlushCalls returns the number of Flush invocations.
func (m *MockStore) FlushCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.flushCalls
}

// SetFlushError makes subsequent Flush calls return the given error.
func (m *MockStore) SetFlushError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flushErr = err
}

// CaptureNotifier records AlertMessages for assertions.
type CaptureNotifier struct {
	mu       sync.Mutex
	messages []models.AlertMessage
	failNext bool
}

// Notify records the message, or returns an error if failNext is set.
func (c *CaptureNotifier) Notify(message models.AlertMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failNext {
		return fmt.Errorf("notifier failure")
	}
	c.messages = append(c.messages, message)
	return nil
}

// Messages returns captured alert messages.
func (c *CaptureNotifier) Messages() []models.AlertMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]models.AlertMessage, len(c.messages))
	copy(out, c.messages)
	return out
}

// NewTestTarget builds a models.Target with sensible defaults for tests.
func NewTestTarget(name, address string, proto models.Protocol) models.Target {
	return models.Target{
		Name:           name,
		Address:        address,
		Protocol:       proto,
		Interval:       1,
		Timeout:        1,
		Method:         "GET",
		ExpectedStatus: 200,
	}
}

// NewTestSchedulerDeps returns a fully wired set of mocks + components for scheduler tests.
func NewTestSchedulerDeps(anchorUp bool, probeResults map[string]models.ProbeResult) (
	*MockProber, *MockAnchor, *MockStore, *state.DefaultMachine, *alerts.Manager,
) {
	return NewMockProber(probeResults),
		NewMockAnchor(anchorUp),
		NewMockStore(),
		state.NewDefaultMachine(3, 2),
		alerts.NewManager(300)
}

// TestHTTPServer is a wrapper around httptest.Server for BDD scenarios.
type TestHTTPServer struct {
	server *httptest.Server
}

// NewTestHTTPServer creates a server that responds with the given status and optional body.
func NewTestHTTPServer(status int, body string) *TestHTTPServer {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body != "" {
			w.WriteHeader(status)
			fmt.Fprint(w, body)
			return
		}
		w.WriteHeader(status)
	}))
	return &TestHTTPServer{server: srv}
}

// NewTestHTTPServerFunc creates a server with a custom handler.
func NewTestHTTPServerFunc(h http.HandlerFunc) *TestHTTPServer {
	return &TestHTTPServer{server: httptest.NewServer(h)}
}

// URL returns the server's URL.
func (s *TestHTTPServer) URL() string { return s.server.URL }

// Close shuts down the server.
func (s *TestHTTPServer) Close() { s.server.Close() }

// TestTCPListener creates a TCP listener on a random port for TCP probe tests.
func TestTCPListener() (string, func()) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	addr := net.JoinHostPort(host, port)
	return addr, func() { listener.Close() }
}
