package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/internal/alerts"
	"github.com/Masrkai/areyousad/internal/state"
	"github.com/Masrkai/areyousad/pkg/models"
)

func newTestScheduler(t *testing.T, p proberIface, a anchorIface, s storeIface, targets []models.Target, interval int) *Scheduler {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	machine := state.NewDefaultMachine(3, 2)
	alertMgr := alerts.NewManager(300)
	return NewScheduler(logger, p, a, machine, s, alertMgr, targets, interval)
}

// minimal interfaces to avoid import cycle with mocks
type proberIface interface {
	Probe(ctx context.Context, target models.Target) models.ProbeResult
}

type anchorIface interface {
	Check(ctx context.Context) bool
}

type storeIface interface {
	InsertResult(ctx context.Context, result models.ProbeResult) error
	InsertStateChange(ctx context.Context, change models.StateChange) error
	InsertBandwidthSample(ctx context.Context, sample models.BandwidthSample) error
	InsertProcessBandwidth(ctx context.Context, pb models.ProcessBandwidth) error
	UpsertInterfaceMeta(ctx context.Context, meta models.InterfaceInfo) error
	Flush(ctx context.Context) error
	AggregateAndCleanup(ctx context.Context) error
	Close() error
	WriteWaybarStatus(states map[string]models.State) error
	GetLatestStates(ctx context.Context) (map[string]models.State, error)
	GetBandwidthSamples(ctx context.Context, iface string, since time.Time) ([]models.BandwidthSample, error)
	GetInterfaceMeta(ctx context.Context) ([]models.InterfaceInfo, error)
	GetTopProcesses(ctx context.Context, since time.Time) ([]models.ProcessBandwidth, error)
}

func TestScheduler_StartStop_Concurrent(t *testing.T) {
	p := &recordingProber{}
	a := &recordingAnchor{up: true}
	s := &recordingStore{}
	targets := []models.Target{
		{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 60, Timeout: 1, Method: "GET", ExpectedStatus: 200},
	}

	sch := newTestScheduler(t, p, a, s, targets, 60)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sch.Start()
			time.Sleep(10 * time.Millisecond)
			sch.Stop()
		}()
	}
	wg.Wait()
	// Should not panic or race
}

func TestScheduler_CheckTarget_AnchorDownSkipsProbe(t *testing.T) {
	p := &recordingProber{}
	a := &recordingAnchor{up: false}
	s := &recordingStore{}
	target := models.Target{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1, Method: "GET", ExpectedStatus: 200}

	sch := newTestScheduler(t, p, a, s, []models.Target{target}, 1)
	sch.checkTarget(context.Background(), target)

	if p.calls != 0 {
		t.Errorf("expected 0 probe calls when anchor down, got %d", p.calls)
	}
	if len(s.results) != 0 {
		t.Errorf("expected 0 stored results, got %d", len(s.results))
	}
}

func TestScheduler_CheckTarget_StateTransitionDown(t *testing.T) {
	p := &recordingProber{result: models.ProbeResult{TargetName: "svc1", Success: false, Error: "timeout"}}
	a := &recordingAnchor{up: true}
	s := &recordingStore{}
	target := models.Target{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1, Method: "GET", ExpectedStatus: 200}

	sch := newTestScheduler(t, p, a, s, []models.Target{target}, 1)
	for i := 0; i < 3; i++ {
		sch.checkTarget(context.Background(), target)
	}

	if len(s.stateChanges) != 1 {
		t.Fatalf("expected 1 state change, got %d", len(s.stateChanges))
	}
	if s.stateChanges[0].To != models.StateDOWN {
		t.Errorf("expected DOWN, got %s", s.stateChanges[0].To)
	}
	if !s.waybarWritten {
		t.Error("expected waybar status written")
	}
}

func TestScheduler_CheckTarget_FlushErrorLogged(t *testing.T) {
	p := &recordingProber{}
	a := &recordingAnchor{up: true}
	s := &recordingStore{flushErr: errors.New("disk full")}
	target := models.Target{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1, Method: "GET", ExpectedStatus: 200}

	sch := newTestScheduler(t, p, a, s, []models.Target{target}, 1)
	// Should not panic on flush error
	sch.checkTarget(context.Background(), target)
}

func TestScheduler_Stop_FlushFailureHandled(t *testing.T) {
	p := &recordingProber{}
	a := &recordingAnchor{up: true}
	s := &recordingStore{flushErr: errors.New("flush failed")}
	targets := []models.Target{
		{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 60, Timeout: 1, Method: "GET", ExpectedStatus: 200},
	}

	sch := newTestScheduler(t, p, a, s, targets, 60)
	sch.Start()
	time.Sleep(30 * time.Millisecond)
	sch.Stop() // Should handle flush error gracefully
}

// --- recording mocks ---

type recordingProber struct {
	mu     sync.Mutex
	calls  int
	result models.ProbeResult
}

func (r *recordingProber) Probe(ctx context.Context, target models.Target) models.ProbeResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	return r.result
}

type recordingAnchor struct {
	up bool
}

func (r *recordingAnchor) Check(ctx context.Context) bool { return r.up }

type recordingStore struct {
	mu            sync.Mutex
	results       []models.ProbeResult
	stateChanges  []models.StateChange
	waybarWritten bool
	flushErr      error
	flushCalls    int
}

func (r *recordingStore) InsertResult(ctx context.Context, result models.ProbeResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, result)
	return nil
}

func (r *recordingStore) InsertStateChange(ctx context.Context, change models.StateChange) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stateChanges = append(r.stateChanges, change)
	return nil
}

func (r *recordingStore) InsertBandwidthSample(ctx context.Context, sample models.BandwidthSample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nil
}

func (r *recordingStore) InsertProcessBandwidth(ctx context.Context, pb models.ProcessBandwidth) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nil
}

func (r *recordingStore) UpsertInterfaceMeta(ctx context.Context, meta models.InterfaceInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nil
}

func (r *recordingStore) Flush(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushCalls++
	return r.flushErr
}

func (r *recordingStore) Close() error { return nil }

func (r *recordingStore) AggregateAndCleanup(ctx context.Context) error { return nil }

func (r *recordingStore) WriteWaybarStatus(states map[string]models.State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waybarWritten = true
	return nil
}

func (r *recordingStore) GetLatestStates(ctx context.Context) (map[string]models.State, error) {
	return nil, nil
}

func (r *recordingStore) GetBandwidthSamples(ctx context.Context, iface string, since time.Time) ([]models.BandwidthSample, error) {
	return nil, nil
}

func (r *recordingStore) GetInterfaceMeta(ctx context.Context) ([]models.InterfaceInfo, error) {
	return nil, nil
}

func (r *recordingStore) GetTopProcesses(ctx context.Context, since time.Time) ([]models.ProcessBandwidth, error) {
	return nil, nil
}
