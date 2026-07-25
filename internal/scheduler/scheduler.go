package scheduler

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/Masrkai/areyousad/internal/alerts"
	"github.com/Masrkai/areyousad/internal/anchor"
	"github.com/Masrkai/areyousad/internal/bandwidth"
	"github.com/Masrkai/areyousad/internal/prober"
	"github.com/Masrkai/areyousad/internal/state"
	"github.com/Masrkai/areyousad/internal/storage"
	"github.com/Masrkai/areyousad/pkg/models"
)

// Scheduler orchestrates the monitoring lifecycle.
type Scheduler struct {
	logger   *slog.Logger
	prober   prober.Prober
	anchor   anchor.Anchor
	machine  state.Machine
	store    storage.Store
	alertMgr *alerts.Manager
	targets  []models.Target
	interval time.Duration

	// Bandwidth monitor
	bwManager    *bandwidth.Manager
	bwInterfaces []string

	wg      sync.WaitGroup
	cancel  context.CancelFunc
	mu      sync.RWMutex
	running bool
}

// NewScheduler creates a new monitoring scheduler.
func NewScheduler(
	logger *slog.Logger,
	prober prober.Prober,
	anchor anchor.Anchor,
	machine state.Machine,
	store storage.Store,
	alertMgr *alerts.Manager,
	targets []models.Target,
	intervalSec int,
) *Scheduler {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	return &Scheduler{
		logger:   logger,
		prober:   prober,
		anchor:   anchor,
		machine:  machine,
		store:    store,
		alertMgr: alertMgr,
		targets:  targets,
		interval: time.Duration(intervalSec) * time.Second,
	}
}

// SetBandwidthConfig configures bandwidth monitoring.
func (s *Scheduler) SetBandwidthConfig(interfaces []string) {
	s.bwInterfaces = interfaces
}

// Start begins the monitoring loop.
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		s.logger.Warn("scheduler already running")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.running = true

	s.logger.Info("scheduler started", "targets", len(s.targets), "interval", s.interval)

	// Start bandwidth monitor
	bwMgr, err := bandwidth.NewManager(s.logger)
	if err != nil {
		s.logger.Error("failed to create bandwidth manager", "error", err)
	} else {
		s.bwManager = bwMgr
		bwMgr.SetSampleHandler(s.handleBandwidthSample)
		bwMgr.SetProcessHandler(s.handleProcessBandwidth)

		if err := bwMgr.Start(s.bwInterfaces); err != nil {
			s.logger.Error("failed to start bandwidth monitor", "error", err)
			bwMgr.Stop()
			s.bwManager = nil
		} else {
			s.logger.Info("bandwidth monitor started", "interfaces", s.bwInterfaces)
		}
	}

	s.wg.Add(1)
	go s.flushLoop(ctx)

	s.wg.Add(1)
	go s.aggregationLoop(ctx)

	for _, target := range s.targets {
		s.wg.Add(1)
		go s.targetLoop(ctx, target)
	}
}

// Stop gracefully shuts down the scheduler.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.cancel()
	s.mu.Unlock()

	s.wg.Wait()

	// Stop bandwidth monitor
	if s.bwManager != nil {
		s.bwManager.Stop()
		s.bwManager = nil
	}

	// Final flush with a fresh context, not the canceled one
	flushCtx, flushCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer flushCancel()
	if err := s.store.Flush(flushCtx); err != nil {
		s.logger.Error("failed to flush on shutdown", "error", err)
	}

	s.logger.Info("scheduler stopped")
}

func (s *Scheduler) targetLoop(ctx context.Context, target models.Target) {
	defer s.wg.Done()

	ticker := time.NewTicker(time.Duration(target.Interval) * time.Second)
	defer ticker.Stop()

	s.checkTarget(ctx, target)

	for {
		select {
		case <-ticker.C:
			s.checkTarget(ctx, target)
		case <-ctx.Done():
			return
		}
	}
}

// CheckTarget executes a single monitoring cycle for the given target.
func (s *Scheduler) CheckTarget(ctx context.Context, target models.Target) {
	s.checkTarget(ctx, target)
}

func (s *Scheduler) checkTarget(ctx context.Context, target models.Target) {
	if !s.anchor.Check(ctx) {
		s.logger.Warn("local network unreachable, skipping target checks")
		return
	}

	probeCtx, cancel := context.WithTimeout(ctx, time.Duration(target.Timeout)*time.Second)
	defer cancel()

	result := s.prober.Probe(probeCtx, target)

	if err := s.store.InsertResult(ctx, result); err != nil {
		s.logger.Error("failed to insert probe result", "target", target.Name, "error", err)
	}

	change, transitioned := s.machine.Update(target.Name, result.Success)
	if transitioned {
		s.logger.Info("state transition",
			"target", change.Target,
			"from", change.From,
			"to", change.To,
			"reason", change.Reason,
		)

		if err := s.store.InsertStateChange(ctx, change); err != nil {
			s.logger.Error("failed to insert state change", "target", target.Name, "error", err)
		}

		if err := s.alertMgr.Dispatch(change); err != nil {
			s.logger.Error("failed to dispatch alert", "target", target.Name, "error", err)
		}
	}

	s.updateWaybarStatus()
}

func (s *Scheduler) flushLoop(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := s.store.Flush(ctx); err != nil {
				s.logger.Error("failed to flush storage", "error", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *Scheduler) aggregationLoop(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			aggCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := s.store.AggregateAndCleanup(aggCtx); err != nil {
				s.logger.Error("failed to execute aggregation and cleanup", "error", err)
			}
			cancel()
		case <-ctx.Done():
			return
		}
	}
}

// handleBandwidthSample stores bandwidth samples from the eBPF monitor.
func (s *Scheduler) handleBandwidthSample(sample models.BandwidthSample) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.InsertBandwidthSample(ctx, sample); err != nil {
		s.logger.Error("failed to insert bandwidth sample", "error", err)
	}
}

// handleProcessBandwidth stores process bandwidth records from the eBPF monitor.
func (s *Scheduler) handleProcessBandwidth(evt models.ProcessEvent) {
	// Convert ProcessEvent to ProcessBandwidth model
	dir := models.DirectionRx
	if evt.Type == 0 { // connect
		dir = models.DirectionTx // Outbound connection
	}

	pb := models.ProcessBandwidth{
		Timestamp: evt.Timestamp,
		PID:       int(evt.PID),
		Comm:      evt.Comm,
		Interface: s.getInterfaceName(evt.IfIndex),
		IfIndex:   evt.IfIndex,
		Direction: dir,
		Bytes:     0, // We don't have per-process byte counts from fentry
		Protocol:  "tcp",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.InsertProcessBandwidth(ctx, pb); err != nil {
		s.logger.Error("failed to insert process bandwidth", "error", err)
	}
}

// getInterfaceName returns the interface name for an ifindex from the bandwidth manager.
func (s *Scheduler) getInterfaceName(ifindex int) string {
	if s.bwManager == nil {
		return ""
	}
	ifaces := s.bwManager.GetInterfaces()
	if info, ok := ifaces[ifindex]; ok {
		return info.Name
	}
	return ""
}

func (s *Scheduler) updateWaybarStatus() {
	states := make(map[string]models.State)
	for _, t := range s.targets {
		states[t.Name] = s.machine.GetState(t.Name)
	}

	if err := s.store.WriteWaybarStatus(states); err != nil {
		s.logger.Error("failed to write waybar status", "error", err)
	}
}
