package scheduler

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/Masrkai/areyousad/internal/alerts"
	"github.com/Masrkai/areyousad/internal/state"
	"github.com/Masrkai/areyousad/pkg/models"
)

type mockProber struct {
	results map[string]models.ProbeResult
}

func (m *mockProber) Probe(ctx context.Context, target models.Target) models.ProbeResult {
	if r, ok := m.results[target.Name]; ok {
		return r
	}
	return models.ProbeResult{TargetName: target.Name, Success: true}
}

type mockAnchor struct {
	up bool
}

func (m *mockAnchor) Check(ctx context.Context) bool {
	return m.up
}

type mockStore struct {
	results       []models.ProbeResult
	stateChanges  []models.StateChange
	bwSamples     []models.BandwidthSample
	procBW        []models.ProcessBandwidth
	ifaceMeta     []models.InterfaceInfo
	waybarWritten bool
}

func (m *mockStore) InsertResult(ctx context.Context, result models.ProbeResult) error {
	m.results = append(m.results, result)
	return nil
}

func (m *mockStore) InsertStateChange(ctx context.Context, change models.StateChange) error {
	m.stateChanges = append(m.stateChanges, change)
	return nil
}

func (m *mockStore) InsertBandwidthSample(ctx context.Context, sample models.BandwidthSample) error {
	m.bwSamples = append(m.bwSamples, sample)
	return nil
}

func (m *mockStore) InsertProcessBandwidth(ctx context.Context, pb models.ProcessBandwidth) error {
	m.procBW = append(m.procBW, pb)
	return nil
}

func (m *mockStore) UpsertInterfaceMeta(ctx context.Context, meta models.InterfaceInfo) error {
	m.ifaceMeta = append(m.ifaceMeta, meta)
	return nil
}

func (m *mockStore) Flush(ctx context.Context) error {
	return nil
}

func (m *mockStore) Close() error {
	return nil
}

func (m *mockStore) AggregateAndCleanup(ctx context.Context) error {
	return nil
}

func (m *mockStore) WriteWaybarStatus(states map[string]models.State) error {
	m.waybarWritten = true
	return nil
}

func (m *mockStore) GetLatestStates(ctx context.Context) (map[string]models.State, error) {
	return nil, nil
}

func (m *mockStore) GetBandwidthSamples(ctx context.Context, iface string, since time.Time) ([]models.BandwidthSample, error) {
	return nil, nil
}

func (m *mockStore) GetInterfaceMeta(ctx context.Context) ([]models.InterfaceInfo, error) {
	return nil, nil
}

func (m *mockStore) GetTopProcesses(ctx context.Context, since time.Time) ([]models.ProcessBandwidth, error) {
	return nil, nil
}

func TestScheduler_CheckTarget_StateTransition(t *testing.T) {
	mockP := &mockProber{
		results: map[string]models.ProbeResult{
			"svc1": {TargetName: "svc1", Success: false, Error: "timeout"},
		},
	}
	mockA := &mockAnchor{up: true}
	mockS := &mockStore{}
	machine := state.NewDefaultMachine(3, 2)
	alertMgr := alerts.NewManager(300)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	sch := NewScheduler(logger, mockP, mockA, machine, mockS, alertMgr, []models.Target{
		{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1},
	}, 1)

	for i := 0; i < 3; i++ {
		sch.checkTarget(context.Background(), models.Target{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1})
	}

	if len(mockS.stateChanges) != 1 {
		t.Fatalf("expected 1 state change, got %d", len(mockS.stateChanges))
	}
	if mockS.stateChanges[0].To != models.StateDOWN {
		t.Errorf("expected DOWN, got %s", mockS.stateChanges[0].To)
	}
	if !mockS.waybarWritten {
		t.Error("expected waybar status to be written")
	}
}

func TestScheduler_CheckTarget_SkipsWhenAnchorDown(t *testing.T) {
	mockP := &mockProber{}
	mockA := &mockAnchor{up: false}
	mockS := &mockStore{}
	machine := state.NewDefaultMachine(3, 2)
	alertMgr := alerts.NewManager(300)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	sch := NewScheduler(logger, mockP, mockA, machine, mockS, alertMgr, []models.Target{
		{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1},
	}, 1)

	sch.checkTarget(context.Background(), models.Target{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 1, Timeout: 1})

	if len(mockS.results) != 0 {
		t.Error("expected no probe results when anchor is down")
	}
}

func TestScheduler_StartStop(t *testing.T) {
	mockP := &mockProber{}
	mockA := &mockAnchor{up: true}
	mockS := &mockStore{}
	machine := state.NewDefaultMachine(3, 2)
	alertMgr := alerts.NewManager(300)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	sch := NewScheduler(logger, mockP, mockA, machine, mockS, alertMgr, []models.Target{
		{Name: "svc1", Address: "http://localhost", Protocol: models.ProtocolHTTP, Interval: 60, Timeout: 1},
	}, 60)

	sch.Start()
	time.Sleep(50 * time.Millisecond)
	sch.Stop()
}
